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
	circle := idx.QueryCircle(Point{X: 1e12 + 1, Y: -1e12 + 1}, 2, nil)
	if len(circle) != 1 || circle[0] != "large" {
		t.Fatalf("circle = %v", circle)
	}
	nearestID, _, ok := idx.Nearest(Point{X: 1e12 + 3, Y: -1e12 + 1}, 10, nil)
	if !ok || nearestID != "large" {
		t.Fatalf("nearest = (%q, %v)", nearestID, ok)
	}
	qt := NewQuadtree[string](Bounds{Origin: Point{X: -64, Y: -64}, Size: Size{Width: 128, Height: 128}}, 1, 4)
	qt.Insert("a", Bounds{Origin: Point{X: 1, Y: 1}, Size: Size{Width: 2, Height: 2}})
	qt.Insert("b", Bounds{Origin: Point{X: 20, Y: 20}, Size: Size{Width: 2, Height: 2}})
	qcircle := qt.QueryCircle(Point{X: 2, Y: 2}, 4, nil)
	if len(qcircle) != 1 || qcircle[0] != "a" {
		t.Fatalf("quadtree circle = %v", qcircle)
	}
	qnearest, _, ok := qt.Nearest(Point{X: 19, Y: 19}, 10, nil)
	if !ok || qnearest != "b" {
		t.Fatalf("quadtree nearest = (%q, %v)", qnearest, ok)
	}
}
