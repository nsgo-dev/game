package scenemodel

import (
	"testing"

	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
)

func TestCSGSubtreeHashCache(t *testing.T) {
	ClearCSGCache()
	yamlA := `version: 4
layers:
  - name: world
    objects:
      - id: room
        csg: {op: union}
        children:
          - id: a
            csg: {shape: box, size: [4, 3, 4]}
          - id: b
            csg: {shape: box, size: [3.6, 2.8, 3.6], op: subtract}
`
	docA, err := sceneformat.Parse([]byte(yamlA))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Build(docA, scene3d.NewNode("r1"), nil); err != nil {
		t.Fatal(err)
	}
	h1, m1 := csgCacheStats()
	if h1 != 0 || m1 != 1 {
		t.Fatalf("after first build: hits=%d misses=%d, want 0/1", h1, m1)
	}

	// Second build of identical subtree must hit cache without rebuilding.
	if _, err := Build(docA, scene3d.NewNode("r2"), nil); err != nil {
		t.Fatal(err)
	}
	h2, m2 := csgCacheStats()
	if h2 != 1 || m2 != 1 {
		t.Fatalf("after second identical build: hits=%d misses=%d, want 1/1", h2, m2)
	}

	// Changing a child dimension must miss and rebuild.
	docB := docA.Clone()
	docB.Layers[0].Objects[0].Children[1].CSG.Size = [3]float32{3.4, 2.8, 3.6}
	if _, err := Build(docB, scene3d.NewNode("r3"), nil); err != nil {
		t.Fatal(err)
	}
	h3, m3 := csgCacheStats()
	if h3 != 1 || m3 != 2 {
		t.Fatalf("after modified build: hits=%d misses=%d, want 1/2", h3, m3)
	}
}
