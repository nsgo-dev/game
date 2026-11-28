package game

import "testing"

func TestHandleLeave(t *testing.T) {
	l := &Loop{PauseOnLeave: LeaveBackground}
	called := false
	l.OnLeave = func(bool) { called = true }
	l.HandleLeave(true)
	if !called || !l.Paused {
		t.Fatal(called, l.Paused)
	}
}
