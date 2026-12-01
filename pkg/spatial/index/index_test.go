package index

import "testing"

func TestHashAndQuadtreeQueries(t *testing.T) {
	bounds := []Bounds{
		{Origin: Point{X: 1, Y: 1}, Size: Size{Width: 4, Height: 4}},
		{Origin: Point{X: 20, Y: 20}, Size: Size{Width: 3, Height: 3}},
	}
	for name, query := range map[string]func(Bounds, []int) []int{
		"hash": func(area Bounds, out []int) []int {
			idx := NewHash[int](8)
			for i, b := range bounds {
				idx.Insert(i, b)
			}
			return idx.Query(area, out)
		},
		"quadtree": func(area Bounds, out []int) []int {
			idx := NewQuadtree[int](Bounds{Origin: Point{}, Size: Size{Width: 64, Height: 64}}, 1, 4)
			for i, b := range bounds {
				idx.Insert(i, b)
			}
			return idx.Query(area, out)
		},
	} {
		t.Run(name, func(t *testing.T) {
			got := query(Bounds{Origin: Point{}, Size: Size{Width: 10, Height: 10}}, nil)
			if len(got) != 1 || got[0] != 0 {
				t.Fatalf("query = %v, want [0]", got)
			}
		})
	}
}

func TestFloat64Coordinates(t *testing.T) {
	idx := NewHash[string](1)
	idx.Insert("large", Bounds{Origin: Point{X: 1e12, Y: -1e12}, Size: Size{Width: 2, Height: 2}})
	got := idx.QueryPoint(Point{X: 1e12 + 1, Y: -1e12 + 1}, nil)
	if len(got) != 1 || got[0] != "large" {
		t.Fatalf("query = %v", got)
	}
}
