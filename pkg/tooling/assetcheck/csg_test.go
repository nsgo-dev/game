package assetcheck_test

import (
	"strings"
	"testing"
	"testing/fstest"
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

	t.Run("CSG child outside combiner reports file and line", func(t *testing.T) {
		fsys := project(t)
		scene := `version: 4
layers:
  - name: world
    objects:
      - id: stray
        csg: {shape: box, size: [1, 1, 1], op: subtract}
`
		fsys["scenes/stray.scene.yaml"] = &fstest.MapFile{Data: []byte(scene)}
		r := mustCheck(t, fsys)
		if r.OK() {
			t.Fatal("expected problem for CSG child outside a combiner")
		}
		var found bool
		for _, p := range r.Problems {
			if p.File == "scenes/stray.scene.yaml" && p.Line == 6 && strings.Contains(p.Message, "must be a child of a CSG combiner") {
				found = true
			}
		}
		if !found {
			t.Fatalf("want problem at scenes/stray.scene.yaml:6 for CSG child outside combiner, got:\n%s", problems(r))
		}
	})

	t.Run("CSG child under non-CSG parent reports file and line", func(t *testing.T) {
		fsys := project(t)
		scene := `version: 4
layers:
  - name: world
    objects:
      - id: group
        children:
          - id: orphan
            csg: {shape: sphere, radius: 1}
`
		fsys["scenes/orphan.scene.yaml"] = &fstest.MapFile{Data: []byte(scene)}
		r := mustCheck(t, fsys)
		if r.OK() {
			t.Fatal("expected problem for CSG child under non-CSG parent")
		}
		var found bool
		for _, p := range r.Problems {
			if p.File == "scenes/orphan.scene.yaml" && p.Line == 8 && strings.Contains(p.Message, "must be a child of a CSG combiner") {
				found = true
			}
		}
		if !found {
			t.Fatalf("want problem at scenes/orphan.scene.yaml:8, got:\n%s", problems(r))
		}
	})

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
