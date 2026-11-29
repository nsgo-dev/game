package repocheck_test

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"go.yaml.in/yaml/v3"
)

// privacyExemptionsPath is the versioned list of reviewed privacy findings that are safe to keep, relative to the repository root.
const privacyExemptionsPath = "internal/repocheck/testdata/privacy-exemptions.yaml"

// privacyExemption allows the findings in one tracked file: only those whose matched text contains Pattern, or every finding in the file when Pattern is empty.
type privacyExemption struct {
	Path    string `yaml:"path"`
	Pattern string `yaml:"pattern,omitempty"`
	Reason  string `yaml:"reason"`
}

// privacyExemptions is the document stored at privacyExemptionsPath.
type privacyExemptions struct {
	Version int                `yaml:"version"`
	Entries []privacyExemption `yaml:"entries"`
}

// privacyFinding is one rule hit in one tracked file.
type privacyFinding struct {
	Path  string
	Line  int
	Rule  string
	Match string
}

func (f privacyFinding) String() string {
	return fmt.Sprintf("%s:%d: %s %q", f.Path, f.Line, f.Rule, f.Match)
}

var (
	// privateFileName matches the base names of files that hold credentials or machine-local state.
	privateFileName = regexp.MustCompile(`(?i)^(?:\.env(?:\..+)?|\.npmrc|\.pypirc|\.netrc|\.git-credentials|id_(?:rsa|dsa|ecdsa|ed25519)|.+\.(?:pem|key|p8|p12|pfx|jks|keystore|mobileprovision)|\.DS_Store)$`)

	// personalPath matches a home directory on macOS, Linux or Windows; group 1 is the path up to and including the separator after the user name, group 2 the user name. It does not match after a letter, digit or dot, so a URL path such as example.com/home/docs/ is not a home directory.
	personalPath = regexp.MustCompile(`(?m)(?:^|[^A-Za-z0-9_.-])((?:/(?:Users|home)/|[A-Za-z]:(?:\\\\|\\|/)Users(?:\\\\|\\|/))([A-Za-z0-9._-]+)(?:/|\\))`)

	// secretRules match credential formats with a recognisable shape, so a hit is very likely a real key rather than a word in prose.
	secretRules = []struct {
		name    string
		pattern *regexp.Regexp
	}{
		{"AWS access key", regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`)},
		{"GitHub token", regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{36,}|github_pat_[A-Za-z0-9_]{60,})`)},
		{"Anthropic API key", regexp.MustCompile(`\bsk-ant-(?:api|admin)\d{2}-[A-Za-z0-9_-]{80,}`)},
		{"OpenAI API key", regexp.MustCompile(`\bsk-(?:proj-|svcacct-)?[A-Za-z0-9_-]{20,}T3BlbkFJ[A-Za-z0-9_-]{20,}`)},
		{"Slack token", regexp.MustCompile(`\bxox[abposr]-[A-Za-z0-9-]{10,}`)},
		{"Google API key", regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}`)},
		{"Stripe live key", regexp.MustCompile(`\b(?:sk|rk)_live_[0-9A-Za-z]{24,}`)},
		// A key block counts only with a body that looks like base64, so tests that build "BEGIN PRIVATE KEY" around a short fake body do not fire.
		{"private key block", regexp.MustCompile(`-----BEGIN (?:[A-Z]+ )*PRIVATE KEY-----(?:\r?\n|\\r?\\n)[A-Za-z0-9+/=]{40,}`)},
		{"secret assignment", regexp.MustCompile(`(?im)(?:^|[^A-Za-z0-9])(?:api[_-]?key|access[_-]?key|secret|token|password|passwd)["']?\s*[:=]\s*["'][A-Za-z0-9+/_=]{32,}["']`)},
	}

	// placeholderUsers are user names that docs and tests use for a home directory that belongs to nobody.
	placeholderUsers = map[string]bool{
		"you": true, "your-name": true, "yourname": true, "user": true, "username": true, "me": true,
		"name": true, "test": true, "example": true, "someone": true, "runner": true, "Shared": true,
	}
)

// parsePrivacyExemptions decodes and validates an exemptions document: version 1, unknown fields refused, every entry with a clean relative path and a reason, sorted by path and pattern without duplicates.
func parsePrivacyExemptions(data []byte) (privacyExemptions, error) {
	var x privacyExemptions
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&x); err != nil {
		return x, fmt.Errorf("privacy exemptions: %w", err)
	}
	if err := dec.Decode(new(any)); !errors.Is(err, io.EOF) {
		return x, errors.New("privacy exemptions: want exactly one YAML document")
	}
	if x.Version != 1 {
		return x, fmt.Errorf("privacy exemptions: version %d, want 1", x.Version)
	}
	for i, e := range x.Entries {
		if !fs.ValidPath(e.Path) || e.Path == "." {
			return x, fmt.Errorf("privacy exemptions: entry %d: path %q is not a clean repository-relative path", i, e.Path)
		}
		if strings.TrimSpace(e.Reason) == "" {
			return x, fmt.Errorf("privacy exemptions: entry %d (%s): reason is required", i, e.Path)
		}
		if i > 0 {
			prev := x.Entries[i-1]
			switch c := cmp.Or(cmp.Compare(prev.Path, e.Path), cmp.Compare(prev.Pattern, e.Pattern)); {
			case c == 0:
				return x, fmt.Errorf("privacy exemptions: entry %d (%s): duplicate path and pattern", i, e.Path)
			case c > 0:
				return x, fmt.Errorf("privacy exemptions: entry %d (%s): entries must be sorted by path, then pattern", i, e.Path)
			}
		}
	}
	return x, nil
}

// encodePrivacyExemptions writes the document in the committed layout, so a parse and encode round trip reproduces the file.
func encodePrivacyExemptions(x privacyExemptions) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(x); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// scanPrivacy applies the file name, personal path and secret rules to the named files of fsys. Symbolic links, directories (such as submodules), missing files and binary files (any NUL byte) are skipped.
func scanPrivacy(fsys fs.FS, names []string) ([]privacyFinding, error) {
	var out []privacyFinding
	for _, name := range names {
		if base := path.Base(name); privateFileName.MatchString(base) {
			out = append(out, privacyFinding{Path: name, Rule: "private file", Match: base})
			continue
		}
		info, err := fs.Lstat(fsys, name)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			continue
		}
		data, err := fs.ReadFile(fsys, name)
		if err != nil {
			return nil, err
		}
		if bytes.IndexByte(data, 0) >= 0 {
			continue
		}
		text := string(data)
		lineAt := func(i int) int { return strings.Count(text[:i], "\n") + 1 }
		for _, m := range personalPath.FindAllStringSubmatchIndex(text, -1) {
			if placeholderUsers[text[m[4]:m[5]]] {
				continue
			}
			out = append(out, privacyFinding{Path: name, Line: lineAt(m[2]), Rule: "personal path", Match: text[m[2]:m[3]]})
		}
		for _, r := range secretRules {
			for _, m := range r.pattern.FindAllStringIndex(text, -1) {
				out = append(out, privacyFinding{Path: name, Line: lineAt(m[0]), Rule: r.name, Match: text[m[0]:m[1]]})
			}
		}
	}
	return out, nil
}

// applyPrivacyExemptions drops the exempted findings and returns the rest, with the entries that exempted nothing.
func applyPrivacyExemptions(findings []privacyFinding, x privacyExemptions) (kept []privacyFinding, unused []privacyExemption) {
	used := make([]bool, len(x.Entries))
	for _, f := range findings {
		exempt := false
		for i, e := range x.Entries {
			if e.Path == f.Path && (e.Pattern == "" || strings.Contains(f.Match, e.Pattern)) {
				used[i], exempt = true, true
			}
		}
		if !exempt {
			kept = append(kept, f)
		}
	}
	for i, e := range x.Entries {
		if !used[i] {
			unused = append(unused, e)
		}
	}
	return kept, unused
}

// trackedFiles lists the files Git tracks in the repository at the working directory.
func trackedFiles(t *testing.T) []string {
	t.Helper()
	out, err := exec.Command("git", "ls-files", "-z").Output()
	if err != nil {
		t.Fatalf("git ls-files: %v", err)
	}
	return strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
}

func readPrivacyExemptions(t *testing.T) privacyExemptions {
	t.Helper()
	data, err := os.ReadFile(privacyExemptionsPath)
	if err != nil {
		t.Fatal(err)
	}
	x, err := parsePrivacyExemptions(data)
	if err != nil {
		t.Fatal(err)
	}
	return x
}

// TestNoPrivateFindings scans every tracked file for private files, personal home paths and secrets, minus the reviewed exemptions, and also fails on an exemption that no longer matches anything.
func TestNoPrivateFindings(t *testing.T) {
	findings, err := scanPrivacy(os.DirFS("."), trackedFiles(t))
	if err != nil {
		t.Fatal(err)
	}
	kept, unused := applyPrivacyExemptions(findings, readPrivacyExemptions(t))
	for _, f := range kept {
		t.Errorf("%s: remove it (and rotate the credential if it is real), or add a reasoned entry to %s if it is synthetic", f, privacyExemptionsPath)
	}
	for _, e := range unused {
		t.Errorf("%s: exemption for %s (pattern %q) matches nothing; remove it", privacyExemptionsPath, e.Path, e.Pattern)
	}
}

func TestPrivacyExemptionsRoundTrip(t *testing.T) {
	data, err := os.ReadFile(privacyExemptionsPath)
	if err != nil {
		t.Fatal(err)
	}
	x, err := parsePrivacyExemptions(data)
	if err != nil {
		t.Fatal(err)
	}
	got, err := encodePrivacyExemptions(x)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, data) {
		t.Fatalf("%s does not round-trip; re-encoded:\n%s", privacyExemptionsPath, got)
	}
}

func TestPrivacyExemptionsRefuseInvalid(t *testing.T) {
	for name, doc := range map[string]string{
		"unknown field":  "version: 1\nentries:\n  - path: a.md\n    why: synthetic\n",
		"no reason":      "version: 1\nentries:\n  - path: a.md\n    pattern: x\n",
		"blank reason":   "version: 1\nentries:\n  - path: a.md\n    reason: \"  \"\n",
		"no path":        "version: 1\nentries:\n  - pattern: x\n    reason: synthetic\n",
		"unclean path":   "version: 1\nentries:\n  - path: ./a.md\n    reason: synthetic\n",
		"wrong version":  "version: 2\nentries: []\n",
		"unsorted":       "version: 1\nentries:\n  - path: b.md\n    reason: synthetic\n  - path: a.md\n    reason: synthetic\n",
		"duplicate":      "version: 1\nentries:\n  - path: a.md\n    reason: synthetic\n  - path: a.md\n    reason: synthetic\n",
		"two documents":  "version: 1\nentries: []\n---\nversion: 1\n",
		"unknown at top": "version: 1\nentries: []\nextra: true\n",
	} {
		if _, err := parsePrivacyExemptions([]byte(doc)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// The fixtures below are assembled from pieces so this file does not itself contain the values the scan looks for.
func TestPrivacyRules(t *testing.T) {
	home := "/" + "Users/"
	fakeAWS := "AKIA" + "ABCDEFGHIJKLMNOP"
	keyBlock := "-----BEGIN " + "PRIVATE KEY-----\n" + strings.Repeat("MIIEvQIBADANBgkqhkiG9w0BAQEFAASC", 2) + "\n-----END PRIVATE KEY-----\n"
	fsys := fstest.MapFS{
		"docs/placeholder.md": {Data: []byte("cd " + home + "you/games/example\nC:\\Users\\name\\game\nhttps://example.com/home/docs/\n")},
		"docs/personal.md":    {Data: []byte("intro\nrun from " + home + "alice/games/private\n")},
		"docs/windows.md":     {Data: []byte(`"C:\\` + `Users\\bob\\game"`)},
		".env":                {Data: []byte("TOKEN=x\n")},
		"sub/.DS_Store":       {Data: []byte("x")},
		"cfg/aws.yaml":        {Data: []byte("key: " + fakeAWS + "\n")},
		"keys/server.txt":     {Data: []byte(keyBlock)},
		"keys/fake.txt":       {Data: []byte("-----BEGIN " + "PRIVATE KEY-----\nFAKE-KEY\n-----END PRIVATE KEY-----\n")},
		"bin/blob":            {Data: []byte("\x00" + fakeAWS)},
	}
	names := slices.Sorted(maps.Keys(fsys))
	got, err := scanPrivacy(fsys, names)
	if err != nil {
		t.Fatal(err)
	}
	want := []privacyFinding{
		{Path: ".env", Rule: "private file", Match: ".env"},
		{Path: "cfg/aws.yaml", Line: 1, Rule: "AWS access key", Match: fakeAWS},
		{Path: "docs/personal.md", Line: 2, Rule: "personal path", Match: home + "alice/"},
		{Path: "docs/windows.md", Line: 1, Rule: "personal path", Match: `C:\\` + `Users\\bob\`},
		{Path: "keys/server.txt", Line: 1, Rule: "private key block", Match: keyBlock[:strings.Index(keyBlock, "\n-----END")]},
		{Path: "sub/.DS_Store", Rule: "private file", Match: ".DS_Store"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("findings:\n%v\nwant:\n%v", got, want)
	}
}

func TestPrivacyExemptionsArePinned(t *testing.T) {
	allowed := "/" + "Users/alex/"
	other := "/" + "Users/sam/"
	findings, err := scanPrivacy(fstest.MapFS{
		"docs/a.md": {Data: []byte(allowed + "game\n" + other + "game\n")},
		"docs/b.md": {Data: []byte(allowed + "game\n")},
	}, []string{"docs/a.md", "docs/b.md"})
	if err != nil {
		t.Fatal(err)
	}
	x := privacyExemptions{Version: 1, Entries: []privacyExemption{
		{Path: "docs/a.md", Pattern: allowed, Reason: "synthetic example"},
		{Path: "docs/c.md", Reason: "stale"},
	}}
	kept, unused := applyPrivacyExemptions(findings, x)
	wantKept := []privacyFinding{
		{Path: "docs/a.md", Line: 2, Rule: "personal path", Match: other},
		{Path: "docs/b.md", Line: 1, Rule: "personal path", Match: allowed},
	}
	if !slices.Equal(kept, wantKept) {
		t.Errorf("kept %v, want %v", kept, wantKept)
	}
	if len(unused) != 1 || unused[0].Path != "docs/c.md" {
		t.Errorf("unused %v, want the docs/c.md entry", unused)
	}
}
