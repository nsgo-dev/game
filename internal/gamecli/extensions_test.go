package gamecli

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"testing"
)

func TestExtensionName(t *testing.T) {
	for _, tc := range []struct{ path, want string }{
		{"example.com/tools/cmd/game-bake", "bake"},
		{"example.com/tools/game-bake@v2", "bake"},
		{"example.com/tools/game-bake/v2", "bake"},
		{"example.com/tools/game-bake.exe", "bake"},
		{"example.com/tools/bake", ""},
		{"example.com/tools/game-", ""},
	} {
		if got := extensionName(tc.path); got != tc.want {
			t.Errorf("extensionName(%q) = %q, want %q", tc.path, got, tc.want)
		}
	}
}

func TestFindExtensionFromPathAndRun(t *testing.T) {
	dir := t.TempDir()
	project := filepath.Join(dir, "project")
	if err := os.Mkdir(project, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, "game.yaml"), []byte("version: 2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "bin")
	if err := os.Mkdir(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(dir, "out")
	script := filepath.Join(bin, "game-hello")
	body := "#!/bin/sh\nprintf '%s|%s|%s|%s' \"$1\" \"$GAME_EXTENSION\" \"$GAME_VERSION\" \"$GAME_PROJECT\" > \"" + outPath + "\"\nexit 7\n"
	if runtime.GOOS == "windows" {
		// Windows runs a file on PATH by an extension PATHEXT lists, so the extension is a batch file there, named in capitals to check the extension is matched in any case.
		script += ".CMD"
		body = "@echo off\r\n<nul set /p =\"%~1|%GAME_EXTENSION%|%GAME_VERSION%|%GAME_PROJECT%\" > \"" + outPath + "\"\r\nexit /b 7\r\n"
	}
	if err := os.WriteFile(script, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Chdir(project)
	ext, ok, err := findExtension("hello")
	if err != nil || !ok || ext.path != script {
		t.Fatalf("findExtension = %+v, %v, %v", ext, ok, err)
	}
	info := func() (*debug.BuildInfo, bool) {
		return &debug.BuildInfo{Main: debug.Module{Version: "v9.9.9"}}, true
	}
	var stdout, stderr bytes.Buffer
	if code := runExtension(ext, []string{"arg"}, info, &stdout, &stderr); code != 7 {
		t.Fatalf("exit code = %d, want 7 (stderr %q)", code, stderr.String())
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.Split(string(data), "|")
	if len(parts) != 4 || parts[0] != "arg" || parts[1] != "1" || parts[2] != "v9.9.9" || parts[3] != project {
		t.Fatalf("environment = %q", data)
	}
}

// fakePathExtension puts an executable game-<name> on PATH that writes a marker file when it runs, and returns that file's path.
func fakePathExtension(t *testing.T, name string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake extension is a shell script")
	}
	dir := t.TempDir()
	marker := filepath.Join(dir, "ran")
	body := "#!/bin/sh\n: > \"" + marker + "\"\n"
	if err := os.WriteFile(filepath.Join(dir, "game-"+name), []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return marker
}

func TestBuiltInCommandsTakePrecedenceOverExtensions(t *testing.T) {
	marker := fakePathExtension(t, "version")
	a, _, stderr := newTestApp(t)
	a.readBuildInfo = func() (*debug.BuildInfo, bool) { return testBuildInfo(), true }
	if code := run([]string{"version"}, a); code != 0 {
		t.Fatalf("game version exited %d: %s", code, stderr.String())
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("game version ran the game-version extension on PATH (%v)", err)
	}
}

func TestFindExtensionFromModuleTools(t *testing.T) {
	dir := t.TempDir()
	mod := "module example.com/game\n\ngo 1.24\n\ntool (\n\texample.com/healthkit/cmd/game-healthkit\n\texample.com/nsgo/cmd/nsgo\n)\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(mod), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	ext, ok, err := findExtension("healthkit")
	if err != nil || !ok || ext.tool != "example.com/healthkit/cmd/game-healthkit" || ext.source != "go tool example.com/healthkit/cmd/game-healthkit" {
		t.Fatalf("findExtension(healthkit) = %+v, %v, %v", ext, ok, err)
	}
	if _, ok, err := findExtension("nsgo"); ok || err != nil {
		t.Fatalf("findExtension(nsgo) = %v, %v; a tool without the game- prefix must not be an extension", ok, err)
	}

	mod += "\ntool example.com/other/game-healthkit/v2\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(mod), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, err = findExtension("healthkit")
	if err == nil || !strings.Contains(err.Error(), "example.com/healthkit/cmd/game-healthkit") || !strings.Contains(err.Error(), "example.com/other/game-healthkit/v2") {
		t.Fatalf("two tools serving healthkit: err = %v, want one naming both", err)
	}
}

// TestCommandReferenceLeavesOutExtensions keeps the committed command reference independent of the machine: an extension on PATH is offered by completion but is not a command of the reference.
func TestCommandReferenceLeavesOutExtensions(t *testing.T) {
	fakePathExtension(t, "zzlocal")
	t.Chdir(t.TempDir())
	has := func(specs []commandSpec) bool {
		for _, s := range specs {
			if s.name == "zzlocal" {
				return true
			}
		}
		return false
	}
	if has(commandSpecs()) {
		t.Error("commandSpecs includes the extension on PATH, so the reference would depend on the machine")
	}
	if !has(completionSpecs()) {
		t.Error("completionSpecs leaves out the extension on PATH")
	}
}
