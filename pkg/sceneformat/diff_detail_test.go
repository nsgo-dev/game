package sceneformat

import (
	"testing"
)

func TestDiffObjectDetailsReportsMovesParentAndFields(t *testing.T) {
	before := &SceneDoc{Version: 2, Layers: []LayerDoc{
		{Name: "world", Objects: []ObjectDoc{
			{ID: "door", Name: "Door", X: 10, Y: 20, Components: map[string]any{"health": map[string]any{"max": 2}}},
			{ID: "crate", Sprite: &SpriteRef{Atlas: "props", Frame: "crate"}},
			{ID: "enemy_1", Scene: "scenes/enemy.scene.yaml", Overrides: map[string]ObjectOverride{"body": {X: Float32(4)}}},
			{ID: "holder", Children: []ObjectDoc{{ID: "gem"}}},
		}},
		{Name: "ui"},
	}}
	after := &SceneDoc{Version: 2, Layers: []LayerDoc{
		{Name: "world", Objects: []ObjectDoc{
			{ID: "door", Name: "Door", X: 30, Y: 20, Components: map[string]any{"health": map[string]any{"max": 5}}},
			{ID: "enemy_1", Scene: "scenes/enemy.scene.yaml", Overrides: map[string]ObjectOverride{"body": {X: Float32(9)}}},
			{ID: "holder", Children: []ObjectDoc{{ID: "gem"}, {ID: "guard", Name: "Guard"}}},
			{ID: "lever", Name: "Lever"},
		}},
		{Name: "ui"},
	}}

	details := DiffObjectDetails(before, after)
	if len(details) != 5 {
		t.Fatalf("details = %+v, want 5 changes", details)
	}
	// Removed and changed objects come first, in the first scene's document order, then added objects.
	if details[0].ID != "door" || details[0].Kind != ObjectChanged ||
		details[1].ID != "crate" || details[1].Kind != ObjectRemoved ||
		details[2].ID != "enemy_1" || details[2].Kind != ObjectChanged {
		t.Fatalf("change order = %+v", details)
	}

	door := details[0]
	if door.OldLayer != "world" || door.Layer != "world" || door.Name != "Door" {
		t.Fatalf("door detail = %+v", door)
	}
	assertDiffField(t, door.Fields, "x", "10", "30")
	assertDiffField(t, door.Fields, "components.health.max", "2", "5")

	enemy := details[2]
	assertDiffField(t, enemy.Fields, "overrides.body.x", "4", "9")

	removed := details[1]
	if removed.Before == nil || removed.After != nil || removed.Name != "crate" || removed.Layer != "world" {
		t.Fatalf("removed crate = %+v", removed)
	}

	added := details[3]
	if added.ID != "guard" || added.Kind != ObjectAdded || added.Name != "Guard" || added.Layer != "world" || added.Parent != "holder" || added.After == nil {
		t.Fatalf("added guard = %+v", added)
	}
	if details[4].ID != "lever" || details[4].Kind != ObjectAdded {
		t.Fatalf("added lever = %+v", details[4])
	}
}

func TestDiffObjectDetailsReportsLayerAndParentMoves(t *testing.T) {
	before := &SceneDoc{Version: 2, Layers: []LayerDoc{
		{Name: "world", Objects: []ObjectDoc{
			{ID: "holder_a", Children: []ObjectDoc{{ID: "gem", Sprite: &SpriteRef{Frame: "gem"}}}},
			{ID: "holder_b"},
		}},
		{Name: "ui"},
	}}
	after := &SceneDoc{Version: 2, Layers: []LayerDoc{
		{Name: "world", Objects: []ObjectDoc{
			{ID: "holder_a"},
			{ID: "holder_b", Children: []ObjectDoc{{ID: "gem", Sprite: &SpriteRef{Frame: "gem"}}}},
		}},
		{Name: "ui"},
	}}

	details := DiffObjectDetails(before, after)
	if len(details) != 1 {
		t.Fatalf("details = %+v, want only gem changed", details)
	}
	if details[0].ID != "gem" || details[0].Kind != ObjectChanged {
		t.Fatalf("detail = %+v, want gem changed", details[0])
	}
	assertDiffField(t, details[0].Fields, "parent", "holder_a", "holder_b")
}

func TestDiffObjectDetailsReportsLayerMove(t *testing.T) {
	before := &SceneDoc{Version: 1, Layers: []LayerDoc{
		{Name: "world", Objects: []ObjectDoc{{ID: "crate"}}},
		{Name: "ui"},
	}}
	after := &SceneDoc{Version: 1, Layers: []LayerDoc{
		{Name: "world"},
		{Name: "ui", Objects: []ObjectDoc{{ID: "crate"}}},
	}}
	details := DiffObjectDetails(before, after)
	if len(details) != 1 || details[0].ID != "crate" {
		t.Fatalf("details = %+v, want crate changed", details)
	}
	if details[0].OldLayer != "world" || details[0].Layer != "ui" {
		t.Fatalf("crate layers = %q → %q", details[0].OldLayer, details[0].Layer)
	}
	assertDiffField(t, details[0].Fields, "layer", "world", "ui")
}

func TestDiffSceneFieldsReportsInheritanceAndOverrides(t *testing.T) {
	before := &SceneDoc{Version: 2, Name: "Boss", Inherits: "scenes/enemy.scene.yaml",
		Overrides:      map[string]ObjectOverride{"body": {X: Float32(4)}},
		LayerOverrides: map[string]LayerOverride{"hud": {Visible: Bool(false)}}}
	after := &SceneDoc{Version: 2, Name: "Boss Fight", Inherits: "scenes/enemy.scene.yaml",
		Overrides:      map[string]ObjectOverride{"body": {X: Float32(9)}},
		LayerOverrides: map[string]LayerOverride{"hud": {Visible: Bool(true)}}}

	fields := DiffSceneFields(before, after)
	assertDiffField(t, fields, "name", "Boss", "Boss Fight")
	assertDiffField(t, fields, "overrides.body.x", "4", "9")
	assertDiffField(t, fields, "layerOverrides.hud.visible", "false", "true")
	if len(fields) != 3 {
		t.Fatalf("fields = %+v, want 3", fields)
	}
}

func TestDiffYAMLFieldsComparesPrefabDocuments(t *testing.T) {
	before := []byte("version: 1\nname: slime\ncomponents:\n  health:\n    max: 2\n")
	after := []byte("version: 1\ninherits: prefabs/base.prefab.yaml\nname: slime_blue\ncomponents:\n  health:\n    max: 3\n  patrol:\n    speed: 24\n")
	fields, err := DiffYAMLFields(before, after)
	if err != nil {
		t.Fatal(err)
	}
	assertDiffField(t, fields, "components.health.max", "2", "3")
	assertDiffField(t, fields, "inherits", "", "prefabs/base.prefab.yaml")
	assertDiffField(t, fields, "name", "slime", "slime_blue")
	assertDiffField(t, fields, "components.patrol.speed", "", "24")
	if len(fields) != 4 {
		t.Fatalf("fields = %+v, want 4", fields)
	}

	if _, err := DiffYAMLFields([]byte("a: ["), nil); err == nil {
		t.Fatal("DiffYAMLFields accepted invalid YAML")
	}
	if fields, err := DiffYAMLFields(nil, nil); err != nil || len(fields) != 0 {
		t.Fatalf("DiffYAMLFields(nil, nil) = %+v, %v", fields, err)
	}
	if got := yamlNodeDisplay(nil); got != "null" {
		t.Fatalf("yamlNodeDisplay(nil) = %q", got)
	}
}

// assertDiffField checks that fields holds exactly one change for path, or the expected absent-side value.
func assertDiffField(t *testing.T, fields []FieldChange, path, before, after string) {
	t.Helper()
	for _, field := range fields {
		if field.Path != path {
			continue
		}
		if before == "" {
			if field.Before != nil {
				t.Fatalf("%s before = %q, want absent", path, *field.Before)
			}
		} else if field.Before == nil || *field.Before != before {
			t.Fatalf("%s before = %v, want %q", path, field.Before, before)
		}
		if after == "" {
			t.Fatalf("%s after = %q, want absent", path, *field.After)
		}
		if field.After == nil || *field.After != after {
			t.Fatalf("%s after = %v, want %q", path, field.After, after)
		}
		return
	}
	t.Fatalf("no change for %q in %+v", path, fields)
}

func TestDiffYAMLFieldsKeepsBlockScalarValues(t *testing.T) {
	doc := []byte("label: |\n  one\n  two\n")
	fields, err := DiffYAMLFields(doc, doc)
	if err != nil {
		t.Fatal(err)
	}
	if len(fields) != 0 {
		t.Fatalf("fields = %+v, want none", fields)
	}
}
