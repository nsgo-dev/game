package tags

import "testing"

func TestContainerHierarchyAndReferences(t *testing.T) {
	c := Container{}
	c.Add("status.debuff")
	c.Add("status.debuff")
	if !c.Has("status.debuff") || !c.Has("status") || !c.HasExact("status.debuff") {
		t.Fatal("parent match failed")
	}
	if c.Has("status.debuff.stun") || c.Has("status.deb") {
		t.Fatal("holding status.debuff matched a child tag or a name prefix")
	}
	c.Remove("status.debuff")
	if !c.HasExact("status.debuff") {
		t.Fatal("reference removed too early")
	}
	if !(Query{All: []string{"status"}}).Match(c) {
		t.Fatal("query failed")
	}
}

func TestQueryMatchesChildTagsAgainstParents(t *testing.T) {
	c := Container{}
	c.Add("status.debuff.stun")
	if !(Query{All: []string{"status.debuff"}}).Match(c) {
		t.Fatal("a stunned container did not match all: [status.debuff]")
	}
	if (Query{None: []string{"status.debuff"}}).Match(c) {
		t.Fatal("a stunned container matched none: [status.debuff]")
	}
	poisoned := Container{}
	poisoned.Add("status.debuff")
	if (Query{Any: []string{"status.debuff.stun"}}).Match(poisoned) {
		t.Fatal("holding only status.debuff matched any: [status.debuff.stun]")
	}
}
