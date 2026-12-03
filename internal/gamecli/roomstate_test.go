package gamecli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runRoomState(args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := run(append([]string{"roomstate"}, args...), &app{stdout: &out, stderr: &errOut})
	return code, out.String(), errOut.String()
}

func TestRoomStateGenerateAndCheck(t *testing.T) {
	dir := t.TempDir()
	schemaPath := filepath.Join(dir, "lobby.roomstate.yaml")
	const yamlSrc = `version: 1
package: lobby
root: LobbyState
structs:
  - name: LobbyState
    fields:
      - name: round
        type: u32
        view: all
`
	if err := os.WriteFile(schemaPath, []byte(yamlSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	if code, _, errOut := runRoomState("-in", dir, "-check"); code == 0 {
		t.Fatalf("expected -check before generation to fail, got 0 (stderr: %s)", errOut)
	}

	code, out, errOut := runRoomState("-in", dir, "-out", dir)
	if code != 0 {
		t.Fatalf("generate exit %d, stderr=%s", code, errOut)
	}
	wantPath := filepath.Join(dir, "lobby_roomstate.go")
	if !strings.Contains(out, wantPath) {
		t.Fatalf("stdout %q missing %q", out, wantPath)
	}
	if _, err := os.Stat(wantPath); err != nil {
		t.Fatalf("generated file missing: %v", err)
	}

	if code, _, errOut := runRoomState("-in", dir, "-check"); code != 0 {
		t.Fatalf("expected -check after generation to succeed, got %d (stderr: %s)", code, errOut)
	}

	if err := os.WriteFile(wantPath, []byte("// stale\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := runRoomState("-in", dir, "-check"); code == 0 || !strings.Contains(errOut, "out of date") {
		t.Fatalf("expected stale -check failure, got code=%d stderr=%q", code, errOut)
	}
}
