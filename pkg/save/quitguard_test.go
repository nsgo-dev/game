package save

import (
	"errors"
	"testing"
)

func TestQuitGuardDecisions(t *testing.T) {
	yes := func() bool { return true }
	no := func() bool { return false }
	save := func() error { return nil }
	tests := []struct {
		name   string
		guard  QuitGuard
		forced bool
		want   QuitDecision
	}{
		{"zero guard", QuitGuard{}, false, QuitAllow},
		{"zero guard forced", QuitGuard{}, true, QuitAllow},
		{"clean", QuitGuard{Unsaved: no, CanSave: yes, Save: save}, false, QuitAllow},
		{"clean forced", QuitGuard{Unsaved: no, Save: save}, true, QuitAllow},
		{"unsaved without save", QuitGuard{Unsaved: yes}, false, QuitAsk},
		{"unsaved without save even when it could", QuitGuard{Unsaved: yes, CanSave: yes}, false, QuitAsk},
		{"unsaved forced without save", QuitGuard{Unsaved: yes}, true, QuitAllow},
		{"unsaved cannot save now", QuitGuard{Unsaved: yes, CanSave: no, Save: save}, false, QuitAsk},
		{"unsaved nil CanSave asks", QuitGuard{Unsaved: yes, Save: save}, false, QuitAsk},
		{"unsaved can save now", QuitGuard{Unsaved: yes, CanSave: yes, Save: save}, false, QuitSave},
		{"unsaved forced cannot save now", QuitGuard{Unsaved: yes, CanSave: no, Save: save}, true, QuitSaveAndAllow},
		{"unsaved forced can save now", QuitGuard{Unsaved: yes, CanSave: yes, Save: save}, true, QuitSaveAndAllow},
	}
	for _, tt := range tests {
		if got := tt.guard.Decide(tt.forced); got != tt.want {
			t.Errorf("%s: Decide(%v) = %d, want %d", tt.name, tt.forced, got, tt.want)
		}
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

// TestQuitGuardCoversDirtyState checks the replacement the DirtyState deprecation names: QuitGuard with CanSave decides an ordinary request as DirtyState.Decide does.
func TestQuitGuardCoversDirtyState(t *testing.T) {
	want := map[CloseDecision]QuitDecision{CloseAllow: QuitAllow, ClosePrompt: QuitAsk, CloseSave: QuitSave}
	for _, dirty := range []bool{false, true} {
		for _, saveAvailable := range []bool{false, true} {
			g := QuitGuard{Unsaved: func() bool { return dirty }, CanSave: func() bool { return saveAvailable }, Save: func() error { return nil }}
			if got, old := g.Decide(false), (DirtyState{Dirty: dirty}).Decide(saveAvailable); got != want[old] {
				t.Errorf("dirty=%v saveAvailable=%v: QuitGuard = %d, DirtyState = %d", dirty, saveAvailable, got, old)
			}
		}
	}
}
