package liveops

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBatchProviderDurableFlushAndPurge(t *testing.T) {
	p := filepath.Join(t.TempDir(), "events.jsonl")
	var got []byte
	b, _ := NewBatchProvider(p, 1<<20, func(data []byte) error { got = append([]byte(nil), data...); return nil })
	if err := b.Send(Event{Name: "start", Time: time.Unix(1, 0)}); err != nil {
		t.Fatal(err)
	}
	if b.Pending() != 1 {
		t.Fatal("pending")
	}
	if err := b.Flush(); err != nil || len(got) == 0 {
		t.Fatalf("flush %v", err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatal(err)
	}
	if err := b.Purge(); err != nil {
		t.Fatal(err)
	}
}

func TestBatchProviderKeepsNewestWholeEventsWithinLimit(t *testing.T) {
	p := filepath.Join(t.TempDir(), "events.jsonl")
	line, err := json.Marshal(Event{Name: "a", Time: time.Unix(1, 0).UTC()})
	if err != nil {
		t.Fatal(err)
	}
	// Room for exactly two events: the third must drop only the oldest one.
	b, err := NewBatchProvider(p, 2*(len(line)+1), func([]byte) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"a", "b", "c"} {
		if err := b.Send(Event{Name: name, Time: time.Unix(1, 0).UTC()}); err != nil {
			t.Fatal(err)
		}
	}
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], `"name":"b"`) || !strings.Contains(lines[1], `"name":"c"`) {
		t.Fatalf("queue after overflow = %q, want events b and c", data)
	}
}
