package editormcp_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/game/pkg/editor/editormcp"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/skeletal"
	"github.com/nsgo-dev/game/pkg/tilemap"
	"github.com/nsgo-dev/game/pkg/world3d"
)

func TestNewAssetsCreateToolsViaMCP(t *testing.T) {
	f := openFixture(t)
	reg := components()
	if err := sceneformat.RegisterSkeletalComponent(reg); err != nil {
		t.Fatal(err)
	}
	if err := f.ed.SetComponentRegistry(reg); err != nil {
		t.Fatal(err)
	}
	s := editormcp.New(f.ed, editormcp.Options{OnPermissionAsk: allowAsk})
	t.Cleanup(func() { _ = s.Close() })
	cs := connect(t, s, nil)

	// 1. rig_create writes canonical .skel.yaml, opens it, and optionally places it in the open scene.
	rigRes := call(t, cs, editormcp.ToolRigCreate, map[string]any{
		"file":  "rigs/hero.skel.yaml",
		"name":  "hero",
		"place": true,
		"x":     64,
		"y":     96,
	})
	mustOK(t, rigRes)
	var rr editormcp.RigCreateResult
	structured(t, rigRes, &rr)
	if rr.File != "rigs/hero.skel.yaml" || rr.Name != "hero" || rr.PlacedObjectID == "" {
		t.Fatalf("rig_create = %+v", rr)
	}
	rigDisk, err := os.ReadFile(filepath.Join(f.dir, "rigs", "hero.skel.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := skeletal.Load(rigDisk); err != nil {
		t.Fatalf("skeletal.Load: %v", err)
	}

	// Refuses overwriting existing rig.
	if dup := call(t, cs, editormcp.ToolRigCreate, map[string]any{"file": "rigs/hero.skel.yaml"}); !dup.IsError {
		t.Fatal("rig_create overwrote an existing rig")
	}

	// 2. gridmap_create writes canonical .gridmap.yaml, opens it, and optionally places it in the open scene.
	gmRes := call(t, cs, editormcp.ToolGridMapCreate, map[string]any{
		"file":     "levels/arena.gridmap.yaml",
		"cellSize": []float64{2, 2, 2},
		"place":    true,
		"x":        0,
		"y":        0,
		"z":        0,
	})
	mustOK(t, gmRes)
	var gr editormcp.GridMapCreateResult
	structured(t, gmRes, &gr)
	if gr.File != "levels/arena.gridmap.yaml" || gr.CellSize != [3]float32{2, 2, 2} || gr.PlacedObjectID == "" {
		t.Fatalf("gridmap_create = %+v", gr)
	}
	gmDisk, err := os.ReadFile(filepath.Join(f.dir, "levels", "arena.gridmap.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := world3d.ParseGridMap(gmDisk); err != nil {
		t.Fatalf("world3d.ParseGridMap: %v", err)
	}

	// 3. tileset_create writes canonical .tileset.yaml and opens it in the Tileset Editor.
	tsRes := call(t, cs, editormcp.ToolTilesetCreate, map[string]any{
		"file":       "tilesets/cave.tileset.yaml",
		"name":       "cave",
		"tileWidth":  16,
		"tileHeight": 16,
		"image":      "art/cave.png",
		"columns":    4,
		"tileCount":  8,
	})
	mustOK(t, tsRes)
	var tr editormcp.TilesetCreateResult
	structured(t, tsRes, &tr)
	if tr.File != "tilesets/cave.tileset.yaml" || tr.Name != "cave" || tr.TileCount != 8 || tr.Image != "art/cave.png" {
		t.Fatalf("tileset_create = %+v", tr)
	}
	tsDisk, err := os.ReadFile(filepath.Join(f.dir, "tilesets", "cave.tileset.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tilemap.ParseTileset(tsDisk); err != nil {
		t.Fatalf("tilemap.ParseTileset: %v", err)
	}

	// 4. tileset_create also supports creating an atlas-backed tileset.
	tsAtlasRes := call(t, cs, editormcp.ToolTilesetCreate, map[string]any{
		"file":  "tilesets/actors.tileset.yaml",
		"atlas": "actors",
	})
	mustOK(t, tsAtlasRes)
	var tar editormcp.TilesetCreateResult
	structured(t, tsAtlasRes, &tar)
	if tar.File != "tilesets/actors.tileset.yaml" || tar.Atlas != "actors" || tar.TileCount != 2 {
		t.Fatalf("tileset_create atlas = %+v", tar)
	}

	// Traversal is refused on all three tools.
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{editormcp.ToolRigCreate, map[string]any{"file": "../escape.skel.yaml"}},
		{editormcp.ToolGridMapCreate, map[string]any{"file": "../escape.gridmap.yaml"}},
		{editormcp.ToolTilesetCreate, map[string]any{"file": "../escape.tileset.yaml", "image": "art/cave.png"}},
	} {
		if res := call(t, cs, tc.tool, tc.args); !res.IsError {
			t.Fatalf("%s accepted path traversal", tc.tool)
		}
	}
}
