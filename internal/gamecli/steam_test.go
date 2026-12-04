package gamecli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const steamTestYAML = `version: 2
name: Demo
id: dev.example.demo
appVersion: 1.0.0
window:
  width: 1280
  height: 800
input:
  actions:
    - name: jump
      bindings:
        - kind: gamepadButton
          button: south
  contexts:
    - name: menu
      actions:
        - name: confirm
  vectors:
    - name: move
      stick: left
`

func TestSteamActionsWritesAndChecksTheActionsFile(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "game.yaml"), []byte(steamTestYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "game_actions_480.vdf")

	a, stdout, stderr := newTestApp(t)
	if code := run([]string{"steam", "-check", "-appid", "480", "actions", dir}, a); code != 1 || !strings.Contains(stderr.String(), "does not exist") {
		t.Fatalf("check before writing: exit %d, stderr %q", code, stderr)
	}

	a, stdout, stderr = newTestApp(t)
	if code := run([]string{"steam", "actions", "-appid", "480", dir}, a); code != 0 {
		t.Fatalf("steam actions: exit %d: %s", code, stderr)
	}
	if !strings.Contains(stdout.String(), "2 action sets") {
		t.Fatalf("stdout = %q", stdout)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"In Game Actions"`, `"menu"`, `"jump"	"#Action_jump"`, `"input_mode"	"joystick_move"`} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("actions file lacks %s:\n%s", want, data)
		}
	}

	a, stdout, stderr = newTestApp(t)
	if code := run([]string{"steam", "actions", "-appid", "480", "-check", dir}, a); code != 0 || !strings.Contains(stdout.String(), "ok") {
		t.Fatalf("check after writing: exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}

	if err := os.WriteFile(path, append(data, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	a, _, stderr = newTestApp(t)
	if code := run([]string{"steam", "actions", "-appid", "480", "-check", dir}, a); code != 1 || !strings.Contains(stderr.String(), "does not match") {
		t.Fatalf("check of a stale file: exit %d, stderr %q", code, stderr)
	}

	a, _, stderr = newTestApp(t)
	if code := run([]string{"steam", "actions", dir}, a); code != 2 || !strings.Contains(stderr.String(), "-appid") {
		t.Fatalf("without -appid: exit %d, stderr %q", code, stderr)
	}
}
