package social

import "testing"

func TestFriendInviteAcceptBlock(t *testing.T) {
	g := NewGraph()
	if err := g.AddFriend("a", "b"); err != nil {
		t.Fatal(err)
	}
	if len(g.Friends("b", StateInviteReceived)) != 1 {
		t.Fatal()
	}
	if err := g.AddFriend("b", "a"); err != nil {
		t.Fatal(err)
	}
	if len(g.Friends("a", StateFriend)) != 1 {
		t.Fatal()
	}
	g.Block("a", "b")
	if !g.Blocked("b", "a") {
		t.Fatal()
	}
	if err := g.AddFriend("a", "b"); err != ErrBlocked {
		t.Fatal(err)
	}
}

func TestFriendLimitsAndRemoval(t *testing.T) {
	g := NewGraph()
	g.MaxPendingInvites = 1
	if err := g.AddFriend("a", "b"); err != nil {
		t.Fatal(err)
	}
	if err := g.AddFriend("a", "c"); err != ErrLimit {
		t.Fatalf("second invite=%v", err)
	}
	if !g.RemoveFriend("a", "b") || len(g.Friends("a", "")) != 0 || len(g.Friends("b", "")) != 0 {
		t.Fatal("remove did not clear both edges")
	}
	if err := g.AddFriend("a", "c"); err != nil {
		t.Fatal(err)
	}
	g.Block("", "a")
	if g.Blocked("", "a") {
		t.Fatal("invalid block mutated graph")
	}
}

func TestFriendAddAgainKeepsFriendshipAndAcceptHonorsLimits(t *testing.T) {
	g := NewGraph()
	_ = g.AddFriend("a", "b")
	_ = g.AddFriend("b", "a")
	if err := g.AddFriend("a", "b"); err != nil {
		t.Fatal(err)
	}
	if len(g.Friends("a", StateFriend)) != 1 || len(g.Friends("b", StateFriend)) != 1 {
		t.Fatal("adding a friend again downgraded the friendship")
	}
	if err := g.AddFriend("c", "a"); err != nil {
		t.Fatal(err)
	}
	g.MaxFriends = 1
	if err := g.AddFriend("a", "c"); err != ErrLimit {
		t.Fatalf("accept past MaxFriends = %v", err)
	}
}

func TestBlockIsLiftedOnlyByTheBlocker(t *testing.T) {
	g := NewGraph()
	_ = g.AddFriend("a", "b")
	_ = g.AddFriend("b", "a")
	g.Block("a", "b")
	if len(g.Friends("b", StateFriend)) != 0 {
		t.Fatal("block left the friendship on the blocked side")
	}
	if g.RemoveFriend("b", "a") {
		t.Fatal("RemoveFriend lifted a block")
	}
	g.Unblock("b", "a")
	if !g.Blocked("a", "b") || !g.Blocked("b", "a") {
		t.Fatal("blocked account lifted the block")
	}
	g.Unblock("a", "b")
	if g.Blocked("a", "b") {
		t.Fatal("blocker could not lift the block")
	}
}
