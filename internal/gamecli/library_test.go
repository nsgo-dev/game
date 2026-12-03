package gamecli

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/editor"
	"github.com/nsgo-dev/game/pkg/project"
	"github.com/nsgo-dev/game/pkg/tooling/library"
	"github.com/nsgo-dev/game/pkg/tooling/templatemeta"
)

// repoLibrary is the shared library in this repository's library directory.
var repoLibrary = filepath.Join("..", "..", "library")

const libraryProject = "version: 2\nname: Cave Run\nid: dev.example.caverun\nappVersion: 0.1.0\nwindow:\n  width: 320\n  height: 180\n"

func TestLibraryInstallsListsAndRemovesAPack(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{project.FileName: libraryProject})
	game := func(args ...string) string {
		t.Helper()
		a, stdout, stderr := newTestApp(t)
		args = append([]string{"library", "-index", repoLibrary, "-project", dir}, args...)
		if code := run(args, a); code != 0 {
			t.Fatalf("%q exit %d (stderr: %s)", args, code, stderr)
		}
		return stdout.String()
	}

	if got, want := game("list", "dungeon"), "PACK           KIND   VERSION  INSTALLED  DESCRIPTION\ndungeon-tiles  asset  1.0.0    -          A 16x16 stone floor tile and brick wall tile with a TexturePacker atlas.\n"; got != want {
		t.Fatalf("list = %q, want %q", got, want)
	}
	if got, want := game("install", "dungeon-tiles"), "installed dungeon-tiles 1.0.0 into packs/dungeon-tiles (3 files)\n"; got != want {
		t.Fatalf("install = %q, want %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(dir, "packs", "dungeon-tiles", "tiles.json")); err != nil {
		t.Fatal(err)
	}
	if got := game("-kind", "asset", "list"); !strings.Contains(got, "1.0.0    1.0.0") {
		t.Fatalf("list after the install does not show it installed: %q", got)
	}
	if got, want := game("install", "dungeon-tiles"), "dungeon-tiles 1.0.0 is already installed in packs/dungeon-tiles\n"; got != want {
		t.Fatalf("installing again = %q, want %q", got, want)
	}
	if got, want := game("remove", "dungeon-tiles"), "removed dungeon-tiles 1.0.0 from packs/dungeon-tiles (3 files)\n"; got != want {
		t.Fatalf("remove = %q, want %q", got, want)
	}
	if data, _ := os.ReadFile(filepath.Join(dir, project.FileName)); string(data) != libraryProject {
		t.Fatalf("game.yaml after the removal = %q", data)
	}
}

func TestLibraryInstallIntoAnotherDirectory(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{project.FileName: libraryProject})
	a, stdout, stderr := newTestApp(t)
	if code := run([]string{"library", "-index", repoLibrary, "-project", dir, "-dir", "assets/tiles", "install", "dungeon-tiles"}, a); code != 0 {
		t.Fatalf("exit %d (stderr: %s)", code, stderr)
	}
	if !strings.Contains(stdout.String(), "into assets/tiles") {
		t.Fatalf("stdout = %q", stdout)
	}
	if _, err := os.Stat(filepath.Join(dir, "assets", "tiles", "tiles.png")); err != nil {
		t.Fatal(err)
	}

	// Installing it again without -dir keeps it where it is rather than moving it to the manifest's directory.
	a, stdout, stderr = newTestApp(t)
	if code := run([]string{"library", "-index", repoLibrary, "-project", dir, "install", "dungeon-tiles"}, a); code != 0 {
		t.Fatalf("exit %d (stderr: %s)", code, stderr)
	}
	if got, want := stdout.String(), "dungeon-tiles 1.0.0 is already installed in assets/tiles\n"; got != want {
		t.Fatalf("installing again = %q, want %q", got, want)
	}
	if _, err := os.Stat(filepath.Join(dir, "packs")); !os.IsNotExist(err) {
		t.Fatalf("installing again wrote the manifest's directory: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "assets", "tiles", "tiles.png")); err != nil {
		t.Fatal(err)
	}
}

func TestLibraryDigestMatchesTheIndex(t *testing.T) {
	lib, err := library.OpenFS(os.DirFS(repoLibrary), library.IndexFileName)
	if err != nil {
		t.Fatal(err)
	}
	entry, _ := lib.Index.Find("dungeon-tiles")
	a, stdout, stderr := newTestApp(t)
	if code := run([]string{"library", "digest", filepath.Join(repoLibrary, "packs", "dungeon-tiles")}, a); code != 0 {
		t.Fatalf("exit %d (stderr: %s)", code, stderr)
	}
	if got := stdout.String(); got != entry.SHA256+"\n" {
		t.Fatalf("digest = %q, want %q", got, entry.SHA256)
	}
}

func TestLibraryRefusesWrongCalls(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"library"}, 2, "expected one of list, install, remove, digest"},
		{[]string{"library", "fetch"}, 2, `unknown verb "fetch"`},
		{[]string{"library", "install"}, 2, "needs the name of a pack"},
		{[]string{"library", "remove"}, 2, "needs the name of an installed pack"},
		{[]string{"library", "digest"}, 2, "one pack directory"},
		{[]string{"library", "-kind", "asset", "install", "x"}, 2, "-kind is for list"},
		{[]string{"library", "-kind", "music", "list"}, 2, `-kind "music"`},
		{[]string{"library", "-dir", "x", "list"}, 2, "-dir is for install"},
		{[]string{"library", "-dir", "x", "install", "a", "b"}, 2, "one pack, not 2"},
		{[]string{"library", "-index", repoLibrary, "-project", dir, "install", "dungeon-tiles"}, 1, "no game.yaml"},
		{[]string{"library", "-index", repoLibrary, "-project", dir, "list", "nothing-like-this"}, 0, "no packs or plugins match"},
		{[]string{"library", "-project", dir, "remove", "dungeon-tiles"}, 1, "game.yaml"},
	} {
		a, _, stderr := newTestApp(t)
		if code := run(c.args, a); code != c.code || !strings.Contains(stderr.String(), c.want) {
			t.Errorf("%q exit %d, stderr %q; want exit %d and %q", c.args, code, stderr, c.code, c.want)
		}
	}
}

func TestEditorShowsTheLibrary(t *testing.T) {
	a, _, stderr := newTestApp(t)
	var opened *editor.Editor
	a.launch = func(ed *editor.Editor) { opened = ed }
	if code := run([]string{"editor", "-library", repoLibrary}, a); code != 0 {
		t.Fatalf("exit %d (stderr: %s)", code, stderr)
	}
	if opened == nil || opened.Library == nil {
		t.Fatalf("launched %+v, want an editor with the library", opened)
	}
	if _, ok := opened.Library.Index.Find("dungeon-tiles"); !ok {
		t.Fatal("the editor's library lacks the sample pack")
	}
	a, _, stderr = newTestApp(t)
	if code := run([]string{"editor", "-library", filepath.Join(t.TempDir(), "none")}, a); code != 1 {
		t.Fatalf("a missing library: exit %d (stderr: %s)", code, stderr)
	}
}

func TestLibraryInstallCharacterPackIntoAction3D(t *testing.T) {
	stubGo(t, nil)
	savedStd := isStdPackage
	isStdPackage = func(string) (bool, error) { return false, nil }
	t.Cleanup(func() { isStdPackage = savedStd })

	dir := filepath.Join(t.TempDir(), "myaction")
	a, _, stderr := newTestApp(t)
	if code := run([]string{"new", "-template", "action3d", "-module", "example.com/myaction", "-ci", "none", dir}, a); code != 0 {
		t.Fatalf("game new action3d exit %d (stderr: %s)", code, stderr)
	}

	rawMeta, err := os.ReadFile(filepath.Join(dir, templatemeta.File))
	if err != nil {
		t.Fatal(err)
	}
	meta, err := templatemeta.Parse(rawMeta)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(meta.CompatiblePacks, "cc0-adventurers") {
		t.Fatalf("action3d template.yaml compatiblePacks = %v, want cc0-adventurers", meta.CompatiblePacks)
	}

	a, stdout, stderr := newTestApp(t)
	if code := run([]string{"library", "-index", repoLibrary, "-project", dir, "install", "cc0-adventurers"}, a); code != 0 {
		t.Fatalf("game library install cc0-adventurers exit %d (stderr: %s)", code, stderr)
	}
	if !strings.Contains(stdout.String(), "installed cc0-adventurers") {
		t.Fatalf("install stdout = %q", stdout.String())
	}

	a, _, stderr = newTestApp(t)
	if code := run([]string{"check", dir}, a); code != 0 {
		t.Fatalf("game check after install exit %d (stderr: %s)", code, stderr)
	}

	a, stdout, stderr = newTestApp(t)
	if code := run([]string{"credits", "-in", filepath.Join(dir, project.FileName)}, a); code != 0 {
		t.Fatalf("game credits after install exit %d (stderr: %s)", code, stderr)
	}
	out := stdout.String()
	for _, want := range []string{
		"| `packs/cc0-adventurers/knight.gltf` | nsgo-dev/game contributors | CC0-1.0 |",
		"| `packs/cc0-adventurers/mage.gltf` | nsgo-dev/game contributors | CC0-1.0 |",
		"[CC0-1.0](https://spdx.org/licenses/CC0-1.0.html) | 2 |",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("game credits output missing %q:\n%s", want, out)
		}
	}
}

func TestLibraryListsGoPlugins(t *testing.T) {
	const sum = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
	libDir, dir := t.TempDir(), t.TempDir()
	writeFiles(t, libDir, map[string]string{library.IndexFileName: `version: 2
packs:
  - {name: ward-art, kind: asset, packVersion: 1.0.0, description: Ward sprites., license: CC0-1.0, source: a, sha256: ` + sum + `}
plugins:
  - {name: healthkit, module: example.com/healthkit, version: 1.3.0, engine: '^0.4', description: Health component and ward panel., license: MIT, manifestSHA256: ` + sum + `}
  - {name: navkit, module: example.com/navkit, version: 0.2.0, engine: '^0.4', description: Crowd pathfinding., license: MIT, manifestSHA256: ` + sum + `}
`})
	writeFiles(t, dir, map[string]string{
		project.FileName: libraryProject + "plugins:\n  - name: healthkit\n    module: example.com/healthkit\n",
		"go.mod":         "module example.com/caverun\n\ngo 1.27\n\nrequire example.com/healthkit v1.2.0\n",
	})
	list := func(args ...string) string {
		t.Helper()
		a, stdout, stderr := newTestApp(t)
		args = append([]string{"library", "-index", libDir, "-project", dir}, args...)
		if code := run(args, a); code != 0 {
			t.Fatalf("%q exit %d (stderr: %s)", args, code, stderr)
		}
		return stdout.String()
	}
	want := "PACK      KIND   VERSION  INSTALLED  DESCRIPTION\n" +
		"ward-art  asset  1.0.0    -          Ward sprites.\n" +
		"\n" +
		"PLUGIN     MODULE                 VERSION  INSTALLED  DESCRIPTION\n" +
		"healthkit  example.com/healthkit  1.3.0    1.2.0      Health component and ward panel.\n"
	if got := list("list", "ward"); got != want {
		t.Fatalf("list ward =\n%s\nwant\n%s", got, want)
	}
	want = "PLUGIN  MODULE              VERSION  INSTALLED  DESCRIPTION\n" +
		"navkit  example.com/navkit  0.2.0    -          Crowd pathfinding.\n"
	if got := list("list", "crowd"); got != want {
		t.Fatalf("list crowd =\n%s\nwant\n%s", got, want)
	}
	if got := list("-kind", "asset", "list", "ward"); strings.Contains(got, "PLUGIN") {
		t.Fatalf("-kind listed plugins:\n%s", got)
	}
}
