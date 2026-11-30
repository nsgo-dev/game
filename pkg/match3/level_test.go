package match3_test

import (
	"github.com/nsgo-dev/game/pkg/match3"
	"testing"
)

func TestParseLevelRejectsBadCellCount(t *testing.T) {
	_, err := match3.ParseLevel([]byte("version: 1\nwidth: 3\nheight: 3\nmoves: 10\ngoal: 3\ncells: [1, 2]"))
	if err == nil {
		t.Fatal("bad level accepted")
	}
}

func TestParseLevelRejectsOverflowingDimensions(t *testing.T) {
	_, err := match3.ParseLevel([]byte("version: 1\nwidth: 9223372036854775807\nheight: 3\nmoves: 10\ngoal: 3\ncells: []"))
	if err == nil {
		t.Fatal("overflowing dimensions accepted")
	}
}

func TestParseLevelReadsAValidLevel(t *testing.T) {
	l, err := match3.ParseLevel([]byte("version: 1\nwidth: 3\nheight: 3\nmoves: 10\ngoal: 3\ncells: [1, 2, 3, 2, 3, 1, 3, 1, 2]\n"))
	if err != nil {
		t.Fatal(err)
	}
	if l.Width != 3 || l.Height != 3 || l.Moves != 10 || l.Goal != 3 || len(l.Cells) != 9 || l.Cells[4] != 3 {
		t.Fatalf("level = %+v", l)
	}
	if _, err := match3.ParseLevel([]byte("version: 1\nwidth: 3\nheight: 3\nmoves: 10\ngoal: 3\ncells: [1, 2, 3, 2, 3, 1, 3, 1, 2]\nseed: 4\n")); err == nil {
		t.Fatal("unknown field accepted")
	}
	if _, err := match3.ParseLevel([]byte("version: 2\nwidth: 3\nheight: 3\nmoves: 10\ngoal: 3\ncells: [1, 2, 3, 2, 3, 1, 3, 1, 2]\n")); err == nil {
		t.Fatal("version 2 accepted")
	}
}
