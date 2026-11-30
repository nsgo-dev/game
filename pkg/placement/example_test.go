package placement_test

import (
	"fmt"

	"github.com/nsgo-dev/game/pkg/placement"
)

func Example() {
	g := placement.New[string](4, 3)
	bed := placement.Footprint{ID: "bed", Cells: []placement.Cell{{X: 0, Y: 0}, {X: 1, Y: 0}}}

	// A quarter turn clockwise turns the horizontal bed into a vertical one.
	upright := placement.Rotate(bed, 1)
	fmt.Println("rotated:", upright.Cells)

	if err := g.Place(bed, placement.Cell{X: 0, Y: 0}, "bed"); err != nil {
		fmt.Println(err)
	}
	if err := g.Place(upright, placement.Cell{X: 3, Y: 1}, "sofa"); err != nil {
		fmt.Println(err)
	}

	// CanPlace lists every cell that blocks a placement; Place reports the first one.
	for _, f := range g.CanPlace(bed, placement.Cell{X: 2, Y: 1}) {
		fmt.Printf("(%d,%d) %s\n", f.Cell.X, f.Cell.Y, f.Reason)
	}
	fmt.Println(g.Place(bed, placement.Cell{X: 3, Y: 0}, "bed"))

	v, ok := g.At(placement.Cell{X: 1, Y: 0})
	fmt.Println(v, ok)
	g.Remove(bed, placement.Cell{X: 0, Y: 0})
	_, ok = g.At(placement.Cell{X: 1, Y: 0})
	fmt.Println(ok)
	// Output:
	// rotated: [{0 0} {0 1}]
	// (3,1) occupied
	// placement: cannot place "bed" at (3,0): outside grid
	// bed true
	// false
}
