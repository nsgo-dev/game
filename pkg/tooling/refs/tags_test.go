package refs_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/game/pkg/tooling/refs"
)

func TestPlanRenameTagAcrossFiles(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"tags.yaml": `# Project gameplay tags
version: 1
tags:
  - name: status.debuff.poison
    description: Deals damage over time
  - name: status.debuff.stun
  - name: ability.fire
`,
		"data/items.yaml": `version: 1
items:
  - id: vial
    tags: [status.debuff.poison, ability.fire]
`,
		"data/board.yaml": `version: 1
card_size:
  w: 63
  h: 88
slots:
  - id: afflictions
    rect: {x: 0, y: 0, w: 100, h: 100}
    layout:
      stack: {}
    accepts:
      - status.debuff
      - status.debuff.poison
`,
		"data/cues.yaml": `version: 1
cues:
  - tag: status.debuff.poison
    whileActive: true
    animation: poison_loop
`,
		"data/stats.yaml": `version: 1
stats:
  - name: hp
    base: 100
effects:
  - name: venom
    kind: timed
    steps: 30
    grantTags: [status.debuff.poison]
    immuneTo: [status.debuff.stun]
    modifiers:
      - stat: hp
        op: add
        value: -2
`,
		"data/filter.query.yaml": `all:
  - status.debuff
  - any:
      - status.debuff.poison
`,
	}
	for rel, content := range files {
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// Rename leaf tag status.debuff.poison -> status.debuff.venom.
	plan, err := refs.PlanRenameTag(os.DirFS(dir), "status.debuff.poison", "status.debuff.venom")
	if err != nil {
		t.Fatalf("PlanRenameTag: %v", err)
	}
	if len(plan.UpdatedTags) != 6 || len(plan.Writes) != 6 {
		t.Fatalf("updated %d tags across %d files, want 6 across 6", len(plan.UpdatedTags), len(plan.Writes))
	}
	if err := plan.Apply(dir); err != nil {
		t.Fatalf("Apply: %v", err)
	}

	tagsData, err := os.ReadFile(filepath.Join(dir, "tags.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(tagsData), "# Project gameplay tags") || !strings.Contains(string(tagsData), "name: status.debuff.venom") || strings.Contains(string(tagsData), "status.debuff.poison") {
		t.Fatalf("tags.yaml not rewritten cleanly:\n%s", tagsData)
	}
	itemsData, err := os.ReadFile(filepath.Join(dir, "data/items.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(itemsData), "tags: [status.debuff.venom, ability.fire]") {
		t.Fatalf("items.yaml unexpected:\n%s", itemsData)
	}

	// Rename parent prefix status.debuff -> status.ailment across all descendants.
	plan2, err := refs.PlanRenameTag(os.DirFS(dir), "status.debuff", "status.ailment")
	if err != nil {
		t.Fatalf("PlanRenameTag parent prefix: %v", err)
	}
	if err := plan2.Apply(dir); err != nil {
		t.Fatalf("Apply parent prefix: %v", err)
	}
	queryData, err := os.ReadFile(filepath.Join(dir, "data/filter.query.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(queryData), "- status.ailment\n") || !strings.Contains(string(queryData), "- status.ailment.venom\n") {
		t.Fatalf("filter.query.yaml unexpected:\n%s", queryData)
	}
}

func TestPlanRenameTagRejectsCollisionAndInvalidNames(t *testing.T) {
	fsys := fstest.MapFS{
		"tags.yaml": {Data: []byte("version: 1\ntags:\n  - name: status.debuff.poison\n  - name: status.debuff.venom\n")},
	}
	if _, err := refs.PlanRenameTag(fsys, "status.debuff.poison", "status.debuff.venom"); err == nil {
		t.Fatal("expected collision error")
	}
	if _, err := refs.PlanRenameTag(fsys, "bad..name", "status.ok"); err == nil {
		t.Fatal("expected invalid from tag error")
	}
	if _, err := refs.PlanRenameTag(fsys, "status.debuff.poison", "status.debuff.poison"); err == nil {
		t.Fatal("expected no-op error")
	}
	if _, err := refs.PlanRenameTag(fsys, "status.missing", "status.other"); err == nil {
		t.Fatal("expected not-found error")
	}
}
