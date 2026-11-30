package entities

import (
	"fmt"
	"testing"
	"time"
)

func TestSchedulerRunIfSkipsWithoutChangingOrder(t *testing.T) {
	s := NewScheduler()
	n := 0
	_ = s.AddSystem("a", func(*World, time.Duration) { n++ }, RunIf(func(*World) bool { return false }))
	_ = s.AddSystem("b", func(*World, time.Duration) { n++ })
	if err := s.Step(NewWorld(), 0); err != nil {
		t.Fatal(err)
	}
	if n != 1 || s.String() != "a -> b" {
		t.Fatalf("n=%d order=%s", n, s)
	}
}

func TestSchedulerConditionCombinators(t *testing.T) {
	w := NewWorld()
	yes := func(*World) bool { return true }
	no := func(*World) bool { return false }
	cases := []struct {
		name string
		cond WorldCondition
		want bool
	}{
		{"Not(false)", Not(no), true},
		{"Not(true)", Not(yes), false},
		{"Not(nil)", Not(nil), false},
		{"And(true, true)", And(yes, yes), true},
		{"And(true, false)", And(yes, no), false},
		{"And(nil, true)", And(nil, yes), true},
		{"And()", And(), true},
		{"Or(false, true)", Or(no, yes), true},
		{"Or(false, false)", Or(no, no), false},
		{"Or(nil)", Or(nil), false},
		{"Or()", Or(), false},
	}
	for _, c := range cases {
		if got := c.cond(w); got != c.want {
			t.Errorf("%s = %v, want %v", c.name, got, c.want)
		}
	}
}

func TestSchedulerCombinedConditionsKeepOrderWithoutAllocating(t *testing.T) {
	s := NewScheduler()
	var ran []string
	on := true
	enabled := func(*World) bool { return on }
	_ = s.AddSystem("a", func(*World, time.Duration) { ran = append(ran, "a") }, RunIf(Not(enabled)))
	_ = s.AddSystem("b", func(*World, time.Duration) { ran = append(ran, "b") }, RunIf(And(enabled, Or(nil, enabled))))
	_ = s.AddSystem("c", func(*World, time.Duration) { ran = append(ran, "c") })
	w := NewWorld()
	if err := s.Step(w, 0); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(ran); got != "[b c]" {
		t.Fatalf("ran %s, want [b c]", got)
	}
	on = false
	ran = ran[:0]
	if err := s.Step(w, 0); err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprint(ran); got != "[a c]" {
		t.Fatalf("ran %s, want [a c]", got)
	}
	ran = make([]string, 0, 8)
	if allocs := testing.AllocsPerRun(100, func() {
		ran = ran[:0]
		_ = s.Step(w, 0)
	}); allocs != 0 {
		t.Fatalf("Step with conditions allocated %v times, want 0", allocs)
	}
}
