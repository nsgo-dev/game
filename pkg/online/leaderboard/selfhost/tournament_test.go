package selfhost

import (
	"testing"
	"time"
)

func TestTournamentJoinAttemptsRoundsAndEnd(t *testing.T) {
	base := time.Unix(100, 0)
	called := 0
	t1 := NewTournament(TournamentConfig{Name: "cup", Start: base, Duration: time.Hour, MaxEntrants: 1, MaxAttempts: 2, JoinRequired: true})
	t1.OnRoundEnd = func(r TournamentRound, e []Entry) {
		called++
		if r.Number != 1 || len(e) != 1 || e[0].Account != "a" {
			t.Fatalf("end=%+v %v", r, e)
		}
	}
	if e := t1.Join("a", base); e != nil {
		t.Fatal(e)
	}
	if e := t1.Join("b", base); e != ErrTournamentFull {
		t.Fatal(e)
	}
	if e := t1.Submit("a", 4, base); e != nil {
		t.Fatal(e)
	}
	if e := t1.Submit("a", 5, base); e != nil {
		t.Fatal(e)
	}
	if e := t1.Submit("a", 6, base); e != ErrAttemptsExceeded {
		t.Fatal(e)
	}
	t1.EndRound(base.Add(time.Hour))
	if called != 1 {
		t.Fatal("callback count")
	}
}

func TestTournamentRoundsKeepTheirOwnScoresAndAttempts(t *testing.T) {
	base := time.Unix(100, 0)
	cup := NewTournament(TournamentConfig{Name: "cup", Start: base, End: base.Add(150 * time.Minute), Duration: time.Hour, MaxAttempts: 1})
	type settled struct {
		round   TournamentRound
		entries []Entry
	}
	var got []settled
	cup.OnRoundEnd = func(r TournamentRound, e []Entry) {
		_ = cup.Entrants() // the callback runs without the lock held
		got = append(got, settled{r, e})
	}
	if err := cup.Submit("a", 9, base); err != nil {
		t.Fatal(err)
	}
	if err := cup.Submit("a", 10, base.Add(time.Minute)); err != ErrAttemptsExceeded {
		t.Fatalf("second attempt in round 1: %v, want ErrAttemptsExceeded", err)
	}
	if err := cup.Submit("a", 3, base.Add(time.Hour)); err != nil {
		t.Fatalf("first attempt in round 2: %v", err)
	}
	if err := cup.Submit("b", 5, base.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	cup.EndRound(base.Add(150 * time.Minute))
	if len(got) != 3 {
		t.Fatalf("settled %d rounds, want 3: %+v", len(got), got)
	}
	want := []struct {
		number  int
		end     time.Time
		account string
		score   int64
	}{{1, base.Add(time.Hour), "a", 9}, {2, base.Add(2 * time.Hour), "a", 3}, {3, base.Add(150 * time.Minute), "b", 5}}
	for i, w := range want {
		g := got[i]
		if g.round.Number != w.number || !g.round.End.Equal(w.end) || len(g.entries) != 1 || g.entries[0].Account != w.account || g.entries[0].Score != w.score {
			t.Fatalf("round %d = %+v, want number %d ending %v with %s at %d", i+1, g, w.number, w.end, w.account, w.score)
		}
	}
	cup.EndRound(base.Add(10 * time.Hour))
	if len(got) != 3 {
		t.Fatalf("a round settled twice: %+v", got)
	}
}

func TestTournamentWithoutEndNeverSettlesItsOnlyRound(t *testing.T) {
	base := time.Unix(100, 0)
	cup := NewTournament(TournamentConfig{Name: "open", Start: base})
	cup.OnRoundEnd = func(TournamentRound, []Entry) { t.Fatal("a round with no end was settled") }
	if err := cup.Submit("a", 1, base); err != nil {
		t.Fatal(err)
	}
	cup.EndRound(base.Add(24 * time.Hour))
}
