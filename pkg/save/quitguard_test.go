package save

import (
	"errors"
	"testing"
)

func TestQuitGuardDecisions(t *testing.T) {
	unsaved := false
	g := QuitGuard{Unsaved: func() bool { return unsaved }}
	if g.Decide(false) != QuitAllow {
		t.Fatal("clean request should allow")
	}
	unsaved = true
	if g.Decide(false) != QuitAsk {
		t.Fatal("unsaved request should ask")
	}
	if g.Decide(true) != QuitSaveAndAllow {
		t.Fatal("forced request should save and allow")
	}
}

func TestQuitGuardForcedSaveBestEffort(t *testing.T) {
	want := errors.New("disk full")
	if err := (QuitGuard{Save: func() error { return want }}).SaveForced(); !errors.Is(err, want) {
		t.Fatalf("SaveForced error = %v, want %v", err, want)
	}
	if err := (QuitGuard{}).SaveForced(); err != nil {
		t.Fatalf("nil save error = %v", err)
	}
}
