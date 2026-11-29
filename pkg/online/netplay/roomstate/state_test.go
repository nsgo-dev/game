package roomstate

import (
	"strings"
	"testing"
)

// delta returns s.Delta's bytes as a string and fails the test on an error.
func delta(t *testing.T, s *State, after uint64, owner, team string) (string, uint64) {
	t.Helper()
	b, v, err := s.Delta(after, owner, team)
	if err != nil {
		t.Fatal(err)
	}
	return string(b), v
}

func TestDeltaDirtyOrderingAndViews(t *testing.T) {
	s := New()
	s.Set("hand", []int{1}, ViewOwner, "alice", "")
	s.Set("score", 3, ViewAll, "", "")
	if got, v := delta(t, s, 0, "bob", ""); v != 2 || got != `{"version":2,"fields":{"score":3}}` {
		t.Fatalf("bob: %d %s", v, got)
	}
	if got, _ := delta(t, s, 0, "alice", ""); got != `{"version":2,"fields":{"hand":[1],"score":3}}` {
		t.Fatalf("alice: %s", got)
	}
}

func TestDeltaCarriesOnlyFieldsChangedAfterVersion(t *testing.T) {
	s := New()
	s.Set("round", 1, ViewAll, "", "")
	s.Set("timer", 30, ViewAll, "", "")
	_, v := delta(t, s, 0, "", "")
	s.Set("timer", 29, ViewAll, "", "")
	if got, nv := delta(t, s, v, "", ""); nv != 3 || got != `{"version":3,"fields":{"timer":29}}` {
		t.Fatalf("%d %s", nv, got)
	}
	if got, _ := delta(t, s, 3, "", ""); got != `{"version":3,"fields":{}}` {
		t.Fatalf("no change: %s", got)
	}
}

func TestDeltaBytesDoNotDependOnInsertionOrder(t *testing.T) {
	a, b := New(), New()
	names := []string{"zeta", "alpha", "mid", "beta"}
	for i, n := range names {
		a.Set(n, i, ViewAll, "", "")
	}
	for i := len(names) - 1; i >= 0; i-- {
		b.Set(names[i], i, ViewAll, "", "")
	}
	ga, _ := delta(t, a, 0, "", "")
	gb, _ := delta(t, b, 0, "", "")
	if ga != gb || ga != `{"version":4,"fields":{"alpha":1,"beta":3,"mid":2,"zeta":0}}` {
		t.Fatalf("a=%s b=%s", ga, gb)
	}
}

func TestHiddenFieldsNeverReachOtherViewers(t *testing.T) {
	s := New()
	s.Set("alice.hand", "SECRET-HAND", ViewOwner, "alice", "")
	s.Set("red.plan", "SECRET-PLAN", ViewTeam, "", "red")
	s.Set("deck", "SECRET-DECK", ViewServer, "", "")
	s.Set("ownerless", "SECRET-OWNERLESS", ViewOwner, "", "")
	s.Set("teamless", "SECRET-TEAMLESS", ViewTeam, "", "")
	for _, viewer := range []struct{ owner, team string }{{"bob", "blue"}, {"", ""}} {
		got, _ := delta(t, s, 0, viewer.owner, viewer.team)
		if strings.Contains(got, "SECRET") || strings.Contains(got, "hand") || strings.Contains(got, "plan") || strings.Contains(got, "deck") || strings.Contains(got, "less") {
			t.Fatalf("viewer %+v sees hidden state: %s", viewer, got)
		}
	}
	if got, _ := delta(t, s, 0, "carol", "red"); got != `{"version":5,"fields":{"red.plan":"SECRET-PLAN"}}` {
		t.Fatalf("red team: %s", got)
	}
}

func TestDeleteSendsNullOnlyToViewersThatSawTheField(t *testing.T) {
	s := New()
	s.Set("alice.hand", []string{"A"}, ViewOwner, "alice", "")
	s.Set("score", 1, ViewAll, "", "")
	_, v := delta(t, s, 0, "alice", "")
	s.Delete("alice.hand")
	s.Delete("score")
	if got, _ := delta(t, s, v, "alice", ""); got != `{"version":4,"fields":{"alice.hand":null,"score":null}}` {
		t.Fatalf("alice: %s", got)
	}
	if got, _ := delta(t, s, v, "bob", ""); got != `{"version":4,"fields":{"score":null}}` {
		t.Fatalf("bob: %s", got)
	}
	s.Delete("missing")
	if s.Version() != 4 {
		t.Fatalf("deleting a missing field changed the version to %d", s.Version())
	}
}

func TestFieldMovingOutOfViewSendsRemoval(t *testing.T) {
	s := New()
	s.Set("card", "ace", ViewOwner, "alice", "")
	_, v := delta(t, s, 0, "alice", "")
	s.Set("card", "ace", ViewOwner, "bob", "")
	if got, _ := delta(t, s, v, "alice", ""); got != `{"version":2,"fields":{"card":null}}` {
		t.Fatalf("alice after handing the card over: %s", got)
	}
	if got, _ := delta(t, s, v, "bob", ""); got != `{"version":2,"fields":{"card":"ace"}}` {
		t.Fatalf("bob: %s", got)
	}
	if got, _ := delta(t, s, v, "carol", ""); got != `{"version":2,"fields":{}}` {
		t.Fatalf("carol never saw the card: %s", got)
	}
	// A removal already delivered is not repeated in later deltas.
	s.Set("card", "king", ViewOwner, "bob", "")
	if got, _ := delta(t, s, 2, "alice", ""); got != `{"version":3,"fields":{}}` {
		t.Fatalf("alice after a later change: %s", got)
	}
}

func TestZeroAndNilState(t *testing.T) {
	var zero State
	zero.Delete("x")
	zero.Set("x", true, ViewAll, "", "")
	if got, _ := delta(t, &zero, 0, "", ""); got != `{"version":1,"fields":{"x":true}}` {
		t.Fatalf("zero: %s", got)
	}
	var nilState *State
	nilState.Set("x", 1, ViewAll, "", "")
	nilState.Delete("x")
	if got, v := delta(t, nilState, 0, "", ""); v != 0 || got != `{"version":0,"fields":{}}` {
		t.Fatalf("nil: %d %s", v, got)
	}
}

func TestDeltaReportsUnmarshalableValue(t *testing.T) {
	s := New()
	s.Set("bad", func() {}, ViewAll, "", "")
	if _, _, err := s.Delta(0, "", ""); err == nil {
		t.Fatal("Delta encoded a func value")
	}
}
