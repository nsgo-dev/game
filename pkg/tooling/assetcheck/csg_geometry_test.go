package assetcheck_test

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestCSGWithOtherGeometryReportsFileAndLine(t *testing.T) {
	fsys := project(t)
	fsys["scenes/both.scene.yaml"] = &fstest.MapFile{Data: []byte(`version: 4
layers:
  - name: world
    objects:
      - id: both
        mesh: box
        csg: {op: union}
        children:
          - {id: a, csg: {shape: box, size: [1, 1, 1]}}
`)}
	r := mustCheck(t, fsys)
	for _, p := range r.Problems {
		if p.File == "scenes/both.scene.yaml" && p.Line == 7 && strings.Contains(p.Message, `names both csg and mesh "box"`) {
			return
		}
	}
	t.Fatalf("want a problem at scenes/both.scene.yaml:7 for csg with mesh, got:\n%s", problems(r))
}
