package yamlmerge_test

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/game/internal/yamlmerge"
	_ "github.com/nsgo-dev/game/internal/yamlmerge/formats"
	"github.com/nsgo-dev/game/pkg/animclip"
	"github.com/nsgo-dev/game/pkg/cutscene"
	"github.com/nsgo-dev/game/pkg/datatable"
	"github.com/nsgo-dev/game/pkg/gameui"
	"github.com/nsgo-dev/game/pkg/l10n"
	"github.com/nsgo-dev/game/pkg/project"
	"github.com/nsgo-dev/game/pkg/resource"
	_ "github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/tilemap"
	_ "github.com/nsgo-dev/game/pkg/tooling/hotreload"
)

func TestMergeDataTableIndependentRowsAndSameFieldConflict(t *testing.T) {
	base := []byte(`version: 1
rows:
  - id: sword
    damage: 12
    cooldown: 400ms
    tags: [melee]
  - id: bow
    damage: 8
    cooldown: 1s
    tags: [ranged]
`)
	ours := []byte(`version: 1
rows:
  - id: sword
    damage: 15
    cooldown: 400ms
    tags: [melee]
  - id: bow
    damage: 8
    cooldown: 1s
    tags: [ranged]
  - id: axe
    damage: 18
    cooldown: 700ms
    tags: [melee]
`)
	theirs := []byte(`version: 1
rows:
  - id: sword
    damage: 12
    cooldown: 350ms
    tags: [melee]
  - id: bow
    damage: 8
    cooldown: 1s
    tags: [ranged]
  - id: staff
    damage: 10
    cooldown: 500ms
    tags: [magic]
`)

	res, err := yamlmerge.Merge(base, ours, theirs, "data/weapons.yaml")
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}
	if res.HasConflicts() {
		t.Fatalf("unexpected conflicts: %+v", res.Conflicts)
	}
	if res.FormatName != "datatable" {
		t.Errorf("FormatName = %q, want datatable", res.FormatName)
	}
	doc, err := datatable.ParseDocument("data/weapons.yaml", res.Encoded)
	if err != nil {
		t.Fatalf("ParseDocument: %v\n%s", err, res.Encoded)
	}
	if doc.RowCount() != 4 {
		t.Fatalf("RowCount = %d, want 4\n%s", doc.RowCount(), res.Encoded)
	}
	// Sword kept ours's damage (15) AND theirs's cooldown (350ms).
	if v, ok := doc.Cell(0, "damage"); !ok || v.Text != "15" {
		t.Errorf("sword.damage = %+v, want 15", v)
	}
	if v, ok := doc.Cell(0, "cooldown"); !ok || v.Text != "350ms" {
		t.Errorf("sword.cooldown = %+v, want 350ms", v)
	}

	// Same-field edit on sword.damage produces a conflict report.
	theirsConflict := []byte(`version: 1
rows:
  - id: sword
    damage: 20
    cooldown: 400ms
    tags: [melee]
  - id: bow
    damage: 8
    cooldown: 1s
    tags: [ranged]
`)
	cres, err := yamlmerge.Merge(base, ours, theirsConflict, "data/weapons.yaml")
	if err != nil {
		t.Fatalf("Merge conflict: %v", err)
	}
	if !cres.HasConflicts() || len(cres.Conflicts) != 1 {
		t.Fatalf("conflicts = %+v, want 1", cres.Conflicts)
	}
	c := cres.Conflicts[0]
	if c.Kind != yamlmerge.ConflictField || c.Scope != "item" || c.Target != "rows[sword]" || c.Field != "damage" || c.Base != 12 || c.Ours != 15 || c.Theirs != 20 {
		t.Errorf("conflict = %+v", c)
	}

	// Resolving interactively with theirs keeps axe (auto-merged from ours) and sword.damage=20.
	resolved, err := yamlmerge.Resolve(cres, map[string]yamlmerge.Resolution{
		c.GroupKey(): {Kind: yamlmerge.ResolveTheirs},
	}, true)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	rdoc, err := datatable.ParseDocument("data/weapons.yaml", resolved)
	if err != nil {
		t.Fatalf("ParseDocument resolved: %v\n%s", err, resolved)
	}
	if rdoc.RowCount() != 3 {
		t.Fatalf("resolved RowCount = %d, want 3 (sword, bow, axe)", rdoc.RowCount())
	}
	if v, ok := rdoc.Cell(0, "damage"); !ok || v.Text != "20" {
		t.Errorf("resolved sword.damage = %+v, want 20", v)
	}
}

func TestMergeStringTableIndependentKeysAndConflict(t *testing.T) {
	base := []byte(`version: 1
locale: en
strings:
  hud.score: 'Score: {score}'
  menu.play: Play
plurals:
  coins:
    one: '{count} coin'
    other: '{count} coins'
`)
	ours := []byte(`version: 1
locale: en
strings:
  hud.score: 'Score: {score}'
  menu.options: Options
  menu.play: Play
plurals:
  coins:
    zero: No coins
    one: '{count} coin'
    other: '{count} coins'
`)
	theirs := []byte(`version: 1
locale: en
strings:
  hud.score: 'Score: {score}'
  menu.play: Play
  menu.quit: Quit
plurals:
  coins:
    one: '{count} coin'
    other: '{count} coins'
  hearts:
    one: '{count} heart'
    other: '{count} hearts'
`)

	res, err := yamlmerge.Merge(base, ours, theirs, "locales/en.yaml")
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}
	if res.HasConflicts() {
		t.Fatalf("unexpected conflicts: %+v", res.Conflicts)
	}
	if res.FormatName != "stringtable" {
		t.Errorf("FormatName = %q, want stringtable", res.FormatName)
	}
	st, err := l10n.ParseYAML(res.Encoded)
	if err != nil {
		t.Fatalf("l10n.ParseYAML: %v\n%s", err, res.Encoded)
	}
	if st.Strings["menu.options"] != "Options" || st.Strings["menu.quit"] != "Quit" {
		t.Errorf("strings = %#v", st.Strings)
	}
	if st.Plurals["coins"].Zero != "No coins" || st.Plurals["hearts"].One != "{count} heart" {
		t.Errorf("plurals = %#v", st.Plurals)
	}

	// Conflicting edit on the same string key.
	oursC := []byte("version: 1\nlocale: en\nstrings:\n  menu.play: Start\n")
	theirsC := []byte("version: 1\nlocale: en\nstrings:\n  menu.play: Begin\n")
	cres, err := yamlmerge.Merge(base, oursC, theirsC, "locales/en.yaml")
	if err != nil {
		t.Fatalf("Merge conflict: %v", err)
	}
	if !cres.HasConflicts() {
		t.Fatal("expected conflict on strings.menu.play")
	}
	found := false
	for _, c := range cres.Conflicts {
		if c.Scope == "entry" && c.Target == "strings.menu.play" && c.Ours == "Start" && c.Theirs == "Begin" {
			found = true
		}
	}
	if !found {
		t.Errorf("conflicts = %+v, want strings.menu.play Start vs Begin", cres.Conflicts)
	}
}

func TestMergePrefabComponentsAndResolveFields(t *testing.T) {
	base := []byte(`version: 1
name: slime
components:
  patrol:
    speed: 32
    turn_pause: 0.4
  hurtbox:
    w: 26
    h: 16
`)
	ours := []byte(`version: 1
name: slime
components:
  patrol:
    speed: 40
    turn_pause: 0.4
    turn_at_ledges: true
  hurtbox:
    w: 26
    h: 16
  jump:
    height: 48
`)
	theirs := []byte(`version: 1
name: slime
components:
  patrol:
    speed: 28
    turn_pause: 0.6
  hurtbox:
    w: 26
    h: 16
  sound:
    hop: audio/slime_hop.ogg
`)

	res, err := yamlmerge.Merge(base, ours, theirs, "prefabs/slime.prefab.yaml")
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}
	if res.FormatName != "prefab" {
		t.Errorf("FormatName = %q, want prefab", res.FormatName)
	}
	if len(res.Conflicts) != 1 {
		t.Fatalf("conflicts = %+v, want 1 (components.patrol.speed)", res.Conflicts)
	}
	c := res.Conflicts[0]
	if c.Scope != "entry" || c.Target != "components.patrol" || c.Field != "speed" || c.Ours != 40 || c.Theirs != 28 {
		t.Errorf("conflict = %+v", c)
	}

	// ResolveFields keeps turn_at_ledges (ours), turn_pause: 0.6 (theirs), jump (ours), sound (theirs), and picks theirs's speed (28).
	resolved, err := yamlmerge.Resolve(res, map[string]yamlmerge.Resolution{
		c.GroupKey(): {
			Kind:       yamlmerge.ResolveFields,
			FieldSides: map[string]yamlmerge.ResolutionKind{"speed": yamlmerge.ResolveTheirs},
		},
	}, true)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	s := string(resolved)
	for _, want := range []string{"speed: 28", "turn_pause: 0.6", "turn_at_ledges: true", "height: 48", "hop: audio/slime_hop.ogg"} {
		if !strings.Contains(s, want) {
			t.Errorf("resolved prefab missing %q:\n%s", want, s)
		}
	}
}

func TestMergeScreenStatesCutsceneTilesetResourceAndProject(t *testing.T) {
	t.Run("screen_nested_children", func(t *testing.T) {
		base := []byte(`version: 1
name: hud
designWidth: 640
designHeight: 360
nodes:
  - id: status
    type: vbox
    children:
      - id: hearts
        type: sprite_row
        sprite: art/heart.png
        spriteCount: 3
`)
		ours := []byte(`version: 1
name: hud
designWidth: 640
designHeight: 360
nodes:
  - id: status
    type: vbox
    children:
      - id: hearts
        type: sprite_row
        sprite: art/heart.png
        spriteCount: 5
      - id: coins
        type: label
        textKey: hud.coins
`)
		theirs := []byte(`version: 1
name: hud
designWidth: 640
designHeight: 360
nodes:
  - id: status
    type: vbox
    children:
      - id: hearts
        type: sprite_row
        sprite: art/heart.png
        spriteCount: 3
      - id: keys
        type: label
        textKey: hud.keys
`)
		res, err := yamlmerge.Merge(base, ours, theirs, "screens/hud.screen.yaml")
		if err != nil || res.HasConflicts() {
			t.Fatalf("Merge screen = conflicts=%+v err=%v", res.Conflicts, err)
		}
		doc, err := gameui.ParseScreen(res.Encoded)
		if err != nil {
			t.Fatalf("ParseScreen: %v\n%s", err, res.Encoded)
		}
		if len(doc.Nodes) != 1 || len(doc.Nodes[0].Children) != 3 {
			t.Fatalf("merged children = %+v, want 3 (hearts, coins, keys)", doc.Nodes)
		}
	})

	t.Run("states", func(t *testing.T) {
		base := []byte(`version: 1
name: Knight
entry: idle
states:
  - name: idle
    clip: anim/idle.animation.yaml
`)
		ours := []byte(`version: 1
name: Knight
entry: idle
states:
  - name: idle
    clip: anim/idle.animation.yaml
  - name: run
    clip: anim/run.animation.yaml
`)
		theirs := []byte(`version: 1
name: Knight
entry: idle
states:
  - name: idle
    clip: anim/idle.animation.yaml
  - name: jump
    clip: anim/jump.animation.yaml
`)
		res, err := yamlmerge.Merge(base, ours, theirs, "anim/knight.states.yaml")
		if err != nil || res.HasConflicts() {
			t.Fatalf("Merge states = conflicts=%+v err=%v", res.Conflicts, err)
		}
		doc, err := animclip.ParseStateMachine(res.Encoded)
		if err != nil {
			t.Fatalf("ParseStateMachine: %v\n%s", err, res.Encoded)
		}
		if len(doc.States) != 3 {
			t.Fatalf("states = %+v, want 3", doc.States)
		}
	})

	t.Run("cutscene", func(t *testing.T) {
		base := []byte(`version: 2
kind: timeline
scene: scenes/level_01.scene.yaml
length: 10s
tracks:
  - id: camera
    name: Camera
    kind: camera
    clips:
      - id: cam1
        start: 0s
        duration: 2s
        action: hold
        target: door
`)
		ours := []byte(`version: 2
kind: timeline
scene: scenes/level_01.scene.yaml
length: 10s
tracks:
  - id: camera
    name: Camera
    kind: camera
    clips:
      - id: cam1
        start: 0s
        duration: 2s
        action: hold
        target: door
      - id: cam2
        start: 2s
        duration: 3s
        action: pan
        target: knight
`)
		theirs := []byte(`version: 2
kind: timeline
scene: scenes/level_01.scene.yaml
length: 10s
tracks:
  - id: camera
    name: Camera
    kind: camera
    clips:
      - id: cam1
        start: 0s
        duration: 2s
        action: hold
        target: door
  - id: dialogue
    name: Dialogue
    kind: dialogue
    clips:
      - id: dl1
        start: 1s
        duration: 2s
        line: intro.01
`)
		res, err := yamlmerge.Merge(base, ours, theirs, "cutscenes/intro.cutscene.yaml")
		if err != nil || res.HasConflicts() {
			t.Fatalf("Merge cutscene = conflicts=%+v err=%v", res.Conflicts, err)
		}
		if _, err := cutscene.Parse(res.Encoded); err != nil {
			t.Fatalf("cutscene.Parse: %v\n%s", err, res.Encoded)
		}
	})

	t.Run("tileset", func(t *testing.T) {
		base := []byte(`version: 1
name: cave
tileWidth: 16
tileHeight: 16
image: tiles/cave.png
columns: 4
tileCount: 8
tiles:
  - id: 0
    solid: true
`)
		ours := []byte(`version: 1
name: cave
tileWidth: 16
tileHeight: 16
image: tiles/cave.png
columns: 4
tileCount: 8
tiles:
  - id: 0
    solid: true
  - id: 2
    solid: true
`)
		theirs := []byte(`version: 1
name: cave
tileWidth: 16
tileHeight: 16
image: tiles/cave.png
columns: 4
tileCount: 8
tiles:
  - id: 0
    solid: true
  - id: 1
    solid: true
`)
		res, err := yamlmerge.Merge(base, ours, theirs, "tilesets/cave.tileset.yaml")
		if err != nil || res.HasConflicts() {
			t.Fatalf("Merge tileset = conflicts=%+v err=%v", res.Conflicts, err)
		}
		doc, err := tilemap.ParseTileset(res.Encoded)
		if err != nil {
			t.Fatalf("ParseTileset: %v\n%s", err, res.Encoded)
		}
		if len(doc.Tiles) != 3 || doc.Tiles[0].ID != 0 || doc.Tiles[1].ID != 1 || doc.Tiles[2].ID != 2 {
			t.Fatalf("tiles = %+v, want [0, 1, 2]", doc.Tiles)
		}
	})

	t.Run("resource_material", func(t *testing.T) {
		base := []byte("type: material\nversion: 1\nname: Stone\nbaseColor: '#8a8f99'\nroughness: 0.9\n")
		ours := []byte("type: material\nversion: 1\nname: Stone\nbaseColor: '#707580'\nroughness: 0.9\n")
		theirs := []byte("type: material\nversion: 1\nname: Stone\nbaseColor: '#8a8f99'\nroughness: 0.7\n")
		res, err := yamlmerge.Merge(base, ours, theirs, "materials/stone.material.yaml")
		if err != nil || res.HasConflicts() {
			t.Fatalf("Merge material = conflicts=%+v err=%v", res.Conflicts, err)
		}
		if _, err := resource.Parse(res.Encoded); err != nil {
			t.Fatalf("resource.Parse: %v\n%s", err, res.Encoded)
		}
	})

	t.Run("project_game_yaml", func(t *testing.T) {
		base := []byte(`version: 1
name: Cave
id: dev.nsgo.cave
appVersion: 0.1.0
window:
  width: 640
  height: 360
autoload:
  mainScene: title
  scenes:
    - name: title
      path: scenes/title.scene.yaml
`)
		ours := []byte(`version: 1
name: Cave
id: dev.nsgo.cave
appVersion: 0.1.0
window:
  width: 640
  height: 360
autoload:
  mainScene: title
  scenes:
    - name: title
      path: scenes/title.scene.yaml
    - name: level1
      path: scenes/level1.scene.yaml
`)
		theirs := []byte(`version: 1
name: Cave
id: dev.nsgo.cave
appVersion: 0.1.0
window:
  width: 640
  height: 360
autoload:
  mainScene: title
  scenes:
    - name: title
      path: scenes/title.scene.yaml
    - name: level2
      path: scenes/level2.scene.yaml
`)
		res, err := yamlmerge.Merge(base, ours, theirs, "game.yaml")
		if err != nil || res.HasConflicts() {
			t.Fatalf("Merge game.yaml = conflicts=%+v err=%v", res.Conflicts, err)
		}
		pf, err := project.Parse(res.Encoded)
		if err != nil {
			t.Fatalf("project.Parse: %v\n%s", err, res.Encoded)
		}
		if len(pf.Autoload.Scenes) != 3 {
			t.Fatalf("autoload scenes = %+v, want 3", pf.Autoload.Scenes)
		}
	})
}
