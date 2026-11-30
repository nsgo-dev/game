// Command apidiffcheck compares the exported APIs of the module at two
// checkouts. It is intentionally separate from the game module so CI can pin
// the apidiff tool without adding it to the runtime dependency graph.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

const modulePath = "github.com/nsgo-dev/game"

type packageStatus struct {
	path   string
	status string
}

type apiMove struct {
	From string `yaml:"from"`
	To   string `yaml:"to"`
}

type apiMoveManifest struct {
	Moves []apiMove `yaml:"moves"`
}

func main() {
	base := flag.String("base", "", "base checkout directory")
	head := flag.String("head", ".", "head checkout directory")
	tool := flag.String("apidiff", "apidiff", "apidiff executable")
	out := flag.String("out", "", "report file, or stdout when empty")
	flag.Parse()
	if strings.TrimSpace(*base) == "" {
		fatal(errors.New("-base is required"))
	}
	baseAbs, err := filepath.Abs(*base)
	if err != nil {
		fatal(err)
	}
	headAbs, err := filepath.Abs(*head)
	if err != nil {
		fatal(err)
	}
	if err := validateDirs(baseAbs, headAbs); err != nil {
		fatal(err)
	}
	basePackages, err := readStability(filepath.Join(baseAbs, "docs", "en", "stability.md"))
	if err != nil {
		fatal(err)
	}
	headPackages, err := readStability(filepath.Join(headAbs, "docs", "en", "stability.md"))
	if err != nil {
		fatal(err)
	}
	moves, err := readMoves(filepath.Join(headAbs, "internal", "repocheck", "api-moves.yaml"))
	if err != nil {
		fatal(err)
	}
	report, breaking, err := compare(basePackages, headPackages, moves, baseAbs, headAbs, *tool)
	if err != nil {
		fatal(err)
	}
	if *out == "" {
		fmt.Print(report)
	} else if err := os.WriteFile(*out, []byte(report), 0o644); err != nil {
		fatal(err)
	}
	if breaking {
		os.Exit(2)
	}
}

func validateDirs(base, head string) error {
	if filepath.Clean(base) == filepath.Clean(head) {
		return errors.New("base and head checkouts must be different directories")
	}
	return nil
}

func readStability(file string) ([]packageStatus, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("read stability table: %w", err)
	}
	var out []packageStatus
	for _, line := range strings.Split(string(data), "\n") {
		if !strings.HasPrefix(line, "| `") {
			continue
		}
		fields := strings.Split(line, "|")
		if len(fields) < 4 {
			continue
		}
		pkg := strings.Trim(strings.TrimSpace(fields[1]), "`")
		status := strings.TrimSpace(fields[2])
		if pkg == "" || (status != "Stable" && status != "Experimental") {
			continue
		}
		out = append(out, packageStatus{path: pkg, status: strings.ToLower(status)})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].path < out[j].path })
	return out, nil
}

func readMoves(file string) (map[string]string, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, fmt.Errorf("read API moves: %w", err)
	}
	var manifest apiMoveManifest
	if err := yaml.Unmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("parse API moves: %w", err)
	}
	moves := make(map[string]string, len(manifest.Moves))
	for _, move := range manifest.Moves {
		if move.From == "" || move.To == "" {
			return nil, errors.New("API moves require non-empty from and to paths")
		}
		moves[move.From] = move.To
	}
	return moves, nil
}

func compare(basePackages, headPackages []packageStatus, moves map[string]string, base, head, tool string) (string, bool, error) {
	tmp, err := os.MkdirTemp("", "game-apidiff-")
	if err != nil {
		return "", false, err
	}
	defer os.RemoveAll(tmp)
	var b strings.Builder
	b.WriteString("# Exported API comparison\n\n")
	var incompatible bool
	statuses := make(map[string]string, len(basePackages)+len(headPackages))
	paths := make(map[string]bool, len(basePackages)+len(headPackages))
	for _, p := range basePackages {
		statuses[p.path] = p.status
		paths[p.path] = true
	}
	for _, p := range headPackages {
		if _, ok := statuses[p.path]; !ok {
			statuses[p.path] = p.status
		}
		paths[p.path] = true
	}
	ordered := make([]string, 0, len(paths))
	for p := range paths {
		ordered = append(ordered, p)
	}
	sort.Strings(ordered)
	for _, packagePath := range ordered {
		status := statuses[packagePath]
		if !packagePresent(base, packagePath) {
			continue
		}
		headPath := packagePath
		if !packagePresent(head, headPath) {
			if moved, ok := moves[packagePath]; ok && packagePresent(head, moved) {
				headPath = moved
			} else {
				b.WriteString(fmt.Sprintf("## %s (%s)\n\nPackage removed.\n\n", packagePath, status))
				if status == "stable" || !hasChangelog(head, packagePath) {
					incompatible = true
				}
				continue
			}
		}
		p := packageStatus{path: packagePath, status: status}
		importPath := modulePath
		if packagePath != "game" {
			importPath += strings.TrimPrefix(packagePath, "game")
		}
		headImportPath := modulePath
		if headPath != "game" {
			headImportPath += strings.TrimPrefix(headPath, "game")
		}
		baseFile := filepath.Join(tmp, "base-"+safeName(packagePath)+".api")
		headFile := filepath.Join(tmp, "head-"+safeName(headPath)+".api")
		if err := writeExport(tool, base, importPath, baseFile); err != nil {
			return "", false, err
		}
		if err := writeExport(tool, head, headImportPath, headFile); err != nil {
			return "", false, err
		}
		changes, err := incompatibleChanges(tool, baseFile, headFile)
		if err != nil {
			return "", false, err
		}
		if strings.TrimSpace(changes) == "" {
			continue
		}
		allowed := p.status == "experimental" && hasChangelog(head, p.path)
		if !allowed {
			incompatible = true
		}
		label := "breaking"
		if allowed {
			label = "allowed by changelog"
		}
		b.WriteString(fmt.Sprintf("## %s (%s, %s)\n\n```text\n%s```\n\n", p.path, p.status, label, changes))
	}
	if !incompatible {
		b.WriteString("No incompatible exported API changes.\n")
	}
	return b.String(), incompatible, nil
}

func packagePresent(root, packagePath string) bool {
	if packagePath == "game" {
		_, err := os.Stat(filepath.Join(root, "go.mod"))
		return err == nil
	}
	_, err := os.Stat(filepath.Join(root, filepath.FromSlash(strings.TrimPrefix(packagePath, "game/"))))
	return err == nil
}

// hasChangelog reports whether a changelog.d fragment under root has a bullet under "### Changed" or "### Removed" naming pkg in backticks, by its stability-table path (`game/pkg/editor`), its path without the game/pkg/ prefix (`editor`) or the form the fragments README uses (`game/editor`). CHANGELOG.md does not count: it names every package an earlier release changed, so it would excuse any new break.
func hasChangelog(root, pkg string) bool {
	names := []string{pkg}
	if short, ok := strings.CutPrefix(pkg, "game/pkg/"); ok {
		names = append(names, short, "game/"+short)
	} else if short, ok := strings.CutPrefix(pkg, "game/"); ok {
		names = append(names, short)
	}
	entries, err := os.ReadDir(filepath.Join(root, "changelog.d"))
	if err != nil {
		return false
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") || entry.Name() == "README.md" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(root, "changelog.d", entry.Name()))
		if err != nil {
			continue
		}
		section := ""
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if heading, ok := strings.CutPrefix(line, "### "); ok {
				section = strings.TrimSpace(heading)
				continue
			}
			if (section != "Changed" && section != "Removed") || !strings.HasPrefix(line, "- ") {
				continue
			}
			for _, name := range names {
				if strings.Contains(line, "`"+name+"`") {
					return true
				}
			}
		}
	}
	return false
}

func writeExport(tool, dir, importPath, output string) error {
	cmd := exec.Command(tool, "-w", output, importPath)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	if data, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("apidiff export %s in %s: %w\n%s", importPath, dir, err, data)
	}
	return nil
}

func incompatibleChanges(tool, base, head string) (string, error) {
	cmd := exec.Command(tool, "-incompatible", base, head)
	data, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("apidiff compare %s and %s: %w\n%s", base, head, err, data)
	}
	return string(data), nil
}

func safeName(path string) string {
	return strings.NewReplacer("/", "-", "\\", "-", "`", "").Replace(path)
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "apidiffcheck:", err)
	os.Exit(1)
}
