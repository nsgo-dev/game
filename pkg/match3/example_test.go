package match3_test

import (
	"fmt"

	"github.com/nsgo-dev/game/pkg/match3"
)

func ExampleParseLevel() {
	level, err := match3.ParseLevel([]byte(`version: 1
width: 3
height: 3
moves: 10
goal: 3
cells: [1, 1, 2, 3, 4, 1, 5, 6, 7]
`))
	if err != nil {
		fmt.Println(err)
		return
	}
	b := match3.New(level.Width, level.Height, level.Cells)
	fmt.Printf("%dx%d board, %d moves, goal %d\n", b.Width, b.Height, level.Moves, level.Goal)
	fmt.Println("matches at start:", len(b.Matches()))

	// A level with an unknown version is refused.
	_, err = match3.ParseLevel([]byte("version: 2\nwidth: 3\nheight: 3\nmoves: 1\ngoal: 1\ncells: [1, 2, 3, 4, 5, 6, 7, 8, 9]\n"))
	fmt.Println(err)
	// Output:
	// 3x3 board, 10 moves, goal 3
	// matches at start: 0
	// match3: unsupported level version 2
}

func ExampleBoard_Swap() {
	// Row 0 is 1 1 2; the 1 below the 2 completes the row when swapped up.
	b := match3.New(3, 3, []int{
		1, 1, 2,
		3, 4, 1,
		5, 6, 7,
	})

	// Cells that are not neighbors never swap.
	fmt.Println("corners:", b.Swap(match3.Point{X: 0, Y: 0}, match3.Point{X: 2, Y: 0}))
	// A swap that makes no match is undone.
	fmt.Println("no match:", b.Swap(match3.Point{X: 0, Y: 1}, match3.Point{X: 1, Y: 1}), b.At(0, 1))
	// A swap that makes a match is kept.
	fmt.Println("match:", b.Swap(match3.Point{X: 2, Y: 0}, match3.Point{X: 2, Y: 1}))
	fmt.Println(b.Matches())
	// Output:
	// corners: false
	// no match: false 3
	// match: true
	// [{0 0} {1 0} {2 0}]
}
