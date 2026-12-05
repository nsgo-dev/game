package sceneformat_test

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/physics3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
)

func TestCloth3DComponentDefaults(t *testing.T) {
	reg := sceneformat.PhysicsComponentRegistry()
	got, err := reg.Resolve(sceneformat.Cloth3DComponentName, map[string]any{"cols": 24, "rows": 12, "pins": []any{"top", "bottomRight"}})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]any{
		"version":           sceneformat.PhysicsComponentVersion,
		"width":             1.0,
		"height":            1.0,
		"cols":              24,
		"rows":              12,
		"mass":              1.0,
		"particleRadius":    0.04,
		"stretchCompliance": 0.0,
		"bendCompliance":    0.01,
		"disableBending":    false,
		"friction":          0.4,
		"layer":             "",
		"substeps":          physics3d.DefaultSoftSubsteps,
		"iterations":        physics3d.DefaultSoftIterations,
		"windX":             0.0,
		"windY":             0.0,
		"windZ":             0.0,
		"rate":              60,
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s = %#v, want %#v", k, got[k], v)
		}
	}
	if pins, _ := got["pins"].([]string); !slices.Equal(pins, []string{"top", "bottomRight"}) {
		t.Errorf("pins = %#v, want [top bottomRight]", got["pins"])
	}
	if _, err := reg.Resolve(sceneformat.Cloth3DComponentName, map[string]any{"bogus": true}); err == nil {
		t.Error("unknown field accepted")
	}
}

func TestCloth3DJSONSchemaListsPinNames(t *testing.T) {
	schema, err := sceneformat.PhysicsComponentRegistry().JSONSchema().MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"cloth3d"`, `"topLeft"`, `"right"`} {
		if !bytes.Contains(schema, []byte(want)) {
			t.Errorf("JSON schema lacks %s", want)
		}
	}
}

const cloth3DSceneYAML = `# yaml-language-server: $schema=https://nsgo.games/schemas/scene.v4.json
version: 4
name: ClothDrape
layers:
  - name: main
    objects:
      - id: sheet
        "y": 1.3
        material: materials/cloth.material.yaml
        components:
          cloth3d:
            bendCompliance: 0.02
            cols: 24
            friction: 0.4
            height: 1.6
            layer: walls
            mask:
              - player
              - coins
            mass: 0.6
            pins:
              - top
              - bottomLeft
            rows: 24
            version: 1
            width: 1.6
            windX: 0.5
`

func TestCloth3DParseRoundTrip(t *testing.T) {
	doc, err := sceneformat.ParseWith([]byte(cloth3DSceneYAML), sceneformat.ParseOptions{
		File:          "scenes/cloth.scene.yaml",
		Components:    sceneformat.PhysicsComponentRegistry(),
		PhysicsLayers: testPhysicsLayers(t),
	})
	if err != nil {
		t.Fatalf("ParseWith: %v", err)
	}
	out, err := sceneformat.Encode(doc)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if !bytes.Equal(out, []byte(cloth3DSceneYAML)) {
		t.Fatalf("round-trip mismatch:\ngot:\n%s\nwant:\n%s", out, cloth3DSceneYAML)
	}
}

func TestCloth3DParseWithRefusesBadFieldsWithFileAndLine(t *testing.T) {
	const head = "version: 4\nlayers:\n  - name: main\n    objects:\n      - id: sheet\n"
	cases := []struct {
		name     string
		yaml     string
		wantLine int
		wantSub  string
		loadErr  bool
	}{
		{"cols above 128", head + "        components:\n          cloth3d:\n            cols: 129\n", 8, "above the maximum 128", false},
		{"rows zero", head + "        components:\n          cloth3d:\n            rows: 0\n", 8, "below the minimum 1", false},
		{"zero width", head + "        components:\n          cloth3d:\n            width: 0\n", 8, "below the minimum 0.01", false},
		{"negative height", head + "        components:\n          cloth3d:\n            height: -1\n", 8, "below the minimum 0.01", false},
		{"version 2", head + "        components:\n          cloth3d:\n            version: 2\n", 8, "above the maximum 1", false},
		{"unknown pin", head + "        components:\n          cloth3d:\n            pins: [top, middle]\n", 8, `element 1: must be one of topLeft, topRight, bottomLeft, bottomRight, top, bottom, left, right, got "middle"`, false},
		{"unknown field", head + "        components:\n          cloth3d:\n            totalMass: 1\n", 8, `field "totalMass": unknown field`, false},
		{"unknown layer", head + "        components:\n          cloth3d:\n            layer: ghost\n", 8, `unknown physics layer "ghost"`, true},
		{"unknown mask", head + "        components:\n          cloth3d:\n            mask:\n              - player\n              - ghost\n", 10, `unknown physics layer "ghost"`, true},
		{"with mesh", head + "        mesh: plane\n        components:\n          cloth3d:\n            cols: 4\n", 8, "names cloth3d with mesh, model, gridMap or terrain", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := sceneformat.ParseWith([]byte(tc.yaml), sceneformat.ParseOptions{
				File:          "scenes/cloth.scene.yaml",
				Components:    sceneformat.PhysicsComponentRegistry(),
				PhysicsLayers: testPhysicsLayers(t),
			})
			if err == nil {
				t.Fatal("expected error, got nil")
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("err = %q, want substring %q", err.Error(), tc.wantSub)
			}
			if tc.loadErr {
				var le *loaderr.Error
				if !errors.As(err, &le) || le.File != "scenes/cloth.scene.yaml" || le.Line != tc.wantLine || le.Column == 0 {
					t.Fatalf("got %v, want a loaderr at scenes/cloth.scene.yaml:%d with a column", err, tc.wantLine)
				}
				return
			}
			var ce *sceneformat.ComponentError
			if !errors.As(err, &ce) || ce.File != "scenes/cloth.scene.yaml" || ce.Line != tc.wantLine || ce.Column == 0 {
				t.Fatalf("got %v, want a ComponentError at scenes/cloth.scene.yaml:%d with a column", err, tc.wantLine)
			}
		})
	}
}
