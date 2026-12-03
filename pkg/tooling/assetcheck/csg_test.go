package assetcheck_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

func TestCSGChecks(t *testing.T) {
	t.Run("valid combiner and nested shapes", func(t *testing.T) {
		fsys := project(t)
		fsys["models/arch.gltf"] = &fstest.MapFile{Data: []byte(triangleGLTF())}
		fsys["scenes/room.scene.yaml"] = &fstest.MapFile{Data: []byte(`version: 4
layers:
  - name: world
    objects:
      - id: pipe_path
        path3d:
          points:
            - p: [0, 0, 0]
            - p: [0, 0, -5]
      - id: room
        csg: {op: union, collision: true}
        children:
          - id: shell
            csg: {shape: box, size: [10, 4, 8]}
            material: materials/stone.material.yaml
          - id: hollow
            csg: {shape: box, size: [9.6, 3.8, 7.6], op: subtract}
          - id: pipe
            csg:
              shape: polygon
              points: [[-0.2, -0.2], [0.2, -0.2], [0.2, 0.2], [-0.2, 0.2]]
              mode: path
              path: pipe_path
              interval: 0.5
          - id: arch
            csg: {shape: mesh, mesh: models/arch.gltf}
`)}
		r := mustCheck(t, fsys)
		if !r.OK() {
			t.Fatalf("valid CSG scene reported problems:\n%s", problems(r))
		}
	})

	// A primitive outside a combiner is evaluated on its own by scenemodel.Build (with op ignored), so game check, sceneformat.Validate and Build must all accept it.
	for _, tc := range []struct {
		name, scene, id string
	}{
		{
			name: "CSG primitive at layer root",
			id:   "stray",
			scene: `version: 4
layers:
  - name: world
    objects:
      - id: stray
        csg: {shape: box, size: [1, 1, 1], op: subtract}
`,
		},
		{
			name: "CSG primitive under non-CSG parent",
			id:   "orphan",
			scene: `version: 4
layers:
  - name: world
    objects:
      - id: group
        children:
          - id: orphan
            csg: {shape: sphere, radius: 1}
`,
		},
	} {
		t.Run(tc.name+" is valid in check, Validate and Build", func(t *testing.T) {
			fsys := project(t)
			fsys["scenes/standalone.scene.yaml"] = &fstest.MapFile{Data: []byte(tc.scene)}
			if r := mustCheck(t, fsys); !r.OK() {
				t.Fatalf("game check rejected a standalone CSG primitive:\n%s", problems(r))
			}
			doc, err := sceneformat.Parse([]byte(tc.scene))
			if err != nil {
				t.Fatalf("sceneformat.Parse: %v", err)
			}
			built, err := scenemodel.Build(doc, scene3d.NewNode("root"), scenemodel.NewAssets(fsys))
			if err != nil {
				t.Fatalf("scenemodel.Build: %v", err)
			}
			var drawn bool
			for _, d := range built.Drawables {
				if d.Object == tc.id && len(d.Parts) > 0 {
					drawn = true
				}
			}
			if !drawn {
				t.Fatalf("scenemodel.Build drew no mesh for standalone CSG primitive %q", tc.id)
			}
		})
	}

	t.Run("CSG polygon missing path3d target", func(t *testing.T) {
		fsys := project(t)
		scene := `version: 4
layers:
  - name: world
    objects:
      - id: road
        csg: {op: union}
        children:
          - id: strip
            csg:
              shape: polygon
              points: [[-1, 0], [1, 0], [0, 1]]
              mode: path
              path: nonexistent_curve
`
		fsys["scenes/road.scene.yaml"] = &fstest.MapFile{Data: []byte(scene)}
		r := mustCheck(t, fsys)
		if r.OK() {
			t.Fatal("expected problem for missing Path3D object")
		}
		var found bool
		for _, p := range r.Problems {
			if p.File == "scenes/road.scene.yaml" && p.Line == 13 && strings.Contains(p.Message, "does not name a Path3D object") {
				found = true
			}
		}
		if !found {
			t.Fatalf("want missing path problem at scenes/road.scene.yaml:13, got:\n%s", problems(r))
		}
	})
}
