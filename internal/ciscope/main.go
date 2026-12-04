// Command ciscope classifies what a pull request changed so CI can skip the heavy steps a documentation-only change cannot affect. It writes full, mobile, mobile_smoke, web_smoke and docs to GITHUB_OUTPUT, and with -examples also examples, the example modules the change can affect (examples.go); anything it cannot classify, including a diff it cannot compute, is full (with mobile_smoke and web_smoke enabled and every example selected).
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path"
	"slices"
	"strings"
)

// Result is the scope of a change. Full runs every heavy step; Mobile marks Android or iOS code, platform build files or size budgets; MobileSmoke marks paths that can affect the iOS simulator and Android emulator smoke runs in examples.yml; WebSmoke marks paths that can affect its Chromium smoke run; Docs marks that at least one documentation file changed.
type Result struct{ Full, Mobile, MobileSmoke, WebSmoke, Docs bool }

// DocDelta is a documentation file's content at the merge base and at the head of the pull request; a side where the file does not exist is empty.
type DocDelta struct{ Before, After string }

// fullPrefixes are trees that hold code, build inputs or files embedded into binaries (template READMEs, served agent skills, the asset library's packs, whose digests and inventories tests check), so even their Markdown runs the full suite.
var fullPrefixes = []string{
	".github/",
	".agents/skills/",
	"benchmarks/",
	"cmd/",
	"examples/",
	"internal/",
	"library/",
	"pkg/",
	"skills/",
	"template/",
	"tools/",
	"website/",
}

// lightPrefixes are documentation trees; Markdown anywhere else outside fullPrefixes is light too.
var lightPrefixes = []string{
	".agents/notes/",
	"changelog.d/",
	"design/",
	"docs/",
}

func classify(paths []string, docs map[string]DocDelta) Result {
	r := Result{}
	seen := false
	for _, raw := range paths {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		seen = true
		if !isDoc(p) {
			r.Full = true
			if isMobile(p) {
				r.Mobile = true
			}
			if isMobileSmoke(p) {
				r.MobileSmoke = true
			}
			if isWebSmoke(p) {
				r.WebSmoke = true
			}
			continue
		}
		r.Docs = true
		if d, ok := docs[p]; ok && documentationContractChanged(d.Before, d.After) {
			r.Full = true
		}
	}
	if !seen {
		r.Full = true
		r.MobileSmoke = true
		r.WebSmoke = true
	}
	return r
}

// fullDocs are documentation files that tests outside internal/repocheck read too widely for the light lane to name them: the format reference pages, whose entries every format package's tests load through internal/formattest (formattest.DocPages), and CHANGELOG.md, which the tools module's changelog tests parse. A change to one of them runs the full suite. A page that only a handful of tests read stays light, and the Test workflow's light lane runs those tests (internal/repocheck's TestDocsReadersRunInTheLightLane keeps that list complete).
var fullDocs = []string{
	"CHANGELOG.md",
	"docs/en/formats.md",
	"docs/zh/formats.md",
}

func isDoc(p string) bool {
	if slices.Contains(fullDocs, p) {
		return false
	}
	for _, prefix := range fullPrefixes {
		if strings.HasPrefix(p, prefix) {
			return false
		}
	}
	for _, prefix := range lightPrefixes {
		if strings.HasPrefix(p, prefix) {
			return true
		}
	}
	return strings.EqualFold(path.Ext(p), ".md")
}

func isMobile(p string) bool {
	for _, token := range strings.FieldsFunc(strings.ToLower(p), func(r rune) bool {
		return r == '/' || r == '_' || r == '-' || r == '.'
	}) {
		switch token {
		case "android", "ios", "aab", "ipa", "gradle", "xcodeproj", "plist":
			return true
		}
	}
	return false
}

// isMobileSmoke reports whether p should trigger the iOS simulator and Android emulator smoke jobs in .github/workflows/examples.yml.
func isMobileSmoke(p string) bool {
	return strings.HasPrefix(p, "examples/") ||
		strings.HasPrefix(p, "pkg/input/") ||
		strings.HasPrefix(p, "pkg/render") ||
		p == ".github/workflows/examples.yml"
}

// isWebSmoke reports whether p should trigger the Chromium smoke job in .github/workflows/examples.yml: what triggers the mobile smoke jobs, and the scripts and bundle server that job runs.
func isWebSmoke(p string) bool {
	return isMobileSmoke(p) || strings.HasPrefix(p, "tools/startupcheck/")
}

func documentationContractChanged(before, after string) bool {
	before = strings.ReplaceAll(before, "\r\n", "\n")
	after = strings.ReplaceAll(after, "\r\n", "\n")
	if before == after {
		return false
	}
	return contractLines(before) != contractLines(after)
}

// contractLines returns the lines a reader copies and runs: every line of a fenced sh, bash, shell or console block, and any line naming one of the repository's commands.
func contractLines(s string) string {
	var out []string
	fenced := false
	shell := false
	for _, line := range strings.Split(s, "\n") {
		trim := strings.TrimSpace(line)
		if strings.HasPrefix(trim, "```") {
			if !fenced {
				lang := strings.Fields(strings.TrimPrefix(trim, "```"))
				shell = len(lang) > 0 && (lang[0] == "sh" || lang[0] == "bash" || lang[0] == "console" || lang[0] == "shell")
			} else {
				shell = false
			}
			fenced = !fenced
			continue
		}
		if fenced && shell {
			out = append(out, line)
			continue
		}
		lower := strings.ToLower(line)
		if strings.Contains(lower, "go tool game") || strings.Contains(lower, "go tool nsgo") || strings.Contains(lower, "game new") || strings.Contains(lower, "go run") {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

func git(args ...string) (string, error) {
	out, err := exec.Command("git", args...).Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(exit.Stderr)))
		}
		return "", fmt.Errorf("git %s: %w", strings.Join(args, " "), err)
	}
	return string(out), nil
}

// fileAt returns path's content at rev, or "" when the file does not exist there.
func fileAt(rev, p string) string {
	out, err := git("show", rev+":"+p)
	if err != nil {
		return ""
	}
	return out
}

// changedPaths returns the merge base of base and HEAD and every path the pull request changes, each on its own, with renames split into the deleted and the added path, so a rename out of a code tree counts both trees.
func changedPaths(base string) (string, []string, error) {
	mergeBase, err := git("merge-base", base, "HEAD")
	if err != nil {
		return "", nil, err
	}
	mergeBase = strings.TrimSpace(mergeBase)
	out, err := git("diff", "--name-only", "--no-renames", "-z", mergeBase, "HEAD")
	if err != nil {
		return "", nil, err
	}
	var paths []string
	for _, p := range strings.Split(out, "\x00") {
		if p != "" {
			paths = append(paths, p)
		}
	}
	return mergeBase, paths, nil
}

// scope classifies the pull request against base.
func scope(base string) (Result, error) {
	mergeBase, paths, err := changedPaths(base)
	if err != nil {
		return Result{}, err
	}
	return classifyAt(mergeBase, paths), nil
}

// classifyAt classifies paths, comparing each documentation file's copy at mergeBase with HEAD's.
func classifyAt(mergeBase string, paths []string) Result {
	docs := map[string]DocDelta{}
	for _, p := range paths {
		if isDoc(p) {
			docs[p] = DocDelta{Before: fileAt(mergeBase, p), After: fileAt("HEAD", p)}
		}
	}
	return classify(paths, docs)
}

func main() {
	withExamples := flag.Bool("examples", false, "also write examples, the JSON list of the example modules under examples/ that the change can affect (every one outside a pull request)")
	flag.Parse()
	r := Result{Full: true, MobileSmoke: true, WebSmoke: true}
	var mergeBase string
	var paths []string
	diffed := false
	base := strings.TrimSpace(os.Getenv("CI_BASE_SHA"))
	switch {
	case os.Getenv("GITHUB_EVENT_NAME") != "pull_request":
		fmt.Fprintln(os.Stderr, "ciscope: not a pull request, running the full suite")
	case base == "":
		fmt.Fprintln(os.Stderr, "ciscope: no pull request base, running the full suite")
	default:
		mb, ps, err := changedPaths(base)
		if err != nil {
			fmt.Fprintf(os.Stderr, "ciscope: %v; running the full suite\n", err)
		} else {
			r = classifyAt(mb, ps)
			mergeBase, paths, diffed = mb, ps, true
		}
	}
	lines := fmt.Sprintf("full=%t\nmobile=%t\nmobile_smoke=%t\nweb_smoke=%t\ndocs=%t\n", r.Full, r.Mobile, r.MobileSmoke, r.WebSmoke, r.Docs)
	if *withExamples {
		names, err := exampleModules()
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		selected := names
		if diffed {
			s, err := selectExamples(paths, names, func() (layout, error) { return loadLayout(mergeBase, names) })
			if err != nil {
				fmt.Fprintf(os.Stderr, "ciscope: %v; running every example\n", err)
			} else {
				selected = s
			}
		}
		list, err := json.Marshal(selected)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		lines += "examples=" + string(list) + "\n"
	}
	fmt.Print(lines)
	if out := os.Getenv("GITHUB_OUTPUT"); out != "" {
		f, err := os.OpenFile(out, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		_, werr := f.WriteString(lines)
		if cerr := f.Close(); werr == nil {
			werr = cerr
		}
		if werr != nil {
			fmt.Fprintln(os.Stderr, werr)
			os.Exit(1)
		}
	}
}
