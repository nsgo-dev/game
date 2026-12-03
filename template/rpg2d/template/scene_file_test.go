package main

import (
	"bytes"
	"context"
	_ "embed"
	"io/fs"
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/ai"
	"github.com/nsgo-dev/game/pkg/assets"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// townSceneYAML is the town's entry scene, the file the editor opens as the project's main scene.
//
//go:embed scenes/town.scene.yaml
var townSceneYAML []byte

// TestTownSceneIsCanonical checks that game.yaml autoloads scenes/town.scene.yaml as the main scene and that the file is in the form sceneformat.Encode writes, so the editor's load and save changes nothing.
func TestTownSceneIsCanonical(t *testing.T) {
	if a := Project.Autoload; a == nil || a.MainScene != "town" || len(a.Scenes) != 1 || a.Scenes[0].Name != "town" || a.Scenes[0].Path != "scenes/town.scene.yaml" {
		t.Fatalf("game.yaml autoload = %+v, want main scene town at scenes/town.scene.yaml", a)
	}
	doc, err := sceneformat.ParseWith(townSceneYAML, sceneformat.ParseOptions{File: "scenes/town.scene.yaml"})
	if err != nil {
		t.Fatal(err)
	}
	out, err := sceneformat.Encode(doc)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out, townSceneYAML) {
		t.Fatalf("scenes/town.scene.yaml is not canonical; sceneformat.Encode writes:\n%s", out)
	}
}

// TestTownSceneMatchesTheWorld checks that the scene has one object for each person, item and exit of the town in data/world.yaml, on the same tile, so the scene the editor shows does not drift from the map the game runs.
func TestTownSceneMatchesTheWorld(t *testing.T) {
	c, err := loadContent()
	if err != nil {
		t.Fatal(err)
	}
	town := c.world.Maps[0]
	doc, err := sceneformat.Parse(townSceneYAML)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Name != town.Name {
		t.Errorf("scene name = %q, want the town's name %q", doc.Name, town.Name)
	}
	ts := float32(c.world.TileSize)
	want := map[string][2]float32{}
	at := func(cell Cell) [2]float32 { return [2]float32{float32(cell.X()) * ts, float32(cell.Y()) * ts} }
	for _, p := range town.People {
		want[p.ID] = at(p.At)
	}
	for _, it := range town.Items {
		want[it.ID] = at(it.At)
	}
	for _, e := range town.Exits {
		want["exit-"+e.To.Map] = at(e.At)
	}
	seen := map[string]bool{}
	smartBenchCount := 0
	for _, l := range doc.Layers {
		for _, o := range l.Objects {
			if kind, _ := o.Properties["kind"].(string); kind == "bench" {
				smartBenchCount++
				cell := Cell{int(o.X / ts), int(o.Y / ts)}
				if !c.world.inside(&town, cell) || c.world.solidAt(&town, cell) {
					t.Errorf("smart object %q at tile %v is not on a walkable town tile", o.ID, cell)
				}
				continue
			}
			pos, ok := want[o.ID]
			if !ok {
				t.Errorf("scene object %q has no counterpart in the town of data/world.yaml", o.ID)
				continue
			}
			seen[o.ID] = true
			if o.X != pos[0] || o.Y != pos[1] {
				t.Errorf("scene object %q is at (%g, %g), but data/world.yaml puts it at (%g, %g)", o.ID, o.X, o.Y, pos[0], pos[1])
			}
		}
	}
	if smartBenchCount < 2 {
		t.Errorf("town scene has %d smart_object benches, want at least 2", smartBenchCount)
	}
	for id := range want {
		if !seen[id] {
			t.Errorf("scene has no object %q for the town in data/world.yaml", id)
		}
	}
}

func TestTownBenchesSmartObjects(t *testing.T) {
	g := newTestGame(t)
	if g.smartObjects == nil {
		t.Fatal("town smartObjects registry was not initialized")
	}
	// Step one tick: both town bench agents find and claim distinct seats.
	g.update(16*time.Millisecond, intent{})
	claimsOf := func(agent string) []ai.SmartClaim {
		var out []ai.SmartClaim
		for _, o := range g.smartObjects.Snapshot().Objects {
			if !o.Enabled {
				continue
			}
			for _, sl := range o.Slots {
				if sl.Agent == agent {
					out = append(out, ai.SmartClaim{ObjectID: o.ID, SlotID: sl.ID, Agent: agent})
				}
			}
		}
		return out
	}
	c1 := claimsOf("townfolk-1")
	c2 := claimsOf("townfolk-2")
	if len(c1) != 1 || len(c2) != 1 {
		t.Fatalf("claims after tick: townfolk-1=%v townfolk-2=%v", c1, c2)
	}
	if c1[0].ObjectID == c2[0].ObjectID && c1[0].SlotID == c2[0].SlotID {
		t.Fatalf("two agents claimed the same seat: %v", c1[0])
	}

	// Disabling the claimed bench releases held claims via the callback.
	var released []ai.SmartClaim
	g.smartObjects.SetOnReleased(func(c ai.SmartClaim) { released = append(released, c) })
	claimedBench := c1[0].ObjectID
	g.smartObjects.Disable(claimedBench)
	if len(released) != 2 {
		t.Fatalf("Disable(%s) released %d claims, want 2", claimedBench, len(released))
	}
	g.smartObjects.Enable(claimedBench)

	// Injured hero facing the pond bench rests and recovers HP.
	g.hp = 10
	g.pos = Cell{15, 8}
	g.from = g.pos
	g.facing = dirUp
	g.interact()
	if g.hp != maxHP(&g.progress) {
		t.Fatalf("HP after resting on bench = %d, want %d", g.hp, maxHP(&g.progress))
	}
}

// TestFieldSwitchLoadsSceneWithLoadingScreen checks that starting a new game switches to the field via Manager.SwitchWhenLoaded, displays assets.LoadingScreen while the town scene loads, and finishes with the built scene cached in the field group.
func TestFieldSwitchLoadsSceneWithLoadingScreen(t *testing.T) {
	gate := make(chan struct{})
	var a *app
	testApp := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		var err error
		if a, err = start(cx); err != nil {
			t.Fatal(err)
		}
		a.assets.ReadAsset = func(ctx context.Context, uri string) ([]byte, error) {
			select {
			case <-gate:
			case <-ctx.Done():
				return nil, ctx.Err()
			}
			return fs.ReadFile(sceneFS, uri)
		}
		return a.node()
	})

	// Pick "New game" on the title menu to move into modeField.
	testApp.Press("id:menu-new")
	testApp.Advance(assets.DefaultLoadingShowDelay + 50*time.Millisecond)
	testApp.Settle()

	if !a.scenes.Loading() || a.scenes.LoadingGroup() != a.fieldGroup {
		t.Fatalf("expected SwitchWhenLoaded to be waiting on fieldGroup (Loading=%v)", a.scenes.Loading())
	}
	if !testApp.Exists("id:loading-screen") {
		t.Fatal("expected assets.LoadingScreen to appear while town scene is loading")
	}

	// Unblock scene read; SwitchWhenLoaded finishes and builds scenes/town.scene.yaml.
	close(gate)
	testApp.WaitUntil(2*time.Second, func() bool {
		return !a.scenes.Loading() && a.fieldGroup.Done()
	})
	testApp.Settle()

	if testApp.Exists("id:loading-screen") {
		t.Fatal("loading screen stayed visible after field scene loaded")
	}
	built, ok := a.fieldGroup.Scene("town")
	if !ok || built == nil {
		t.Fatal("fieldGroup.Scene(town) missing after SwitchWhenLoaded")
	}
	if built.Object("mira") == nil {
		t.Fatal("built town scene missing object mira")
	}
}
