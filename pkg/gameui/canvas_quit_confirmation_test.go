package gameui

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
)

func TestCanvasQuitConfirmationUsesCanvasInputAndCancelBack(t *testing.T) {
	open := true
	var answer []bool
	q := NewCanvasQuitConfirmation(CanvasQuitConfirmationOptions{Open: func() bool { return open }, OnAnswer: func(proceed bool) { answer = append(answer, proceed); open = false }})
	q.Root.Layout(core.Bounds{Size: core.Size{Width: 640, Height: 360}})
	if q.Root.Focused() != q.cancel {
		t.Fatal("cancel was not initially focused")
	}
	if !q.OnKeyDown(core.KeyEvent{Key: "Tab"}) || q.Root.Focused() != q.quit {
		t.Fatal("tab did not focus quit")
	}
	if !q.OnKeyDown(core.KeyEvent{Key: "Escape"}) || len(answer) != 1 || answer[0] {
		t.Fatalf("escape answer=%v", answer)
	}
	open = true
	q.Root.SetFocus(q.cancel)
	if !q.OnKeyDown(core.KeyEvent{Key: "Return"}) || len(answer) != 2 || answer[1] {
		t.Fatalf("return cancel answer=%v", answer)
	}
	open = true
	q.Root.SetFocus(q.quit)
	if !q.OnPress(core.PressEvent{Keyboard: true}) || len(answer) != 3 || !answer[2] {
		t.Fatalf("keyboard quit answer=%v", answer)
	}
}
