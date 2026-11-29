package selfhost

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"
)

func TestBoardOperatorsAndMonthlyConfig(t *testing.T) {
	c := Config{Version: ConfigVersion, Boards: []Board{{Name: "season", Order: Descending, Reset: Monthly, Operator: OperatorBest, MetadataMaxBytes: 512}}}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	b, ok := c.Board("season")
	if !ok || b.Operator != OperatorBest || b.MetadataMaxBytes != 512 {
		t.Fatalf("board = %+v, found=%v", b, ok)
	}
}

func TestOperatorValidationRequiresSignedProofs(t *testing.T) {
	for _, op := range []Operator{OperatorSet, OperatorIncrement, OperatorDecrement} {
		cfg := Config{Version: ConfigVersion, Boards: []Board{{Name: "season", Order: Descending, Reset: AllTime, Operator: op}}}
		if err := cfg.Validate(); err == nil {
			t.Fatalf("operator %q accepted without signed validation", op)
		}
	}
	if err := (Config{Version: ConfigVersion, Boards: []Board{{Name: "season", Order: Descending, Reset: AllTime, Operator: OperatorBest}}}).Validate(); err != nil {
		t.Fatalf("best operator: %v", err)
	}
	if err := (Config{Version: ConfigVersion, Boards: []Board{{Name: "season", Order: Descending, Reset: AllTime, MetadataMaxBytes: MaxMetadataBytes + 1}}}).Validate(); err == nil {
		t.Fatal("accepted metadata limit above MaxMetadataBytes")
	}
}

func TestMonthlyPeriodsUseCalendarBoundaries(t *testing.T) {
	b := Board{Name: "season", Order: Descending, Reset: Monthly}
	for _, tc := range []struct {
		at       time.Time
		id       string
		end      time.Time
		previous string
	}{
		{time.Date(2028, 2, 29, 23, 59, 59, 0, time.FixedZone("JST", 9*60*60)), "2028-02", time.Date(2028, 3, 1, 0, 0, 0, 0, time.UTC), "2028-01"},
		{time.Date(2028, 3, 1, 0, 0, 0, 0, time.UTC), "2028-03", time.Date(2028, 4, 1, 0, 0, 0, 0, time.UTC), "2028-02"},
		{time.Date(2027, 12, 31, 23, 0, 0, 0, time.UTC), "2027-12", time.Date(2028, 1, 1, 0, 0, 0, 0, time.UTC), "2027-11"},
	} {
		p := b.periodAt(tc.at)
		if p.ID != tc.id || !p.End.Equal(tc.end) || b.previous(p, 1).ID != tc.previous {
			t.Fatalf("periodAt(%s) = %+v previous=%s", tc.at, p, b.previous(p, 1).ID)
		}
	}
}

func TestSubscoreAndMetadataRoundTripThroughService(t *testing.T) {
	cfg := Config{Version: ConfigVersion, Boards: []Board{{Name: "score", Order: Descending, Reset: AllTime, MetadataMaxBytes: 32}}}
	svc, err := New(context.Background(), cfg, Options{Store: NewMemoryStore(), Now: func() time.Time { return time.Date(2026, 11, 29, 0, 0, 0, 0, time.UTC) }})
	if err != nil {
		t.Fatal(err)
	}
	meta := json.RawMessage(`{"car":"blue"}`)
	if _, err := svc.Submit(context.Background(), Submission{Board: "score", Account: "ada", Score: 100, Subscore: 2, Metadata: meta}); err != nil {
		t.Fatal(err)
	}
	meta[0] = 'x'
	if _, err := svc.Submit(context.Background(), Submission{Board: "score", Account: "bob", Score: 100, Subscore: 1, Metadata: json.RawMessage(`{"car":"red"}`)}); err != nil {
		t.Fatal(err)
	}
	p, err := svc.Top(context.Background(), "score", "", 0, 10)
	if err != nil || len(p.Entries) != 2 || p.Entries[0].Account != "ada" || string(p.Entries[0].Metadata) != `{"car":"blue"}` {
		t.Fatalf("page=%+v err=%v", p, err)
	}
	if !slices.Equal(p.Entries[0].Metadata, []byte(`{"car":"blue"}`)) {
		t.Fatalf("metadata was not copied: %s", p.Entries[0].Metadata)
	}
}
