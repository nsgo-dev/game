package assetcheck_test

import (
	"strings"
	"testing"
	"testing/fstest"
)

// TestCSGPolygonOutlineReportsLine pins that game check reports a polygon outline pkg/world3d/csg cannot build at the line of the point or the points field at fault.
func TestCSGPolygonOutlineReportsLine(t *testing.T) {
	for _, tc := range []struct {
		name    string
		points  string
		mode    string
		line    int
		message string
	}{
		{"spin point left of the axis", "\n                - [1, 0]\n                - [-1, 0]\n                - [1, 1]", "spin", 13, "spin requires all points to have X >= 0"},
		{"self-intersecting outline", " [[0, 0], [3, 2], [3, 0], [0, 1]]", "depth", 11, "self-intersecting"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fsys := project(t)
			scene := `version: 4
layers:
  - name: world
    objects:
      - id: lathe
        csg: {op: union}
        children:
          - id: profile
            csg:
              shape: polygon
              points:` + tc.points + `
              mode: ` + tc.mode + `
              depth: 1
`
			fsys["scenes/lathe.scene.yaml"] = &fstest.MapFile{Data: []byte(scene)}
			r := mustCheck(t, fsys)
			for _, p := range r.Problems {
				if p.File == "scenes/lathe.scene.yaml" && p.Line == tc.line && strings.Contains(p.Message, tc.message) {
					return
				}
			}
			t.Fatalf("want a problem at scenes/lathe.scene.yaml:%d mentioning %q, got:\n%s", tc.line, tc.message, problems(r))
		})
	}
}
