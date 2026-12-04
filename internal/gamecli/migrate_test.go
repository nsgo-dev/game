package gamecli

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/cutscene"
	"github.com/nsgo-dev/game/pkg/project"
	"github.com/nsgo-dev/game/pkg/sceneformat"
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
	if !strings.Contains(stdout.String(), "0 file(s) migrated, 1 up to date") {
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

	t.Run("check refuses an invalid version 2 file", func(t *testing.T) {
		dir := t.TempDir()
		v2 := "version: 2\nname: Bad\nid: dev.example.bad\nappVersion: 0.1.0\nwindow: {width: 640, height: 360}\ntheme: dark\n"
		if err := os.WriteFile(filepath.Join(dir, project.FileName), []byte(v2), 0o644); err != nil {
			t.Fatal(err)
		}
		a, _, stderr := newTestApp(t)
		if code := run([]string{"migrate", "-check", dir}, a); code != 1 || !strings.Contains(stderr.String(), "theme") {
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
		if !strings.Contains(stdout.String(), "would migrate "+path+": project version 1 to 2") {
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
	for args, want := range map[[3]string]string{
		{"migrate", "-dry-run", dir}: "0 file(s) would be migrated, 1 up to date",
		{"migrate", dir}:             "0 file(s) migrated, 1 up to date",
		{"migrate", path}:            "already at project version 2",
	} {
		args := slices.DeleteFunc(args[:], func(s string) bool { return s == "" })
		a, stdout, stderr := newTestApp(t)
		if code := run(args, a); code != 0 {
			t.Fatalf("game %v: exit %d, stderr=%q", args, code, stderr.String())
		}
		if !strings.Contains(stdout.String(), want) {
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

func TestMigrateUpgradesScenesCutscenesAndGameYAML(t *testing.T) {
	files := map[string]string{
		project.FileName:                "version: 1\nname: Bare\nid: dev.example.bare\nappVersion: 0.1.0\nwindow:\n  width: 640\n  height: 360\neditor: {}\n",
		"scenes/hall.scene.yaml":        "# yaml-language-server: $schema=https://nsgo.games/schemas/scene.v1.json\nversion: 1\nname: Hall\nlayers:\n  - name: props\n    objects:\n      - id: button\n        x: 40\n",
		"scenes/room.scene.yaml":        "version: 2\nname: Room\nlayers:\n  - name: props\n    objects:\n      - id: hall\n        scene: scenes/hall.scene.yaml\n",
		"scenes/sky.scene.yaml":         "version: 3\nname: Sky\nlayers:\n  - name: far\n    parallaxX: 0.5\n",
		"cutscenes/intro.cutscene.yaml": "version: 1\nsource: asset:cutscenes/intro.mp4\nskippable: true\n",
	}
	dir := t.TempDir()
	for name, data := range files {
		writeFile(t, filepath.Join(dir, filepath.FromSlash(name)), data)
	}
	unchanged := func(args []string) {
		t.Helper()
		for name, data := range files {
			if got := readFile(t, dir, name); got != data {
				t.Fatalf("game %v modified %s:\n%s", args, name, got)
			}
		}
	}
	hall := filepath.Join(dir, "scenes", "hall.scene.yaml")

	args := []string{"migrate", dir, "-check"}
	a, _, stderr := newTestApp(t)
	if code := run(args, a); code != 1 || !strings.Contains(stderr.String(), "5 file(s) need migration") || !strings.Contains(stderr.String(), hall+": scene version 1 is behind version 4") {
		t.Fatalf("game %v: exit %d, stderr=%q", args, code, stderr.String())
	}
	unchanged(args)

	args = []string{"migrate", "-dry-run", dir}
	a, stdout, stderr := newTestApp(t)
	if code := run(args, a); code != 0 {
		t.Fatalf("game %v: exit %d, stderr=%q", args, code, stderr.String())
	}
	for _, want := range []string{"would migrate " + hall + ": scene version 1 to 4", "cutscene version 1 to 2", "project version 1 to 2", "5 file(s) would be migrated, 0 up to date"} {
		if !strings.Contains(stdout.String(), want) {
			t.Fatalf("game %v: stdout %q lacks %q", args, stdout.String(), want)
		}
	}
	unchanged(args)

	// -to pins scenes at version 3 for a staged upgrade.
	args = []string{"migrate", dir, "-to", "scene=3", "-to=cutscene=1"}
	a, stdout, stderr = newTestApp(t)
	if code := run(args, a); code != 0 {
		t.Fatalf("game %v: exit %d, stderr=%q", args, code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "3 file(s) migrated, 2 up to date") || !strings.HasPrefix(readFile(t, dir, "scenes/hall.scene.yaml"), sceneformat.SchemaCommentV3+"\nversion: 3\n") {
		t.Fatalf("game %v: stdout %q, hall:\n%s", args, stdout.String(), readFile(t, dir, "scenes/hall.scene.yaml"))
	}
	if got := readFile(t, dir, "cutscenes/intro.cutscene.yaml"); got != files["cutscenes/intro.cutscene.yaml"] {
		t.Fatalf("cutscene pinned at version 1 was rewritten:\n%s", got)
	}

	a, stdout, stderr = newTestApp(t)
	if code := run([]string{"migrate", dir}, a); code != 0 {
		t.Fatalf("game migrate: exit %d, stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "4 file(s) migrated, 1 up to date") {
		t.Fatalf("game migrate stdout %q", stdout.String())
	}
	migrated := map[string]string{}
	for name := range files {
		migrated[name] = readFile(t, dir, name)
	}
	doc, err := sceneformat.Parse([]byte(migrated["scenes/sky.scene.yaml"]))
	if err != nil || doc.Version != sceneformat.CurrentVersion {
		t.Fatalf("sky scene after migrate: %v\n%s", err, migrated["scenes/sky.scene.yaml"])
	}
	if c, err := cutscene.Parse([]byte(migrated["cutscenes/intro.cutscene.yaml"])); err != nil || c.Version != cutscene.CurrentVersion {
		t.Fatalf("cutscene after migrate: %v\n%s", err, migrated["cutscenes/intro.cutscene.yaml"])
	}
	// Round trip through each format's own load and save changes nothing.
	if out, err := sceneformat.Encode(doc); err != nil || string(out) != migrated["scenes/sky.scene.yaml"] {
		t.Fatalf("sky scene does not round-trip (%v):\n%s", err, out)
	}

	// Idempotent: a second run writes nothing, and -check passes.
	a, stdout, stderr = newTestApp(t)
	if code := run([]string{"migrate", dir}, a); code != 0 || !strings.Contains(stdout.String(), "0 file(s) migrated, 5 up to date") {
		t.Fatalf("second migrate: exit %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
	}
	for name, data := range migrated {
		if got := readFile(t, dir, name); got != data {
			t.Fatalf("second migrate changed %s", name)
		}
	}
	a, _, stderr = newTestApp(t)
	if code := run([]string{"migrate", "-check", dir}, a); code != 0 {
		t.Fatalf("migrate -check after migration: exit %d, stderr=%q", code, stderr.String())
	}
}

func TestMigrateWritesNothingWhenAnyFileFails(t *testing.T) {
	dir := t.TempDir()
	const good = "version: 1\nsource: asset:cutscenes/intro.mp4\n"
	writeFile(t, filepath.Join(dir, filepath.FromSlash("cutscenes/intro.cutscene.yaml")), good)
	writeFile(t, filepath.Join(dir, filepath.FromSlash("scenes/future.scene.yaml")), "version: 99\n")
	a, _, stderr := newTestApp(t)
	if code := run([]string{"migrate", dir}, a); code != 1 || !strings.Contains(stderr.String(), "nothing was migrated") || !strings.Contains(stderr.String(), "scenes/future.scene.yaml: scene version 99 is newer") {
		t.Fatalf("exit %d, stderr=%q", code, stderr.String())
	}
	if got := readFile(t, dir, "cutscenes/intro.cutscene.yaml"); got != good {
		t.Fatalf("cutscene written although another file failed:\n%s", got)
	}

	for _, to := range []string{"sceen=3", "scene=9", "scene"} {
		a, _, stderr := newTestApp(t)
		if code := run([]string{"migrate", "-to", to, dir}, a); code != 2 {
			t.Errorf("-to %s: exit %d, stderr=%q", to, code, stderr.String())
		}
	}
}
