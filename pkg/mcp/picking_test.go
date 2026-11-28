package mcp

import "testing"

func TestSortPickHits(t *testing.T) {
	h := []PickHit{{Ref: "far", Distance: 2}, {Ref: "near", Distance: 1}}
	SortPickHits(h)
	if h[0].Ref != "near" {
		t.Fatal(h)
	}
}
