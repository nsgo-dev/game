package scenemodel_test

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/resource"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

func TestMaterialFromFileShading(t *testing.T) {
	cases := []struct {
		name    string
		rm      resource.Material
		shading scenemodel.MaterialShading
		toon    scenemodel.ToonShading
	}{
		{"unset", resource.Material{}, scenemodel.MaterialPBR, scenemodel.ToonShading{}},
		{"pbr", resource.Material{Shading: "pbr", Toon: resource.ToonSettings{Bands: 4}}, scenemodel.MaterialPBR, scenemodel.ToonShading{}},
		{"unlit", resource.Material{Shading: "unlit"}, scenemodel.MaterialUnlit, scenemodel.ToonShading{}},
		{"toon default bands", resource.Material{Shading: "toon", Toon: resource.ToonSettings{Rim: 0.5}}, scenemodel.MaterialToon, scenemodel.ToonShading{Bands: render3d.DefaultToonBands, Rim: 0.5}},
		{"toon bands 2", resource.Material{Shading: "toon", Toon: resource.ToonSettings{Bands: 2}}, scenemodel.MaterialToon, scenemodel.ToonShading{Bands: 2}},
		{"toon bands 8", resource.Material{Shading: "toon", Toon: resource.ToonSettings{Bands: 8, Rim: 1}}, scenemodel.MaterialToon, scenemodel.ToonShading{Bands: 8, Rim: 1}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			m := scenemodel.MaterialFromFile(&tc.rm)
			if m.Shading != tc.shading || m.Toon != tc.toon {
				t.Fatalf("Shading, Toon = %v, %+v, want %v, %+v", m.Shading, m.Toon, tc.shading, tc.toon)
			}
		})
	}
}

// TestBuildToonMaterial pins that Build carries a material file's toon settings onto its parts, and that two files differing only in shading are two materials.
func TestBuildToonMaterial(t *testing.T) {
	assets := scenemodel.NewAssets(fstest.MapFS{
		"materials/cel.material.yaml":    {Data: []byte("type: material\nversion: 1\nbaseColor: '#3c8ce6'\nshading: toon\ntoon:\n  bands: 2\n  rim: 0.5\n")},
		"materials/smooth.material.yaml": {Data: []byte("type: material\nversion: 1\nbaseColor: '#3c8ce6'\ntoon:\n  bands: 2\n  rim: 0.5\n")},
	})
	doc, err := sceneformat.Parse([]byte(`version: 4
layers:
  - name: main
    objects:
      - id: cel
        mesh: sphere
        material: materials/cel.material.yaml
      - id: smooth
        mesh: sphere
        material: materials/smooth.material.yaml
`))
	if err != nil {
		t.Fatal(err)
	}
	built, err := scenemodel.Build(doc, scene3d.NewNode("root"), assets)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if len(built.Drawables) != 2 {
		t.Fatalf("%d drawables, want 2", len(built.Drawables))
	}
	cel, smooth := built.Drawables[0].Parts[0], built.Drawables[1].Parts[0]
	if want := (scenemodel.ToonShading{Bands: 2, Rim: 0.5}); cel.Material.Shading != scenemodel.MaterialToon || cel.Material.Toon != want {
		t.Errorf("cel Shading, Toon = %v, %+v, want MaterialToon, %+v", cel.Material.Shading, cel.Material.Toon, want)
	}
	if smooth.Material.Shading != scenemodel.MaterialPBR || smooth.Material.Toon != (scenemodel.ToonShading{}) {
		t.Errorf("smooth Shading, Toon = %v, %+v, want MaterialPBR and no toon settings", smooth.Material.Shading, smooth.Material.Toon)
	}
	if cel.MaterialID == smooth.MaterialID {
		t.Errorf("both materials have MaterialID %d", cel.MaterialID)
	}
}

// TestBuildRejectsToonBands pins that a toon material's bands outside render3d's range, or not a whole number, fail Build with a *sceneformat.FieldError at the object's material field followed by toon.bands, for a primitive and for a CSG shape.
func TestBuildRejectsToonBands(t *testing.T) {
	for _, bands := range []string{"1", "9", "2.5"} {
		assets := scenemodel.NewAssets(fstest.MapFS{
			"materials/cel.material.yaml": {Data: []byte("type: material\nversion: 1\nshading: toon\ntoon:\n  bands: " + bands + "\n")},
		})
		for _, tc := range []struct {
			name   string
			object string
		}{
			{"mesh", "mesh: sphere"},
			{"csg", "csg: {shape: box, size: [1, 1, 1]}"},
		} {
			t.Run(fmt.Sprintf("%s bands %s", tc.name, bands), func(t *testing.T) {
				scenemodel.ClearCSGCache()
				doc, err := sceneformat.Parse([]byte("version: 4\nlayers:\n  - name: main\n    objects:\n      - id: ok\n        mesh: box\n      - id: ball\n        " + tc.object + "\n        material: materials/cel.material.yaml\n"))
				if err != nil {
					t.Fatal(err)
				}
				_, err = scenemodel.Build(doc, scene3d.NewNode("root"), assets)
				var fe *sceneformat.FieldError
				if !errors.As(err, &fe) {
					t.Fatalf("Build error = %v, want a *sceneformat.FieldError", err)
				}
				want := []string{"layers", "0", "objects", "1", "material", "toon", "bands"}
				if !slices.Equal(fe.Path, want) {
					t.Fatalf("FieldError.Path = %q, want %q", fe.Path, want)
				}
			})
		}
	}
}
