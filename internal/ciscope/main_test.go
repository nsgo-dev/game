package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/game/internal/formattest"
)

func TestClassify(t *testing.T) {
	cases := []struct {
		name                                string
		paths                               []string
		deltas                              map[string]DocDelta
		full, mobile, mobileSmoke, docsSeen bool
	}{
		{"go", []string{"pkg/game.go"}, nil, true, false, false, false},
		{"module", []string{"go.mod"}, nil, true, false, false, false},
		{"template", []string{"template/starter/x.go"}, nil, true, false, false, false},
		{"template readme", []string{"template/rpg2d/README.md"}, nil, true, false, false, false},
		{"skill", []string{"skills/nsgo-game/SKILL.md"}, nil, true, false, false, false},
		{"workflow", []string{".github/workflows/test.yml"}, nil, true, false, false, false},
		{"examples workflow", []string{".github/workflows/examples.yml"}, nil, true, false, true, false},
		{"example code", []string{"examples/caverun/game.go"}, nil, true, false, true, false},
		{"pkg input", []string{"pkg/input/touchcontrols.go"}, nil, true, false, true, false},
		{"pkg render", []string{"pkg/render/batch.go"}, nil, true, false, true, false},
		{"pkg render3d", []string{"pkg/render3d/scene.go"}, nil, true, false, true, false},
		{"docs", []string{"docs/en/editor.md", "docs/zh/editor.md"}, map[string]DocDelta{"docs/en/editor.md": {Before: "old prose", After: "new prose"}}, false, false, false, true},
		{"format reference", []string{"docs/zh/formats.md"}, map[string]DocDelta{"docs/zh/formats.md": {Before: "old prose", After: "new prose"}}, true, false, false, false},
		{"changelog", []string{"CHANGELOG.md"}, map[string]DocDelta{"CHANGELOG.md": {Before: "a", After: "b"}}, true, false, false, false},
		{"library pack readme", []string{"library/packs/cc0-adventurers/README.md"}, nil, true, false, false, false},
		{"docs about ios", []string{"docs/en/ios.md"}, nil, false, false, false, true},
		{"root markdown", []string{"README.md", "CONTRIBUTING.md"}, map[string]DocDelta{"README.md": {Before: "a", After: "b"}}, false, false, false, true},
		{"shell block", []string{"docs/en/getting-started.md"}, map[string]DocDelta{"docs/en/getting-started.md": {Before: "```sh\ngame build\n```", After: "```sh\ngame build -target web\n```"}}, true, false, false, true},
		{"prose next to a shell block", []string{"docs/en/getting-started.md"}, map[string]DocDelta{"docs/en/getting-started.md": {Before: "Old.\n\n```sh\ngame build\n```", After: "New.\n\n```sh\ngame build\n```"}}, false, false, false, true},
		{"go block", []string{"docs/en/scenes.md"}, map[string]DocDelta{"docs/en/scenes.md": {Before: "```go\nx := 1\n```", After: "```go\nx := 2\n```"}}, false, false, false, true},
		{"command", []string{"README.md"}, map[string]DocDelta{"README.md": {Before: "Run go tool game new old.", After: "Run go tool game new new."}}, true, false, false, true},
		{"rename", []string{"docs/en/old.md", "docs/en/new.md"}, nil, false, false, false, true},
		{"rename out of code", []string{"pkg/game/README.md", "docs/en/game.md"}, nil, true, false, false, true},
		{"size budget", []string{"benchmarks/ios-ipa-budget.json"}, nil, true, true, false, false},
		{"unknown", []string{"some/new.file"}, nil, true, false, false, false},
		{"empty", nil, nil, true, false, true, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := classify(tc.paths, tc.deltas)
			want := Result{Full: tc.full, Mobile: tc.mobile, MobileSmoke: tc.mobileSmoke, Docs: tc.docsSeen}
			if r != want {
				t.Fatalf("classify(%q) = %+v, want %+v", tc.paths, r, want)
			}
		})
	}
}

// TestFormatReferencePagesAreFull keeps fullDocs naming the pages internal/formattest reads, because every format package's tests load their entries and the Test workflow's light lane does not run those packages.
func TestFormatReferencePagesAreFull(t *testing.T) {
	for _, page := range formattest.DocPages {
		if !slices.Contains(fullDocs, page) {
			t.Errorf("fullDocs lacks %s, a page formattest.DocPages lists", page)
		}
	}
}

// TestScopeReadsTheBaseCopy runs scope against a real repository, so the documentation contract is compared with the merge base's copy of each file rather than with a fixture.
func TestScopeReadsTheBaseCopy(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not installed")
	}
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	write := func(name, content string) {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run("init", "-q", "-b", "main")
	write("docs/en/start.md", "Intro.\n\n```sh\ngame build\n```\n")
	run("add", ".")
	run("commit", "-q", "-m", "base")
	run("checkout", "-q", "-b", "prose")
	write("docs/en/start.md", "Better intro.\n\n```sh\ngame build\n```\n")
	run("commit", "-q", "-am", "prose")
	run("checkout", "-q", "-b", "command", "main")
	write("docs/en/start.md", "Intro.\n\n```sh\ngame build -target web\n```\n")
	run("commit", "-q", "-am", "command")

	t.Chdir(dir)

	for branch, want := range map[string]Result{
		"prose":   {Docs: true},
		"command": {Full: true, Docs: true},
	} {
		run("checkout", "-q", branch)
		got, err := scope("main")
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Errorf("%s: scope = %+v, want %+v", branch, got, want)
		}
	}
}
