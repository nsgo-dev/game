package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
)

// CriterionChange describes a criterion whose pass state changed between two
// comparable suite reports.
type CriterionChange struct {
	TaskID         string `json:"task_id"`
	Family         string `json:"family,omitempty"`
	Criterion      string `json:"criterion"`
	PreviousPassed bool   `json:"previous_passed"`
	CurrentPassed  bool   `json:"current_passed"`
}

// CompareSuiteReports returns changed criterion states when mode and model
// match and neither report was skipped. Reports from another model are
// deliberately ignored.
func CompareSuiteReports(current, previous SuiteReport) []CriterionChange {
	if current.Skipped || previous.Skipped {
		return nil
	}
	if current.Mode != previous.Mode || current.Model != previous.Model {
		return nil
	}
	previousTasks := make(map[string]TaskReport, len(previous.Tasks))
	for _, task := range previous.Tasks {
		previousTasks[task.ID] = task
	}
	var changes []CriterionChange
	for _, task := range current.Tasks {
		old, ok := previousTasks[task.ID]
		if !ok {
			continue
		}
		oldCriteria := make(map[string]CriterionResult, len(old.Criteria))
		for _, criterion := range old.Criteria {
			oldCriteria[criterion.Name] = criterion
		}
		for _, criterion := range task.Criteria {
			before, ok := oldCriteria[criterion.Name]
			if ok && before.Passed != criterion.Passed {
				changes = append(changes, CriterionChange{
					TaskID:         task.ID,
					Family:         task.Family,
					Criterion:      criterion.Name,
					PreviousPassed: before.Passed,
					CurrentPassed:  criterion.Passed,
				})
			}
		}
	}
	return changes
}

// LoadReports reads either a single JSON SuiteReport file or a JSON Lines
// history file (one JSON SuiteReport per line) in file order.
func LoadReports(path string) ([]SuiteReport, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseReports(data)
}

// ParseReports decodes data containing either a single JSON SuiteReport
// (pretty-printed or compact) or JSON Lines (one SuiteReport per non-empty line).
func ParseReports(data []byte) ([]SuiteReport, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, nil
	}

	// Try decoding as a single JSON object with no trailing content first so
	// pretty-printed report.json files work seamlessly alongside JSONL files.
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	var single SuiteReport
	if err := dec.Decode(&single); err == nil {
		var extra any
		if err2 := dec.Decode(&extra); errors.Is(err2, io.EOF) {
			return []SuiteReport{single}, nil
		}
	}

	var reports []SuiteReport
	scanner := bufio.NewScanner(bytes.NewReader(data))
	scanner.Buffer(make([]byte, 0, 64<<10), 8<<20)
	lineNum := 0
	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var rep SuiteReport
		if err := json.Unmarshal([]byte(line), &rep); err != nil {
			return nil, fmt.Errorf("line %d: %w", lineNum, err)
		}
		reports = append(reports, rep)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return reports, nil
}

// FindLastComparable scans history from newest to oldest and returns the most
// recent non-skipped report with the same mode and model as current.
func FindLastComparable(current SuiteReport, history []SuiteReport) (SuiteReport, bool) {
	if current.Skipped {
		return SuiteReport{}, false
	}
	for i := len(history) - 1; i >= 0; i-- {
		candidate := history[i]
		if candidate.Skipped {
			continue
		}
		if candidate.Mode == current.Mode && candidate.Model == current.Model {
			return candidate, true
		}
	}
	return SuiteReport{}, false
}
