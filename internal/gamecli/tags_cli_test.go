package gamecli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckReportsUndeclaredInventoryTagAndMvTagRenames(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"tags.yaml": `version: 1
tags:
  - name: status.debuff.poison
    description: Damage over time
  - name: item.consumable.healing
`,
		"data/items.yaml": `version: 1
items:
  - id: vial
    tags:
      - item.consumable.healing
      - poisoned
`,
	})

	// game check reports the undeclared tag with file, line, field path and suggestion.
	a, stdout, stderr := newTestApp(t)
	if code := run([]string{"check", dir}, a); code != 1 {
		t.Fatalf("check exit %d, want 1 (stdout: %s, stderr: %s)", code, stdout, stderr)
	}
	wantPrefix := filepath.Join(dir, "data", "items.yaml") + ":6: items[0].tags[1]: undeclared tag \"poisoned\""
	if !strings.Contains(stderr.String(), wantPrefix) || !strings.Contains(stderr.String(), `did you mean "status.debuff.poison"`) {
		t.Fatalf("check stderr = %q, want prefix %q and suggestion", stderr.String(), wantPrefix)
	}

	// Fix the typo in items.yaml, then verify game check passes.
	writeFiles(t, dir, map[string]string{
		"data/items.yaml": `version: 1
items:
  - id: vial
    tags:
      - item.consumable.healing
      - status.debuff.poison
`,
	})
	a, stdout, stderr = newTestApp(t)
	if code := run([]string{"check", dir}, a); code != 0 {
		t.Fatalf("check exit %d after fix, want 0 (stderr: %s)", code, stderr)
	}
	if !strings.Contains(stdout.String(), "1 tag registry: no problems") {
		t.Fatalf("check stdout = %q, want tag registry summary", stdout.String())
	}

	// game mv -tag renames status.debuff.poison -> status.debuff.venom across files.
	a, stdout, stderr = newTestApp(t)
	if code := run([]string{"mv", "-in", dir, "-tag", "status.debuff.poison", "status.debuff.venom"}, a); code != 0 {
		t.Fatalf("mv -tag exit %d, want 0 (stderr: %s)", code, stderr)
	}
	if !strings.Contains(stdout.String(), "status.debuff.poison") {
		t.Fatalf("mv -tag stdout = %q, expected update summary", stdout.String())
	}
	gotItems, err := os.ReadFile(filepath.Join(dir, "data", "items.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(gotItems), "status.debuff.venom") || strings.Contains(string(gotItems), "status.debuff.poison") {
		t.Fatalf("items.yaml not rewritten:\n%s", gotItems)
	}

	// game check still passes after the rename.
	a, _, stderr = newTestApp(t)
	if code := run([]string{"check", dir}, a); code != 0 {
		t.Fatalf("check after mv -tag exit %d, want 0 (stderr: %s)", code, stderr)
	}

	// Combining -text-key and -tag fails with usage error (exit 2).
	a, _, stderr = newTestApp(t)
	if code := run([]string{"mv", "-in", dir, "-text-key", "-tag", "a", "b"}, a); code != 2 {
		t.Fatalf("mv -text-key -tag exit %d, want 2 (stderr: %s)", code, stderr)
	}
}
