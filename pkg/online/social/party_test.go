package social

import "testing"

func TestPartyLifecycle(t *testing.T) {
	p := NewParties()
	x := p.Create("a", 2, true)
	if _, e := p.Join(x.ID, "b"); e != nil {
		t.Fatal(e)
	}
	if _, e := p.Join(x.ID, "c"); e != ErrPartyFull {
		t.Fatal(e)
	}
	y := p.Leave(x.ID, "a")
	if y.Leader != "b" {
		t.Fatalf("leader=%s", y.Leader)
	}
}

func TestPartyMembershipChangeCancelsPending(t *testing.T) {
	p := NewParties()
	x := p.Create("a", 2, true)
	p.SetPending(x.ID, true)
	y, err := p.Join(x.ID, "b")
	if err != nil || y.Pending {
		t.Fatalf("join kept the party pending: %+v %v", y, err)
	}
	if again, err := p.Join(x.ID, "b"); err != nil || len(again.Members) != 2 {
		t.Fatalf("rejoining a full party = %+v %v", again, err)
	}
	p.SetPending(x.ID, true)
	if z := p.Leave(x.ID, "b"); z.Pending {
		t.Fatal("leave kept the party pending")
	}
}
