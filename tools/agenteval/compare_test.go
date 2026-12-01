package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompareSuiteReportsFlagsDropsAndIgnoresModel(t *testing.T) {
	previous := SuiteReport{Mode: ModeAgent, Model: "model-a", Tasks: []TaskReport{{ID: "menu", Criteria: []CriterionResult{{Name: "builds", Passed: true}, {Name: "docs", Passed: true}}}}}
	current := SuiteReport{Mode: ModeAgent, Model: "model-a", Tasks: []TaskReport{{ID: "menu", Criteria: []CriterionResult{{Name: "builds", Passed: false}, {Name: "docs", Passed: true}}}}}
	changes := CompareSuiteReports(current, previous)
	if len(changes) != 1 || changes[0].TaskID != "menu" || changes[0].Criterion != "builds" || !changes[0].PreviousPassed || changes[0].CurrentPassed {
		t.Fatalf("changes = %+v", changes)
	}
	current.Model = "model-b"
	if got := CompareSuiteReports(current, previous); len(got) != 0 {
		t.Fatalf("different model comparison = %+v", got)
	}
	current.Model = "model-a"
	previous.Skipped = true
	if got := CompareSuiteReports(current, previous); len(got) != 0 {
		t.Fatalf("skipped baseline comparison = %+v", got)
	}
}

func TestLoadReportsJSONAndJSONLAndFindLastComparable(t *testing.T) {
	dir := t.TempDir()

	// Single pretty-printed JSON report.
	singlePath := filepath.Join(dir, "single.json")
	single := SuiteReport{
		Version:   CurrentTaskVersion,
		Mode:      ModeAgent,
		Model:     "model-a",
		CommitSHA: "111111111111",
		Tasks:     []TaskReport{{ID: "add-menu", Criteria: []CriterionResult{{Name: "builds_cleanly", Passed: true}}}},
	}
	if err := single.WriteJSON(singlePath); err != nil {
		t.Fatalf("WriteJSON: %v", err)
	}
	loadedSingle, err := LoadReports(singlePath)
	if err != nil || len(loadedSingle) != 1 || loadedSingle[0].CommitSHA != "111111111111" {
		t.Fatalf("LoadReports(single) = (%+v, %v)", loadedSingle, err)
	}

	// JSON Lines history containing mixed models, modes, and skipped runs.
	historyPath := filepath.Join(dir, "history.jsonl")
	entries := []SuiteReport{
		{
			Version:   CurrentTaskVersion,
			Mode:      ModeAgent,
			Model:     "model-a",
			CommitSHA: "aaaa1111aaaa",
			Tasks:     []TaskReport{{ID: "add-menu", Criteria: []CriterionResult{{Name: "builds_cleanly", Passed: true}}}},
		},
		{
			Version:   CurrentTaskVersion,
			Mode:      ModeAgent,
			Model:     "model-b",
			CommitSHA: "bbbb2222bbbb",
			Tasks:     []TaskReport{{ID: "add-menu", Criteria: []CriterionResult{{Name: "builds_cleanly", Passed: false}}}},
		},
		{
			Version:    CurrentTaskVersion,
			Mode:       ModeAgent,
			Model:      "model-a",
			CommitSHA:  "cccc3333cccc",
			Skipped:    true,
			SkipReason: "no API key",
			Passed:     true,
		},
		{
			Version:   CurrentTaskVersion,
			Mode:      ModeCommand,
			Model:     "model-a",
			CommitSHA: "dddd4444dddd",
			Tasks:     []TaskReport{{ID: "add-menu", Criteria: []CriterionResult{{Name: "builds_cleanly", Passed: false}}}},
		},
	}
	for _, entry := range entries {
		if err := AppendHistory(historyPath, entry); err != nil {
			t.Fatalf("AppendHistory: %v", err)
		}
	}

	loadedHistory, err := LoadReports(historyPath)
	if err != nil || len(loadedHistory) != len(entries) {
		t.Fatalf("LoadReports(jsonl) = (%d entries, %v), want %d", len(loadedHistory), err, len(entries))
	}

	current := SuiteReport{
		Mode:  ModeAgent,
		Model: "model-a",
		Tasks: []TaskReport{{ID: "add-menu", Criteria: []CriterionResult{{Name: "builds_cleanly", Passed: false}}}},
	}
	prev, ok := FindLastComparable(current, loadedHistory)
	if !ok {
		t.Fatal("FindLastComparable returned false, want true")
	}
	if prev.CommitSHA != "aaaa1111aaaa" {
		t.Fatalf("FindLastComparable selected %q, want aaaa1111aaaa (ignoring model-b, skipped, and command runs)", prev.CommitSHA)
	}
	changes := CompareSuiteReports(current, prev)
	if len(changes) != 1 || changes[0].Criterion != "builds_cleanly" || !changes[0].PreviousPassed || changes[0].CurrentPassed {
		t.Fatalf("CompareSuiteReports = %+v", changes)
	}

	// Empty file returns empty slice without error.
	emptyPath := filepath.Join(dir, "empty.jsonl")
	if err := os.WriteFile(emptyPath, []byte("\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if empty, err := LoadReports(emptyPath); err != nil || len(empty) != 0 {
		t.Fatalf("LoadReports(empty) = (%+v, %v)", empty, err)
	}

	// Malformed JSONL reports the accurate 1-based line number even after leading blank lines.
	badPath := filepath.Join(dir, "bad.jsonl")
	if err := os.WriteFile(badPath, []byte("\n{\"mode\":\"agent\"}\n{not-json}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadReports(badPath); err == nil || !strings.Contains(err.Error(), "line 3:") {
		t.Fatalf("LoadReports(bad) err = %v, want line 3 error", err)
	}
}
