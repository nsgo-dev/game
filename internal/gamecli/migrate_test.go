package gamecli

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/project"
)

func TestMigrateV1ToV2RoundTripAndIdempotency(t *testing.T) {
	pluginDir := t.TempDir()
	pluginYAML := `manifestVersion: 1
name: healthkit
module: example.com/healthkit
engine: ">=0.1.0"
api: 1
entries:
  runtime: example.com/healthkit
  editor: example.com/healthkit/editor
`
	if err := os.WriteFile(filepath.Join(pluginDir, "plugin.yaml"), []byte(pluginYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	const sum = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
	v1 := `version: 1
name: Ward
id: dev.example.ward
appVersion: 0.1.0
window:
  width: 960
  height: 540
editor:
  plugins: [healthkit, local-ui]
packs:
  - name: health-assets
    kind: plugin
    packVersion: 1.0.0
    sha256: ` + sum + `
    dir: packs/health-assets
    plugins: [healthkit]
`
	if err := os.WriteFile(filepath.Join(dir, project.FileName), []byte(v1), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module example.com/ward\n\ngo 1.27.0\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	stubList := func(a *app) {
		a.goRun = func(_ string, args []string, stdout, _ io.Writer) error {
			if len(args) >= 3 && args[0] == "list" && args[1] == "-m" {
				enc := json.NewEncoder(stdout)
				_ = enc.Encode(goModule{Path: "example.com/ward", Main: true, Dir: dir})
				_ = enc.Encode(goModule{Path: "example.com/healthkit", Version: "v0.2.0", Dir: pluginDir})
				return nil
			}
			return nil
		}
	}

	// -check refuses v1 without modifying disk (both flag positions work).
	for _, args := range [][]string{{"migrate", "-check", dir}, {"migrate", dir, "-check"}} {
		a, _, stderr := newTestApp(t)
		stubList(a)
		if code := run(args, a); code != 1 || !strings.Contains(stderr.String(), "version 1") {
			t.Fatalf("game %v: exit %d, stderr=%q", args, code, stderr.String())
		}
		if got := readFile(t, dir, project.FileName); got != v1 {
			t.Fatalf("-check modified game.yaml:\n%s", got)
		}
	}

	// Migrate writes canonical v2.
	a, stdout, stderr := newTestApp(t)
	stubList(a)
	if code := run([]string{"migrate", dir}, a); code != 0 {
		t.Fatalf("game migrate: exit %d, stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "migrated") {
		t.Errorf("stdout = %q, want migrated message", stdout.String())
	}
	migrated := readFile(t, dir, project.FileName)
	if strings.Contains(migrated, "\neditor:") {
		t.Fatalf("migrated game.yaml still has editor section:\n%s", migrated)
	}
	f, err := project.Parse([]byte(migrated))
	if err != nil {
		t.Fatalf("project.Parse(migrated): %v\n%s", err, migrated)
	}
	wantPlugins := []project.Plugin{
		{Name: "healthkit", Module: "example.com/healthkit"},
		{Name: "local-ui", Module: "example.com/ward"},
	}
	if !reflect.DeepEqual(f.Plugins, wantPlugins) {
		t.Fatalf("Plugins = %+v, want %+v", f.Plugins, wantPlugins)
	}
	// Output is already canonical (round-trip changes nothing).
	reencoded, err := project.Encode(f)
	if err != nil {
		t.Fatal(err)
	}
	if string(reencoded) != migrated {
		t.Fatalf("migrated game.yaml is not canonical:\ngot:\n%s\nwant:\n%s", migrated, reencoded)
	}

	// Second run is an idempotent no-op, and -check exits 0.
	a, stdout, stderr = newTestApp(t)
	stubList(a)
	if code := run([]string{"migrate", dir}, a); code != 0 {
		t.Fatalf("second migrate: exit %d, stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "already at version 2") {
		t.Errorf("second migrate stdout = %q", stdout.String())
	}
	if got := readFile(t, dir, project.FileName); got != migrated {
		t.Fatalf("second migrate changed bytes")
	}

	a, _, stderr = newTestApp(t)
	stubList(a)
	if code := run([]string{"migrate", "-check", dir}, a); code != 0 {
		t.Fatalf("migrate -check after migration: exit %d, stderr=%q", code, stderr.String())
	}
}

func TestMigrateDropsEmptyEditorSectionAndRefusesBadV1(t *testing.T) {
	t.Run("drops empty editor section without go.mod", func(t *testing.T) {
		dir := t.TempDir()
		v1 := "version: 1\nname: Bare\nid: dev.example.bare\nappVersion: 0.1.0\nwindow:\n  width: 640\n  height: 360\neditor: {}\n"
		if err := os.WriteFile(filepath.Join(dir, project.FileName), []byte(v1), 0o644); err != nil {
			t.Fatal(err)
		}
		a, _, stderr := newTestApp(t)
		if code := run([]string{"migrate", filepath.Join(dir, project.FileName)}, a); code != 0 {
			t.Fatalf("exit %d: %s", code, stderr.String())
		}
		got := readFile(t, dir, project.FileName)
		want := "version: 2\nname: Bare\nid: dev.example.bare\nappVersion: 0.1.0\nwindow:\n  width: 640\n  height: 360\n"
		if got != want {
			t.Fatalf("got:\n%s\nwant:\n%s", got, want)
		}
	})

	t.Run("refuses unknown editor field", func(t *testing.T) {
		dir := t.TempDir()
		v1 := "version: 1\nname: Bad\nid: dev.example.bad\nappVersion: 0.1.0\nwindow: {width: 640, height: 360}\neditor:\n  theme: dark\n"
		if err := os.WriteFile(filepath.Join(dir, project.FileName), []byte(v1), 0o644); err != nil {
			t.Fatal(err)
		}
		a, _, stderr := newTestApp(t)
		if code := run([]string{"migrate", dir}, a); code != 1 || !strings.Contains(stderr.String(), "theme") {
			t.Fatalf("exit %d, stderr=%q", code, stderr.String())
		}
	})

	t.Run("refuses v1 with top-level plugins", func(t *testing.T) {
		dir := t.TempDir()
		v1 := "version: 1\nname: Bad\nid: dev.example.bad\nappVersion: 0.1.0\nwindow: {width: 640, height: 360}\nplugins: [{name: a, module: example.com/a}]\n"
		if err := os.WriteFile(filepath.Join(dir, project.FileName), []byte(v1), 0o644); err != nil {
			t.Fatal(err)
		}
		a, _, stderr := newTestApp(t)
		if code := run([]string{"migrate", dir}, a); code != 1 || !strings.Contains(stderr.String(), "plugins") {
			t.Fatalf("exit %d, stderr=%q", code, stderr.String())
		}
	})
}

func TestMigrateDryRunPreviewsRealMigrationWithoutWriting(t *testing.T) {
	const v1 = "version: 1\nname: Bare\nid: dev.example.bare\nappVersion: 0.1.0\nwindow:\n  width: 640\n  height: 360\neditor: {}\n"
	dir := t.TempDir()
	path := filepath.Join(dir, project.FileName)
	if err := os.WriteFile(path, []byte(v1), 0o644); err != nil {
		t.Fatal(err)
	}
	// Directory and game.yaml targets, with -dry-run before or after the positional argument.
	for _, args := range [][]string{{"migrate", "-dry-run", dir}, {"migrate", dir, "-dry-run"}, {"migrate", "-dry-run", path}, {"migrate", path, "-dry-run"}} {
		a, stdout, stderr := newTestApp(t)
		if code := run(args, a); code != 0 {
			t.Fatalf("game %v: exit %d, stderr=%q", args, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "would migrate "+path+" to version 2") {
			t.Fatalf("game %v: stdout = %q", args, stdout.String())
		}
		if got := readFile(t, dir, project.FileName); got != v1 {
			t.Fatalf("game %v modified game.yaml:\n%s", args, got)
		}
	}

	// A valid version 2 file with a comment and non-canonical key order is left alone by both the real run and the dry run.
	const v2 = "# kept\nname: Demo\nversion: 2\nid: dev.example.demo\nappVersion: 1.0.0\nwindow: {height: 360, width: 640}\n"
	if err := os.WriteFile(path, []byte(v2), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"migrate", "-dry-run", dir}, {"migrate", dir}} {
		a, stdout, stderr := newTestApp(t)
		if code := run(args, a); code != 0 {
			t.Fatalf("game %v: exit %d, stderr=%q", args, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), "already at version 2") {
			t.Fatalf("game %v: stdout = %q", args, stdout.String())
		}
		if got := readFile(t, dir, project.FileName); got != v2 {
			t.Fatalf("game %v modified game.yaml:\n%s", args, got)
		}
	}
}

func TestMigrateRejectsConflictingFlags(t *testing.T) {
	a, _, _ := newTestApp(t)
	if code := run([]string{"migrate", "-check", "-dry-run"}, a); code != 2 {
		t.Fatalf("code = %d, want 2", code)
	}
}
