package skills_test

import (
	"bytes"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/game/skills"
)

// Files and ReadFile define the versioned skill resource inventory consumed by both MCP servers.
func TestEmbeddedSkillInventoryIsCanonical(t *testing.T) {
	files := skills.Files()
	if len(files) == 0 {
		t.Fatal("skills.Files() is empty")
	}
	if !slices.IsSorted(files) {
		t.Fatalf("skills.Files() is not lexical: %v", files)
	}
	if slices.Contains(files, "") || slices.Contains(files, ".") {
		t.Fatalf("skills.Files() contains a directory path: %v", files)
	}
	if len(slices.Compact(slices.Clone(files))) != len(files) {
		t.Fatalf("skills.Files() contains duplicate paths: %v", files)
	}
	for _, rel := range files {
		if filepath.IsAbs(rel) || filepath.Clean(rel) != rel {
			t.Errorf("skill path %q is not a clean relative path", rel)
		}
		data, err := skills.ReadFile(rel)
		if err != nil {
			t.Errorf("ReadFile(%q): %v", rel, err)
			continue
		}
		if len(data) == 0 {
			t.Errorf("ReadFile(%q) is empty", rel)
		}
	}
}

func TestReadFileRefusesPathsOutsideTheSkill(t *testing.T) {
	for _, rel := range []string{"", ".", "../SKILL.md", "references/../SKILL.md", "/SKILL.md", "SKILL.md\x00"} {
		if data, err := skills.ReadFile(rel); err == nil {
			t.Errorf("ReadFile(%q) returned %d bytes, want an error", rel, len(data))
		}
	}

	want, err := skills.ReadFile("SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	again, err := skills.ReadFile("SKILL.md")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(want, again) {
		t.Fatal("ReadFile returned different bytes for the same embedded path")
	}
}
