package tagmatch

import (
	"strings"
	"testing"
)

func TestValidName(t *testing.T) {
	valid := []string{
		"status",
		"status.debuff",
		"status.debuff.stun",
		"Ability_1.Fire-Bolt",
		"a.b.c.d",
	}
	for _, s := range valid {
		if !ValidName(s) {
			t.Errorf("ValidName(%q) = false, want true", s)
		}
	}
	invalid := []string{
		"",
		".status",
		"status.",
		"status..stun",
		"1status",
		"status.1debuff",
		"status debuff",
		"status/debuff",
		"状态",
		strings.Repeat("a", MaxNameLength+1),
		strings.Repeat("a.", MaxDepth) + "a",
	}
	for _, s := range invalid {
		if ValidName(s) {
			t.Errorf("ValidName(%q) = true, want false", s)
		}
	}
}

func TestMatches(t *testing.T) {
	if !Matches("status.debuff.stun", "status.debuff.stun") {
		t.Fatal("exact match failed")
	}
	if !Matches("status.debuff.stun", "status.debuff") {
		t.Fatal("parent match failed")
	}
	if !Matches("status.debuff.stun", "status") {
		t.Fatal("root ancestor match failed")
	}
	if Matches("status.debuff", "status.debuff.stun") {
		t.Fatal("parent must not match child")
	}
	if Matches("status.debuff", "status.deb") {
		t.Fatal("segment prefix must not match")
	}
	if Matches("status-debuff", "status") {
		t.Fatal("hyphen suffix must not match")
	}
	if Matches("", "status") || Matches("status", "") || Matches("", "") {
		t.Fatal("empty tag must not match")
	}
}

func TestHasTagZeroAllocs(t *testing.T) {
	held := []string{"status.debuff.stun", "ability.fire.bolt"}
	allocs := testing.AllocsPerRun(100, func() {
		if !HasTag(held, "status.debuff") {
			t.Fatal("expected match")
		}
		if HasTag(held, "status.debuff.poison") {
			t.Fatal("unexpected match")
		}
	})
	if allocs != 0 {
		t.Fatalf("HasTag allocated %v times, want 0", allocs)
	}
}
