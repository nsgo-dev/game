package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// CriterionResult records the outcome of one rubric criterion on a task.
type CriterionResult struct {
	Name   string `json:"name"`
	Weight int    `json:"weight"`
	Earned int    `json:"earned"`
	Passed bool   `json:"passed"`
	Detail string `json:"detail"`
}

// TaskReport records the evaluation result and per-criterion score breakdown for one task.
type TaskReport struct {
	ID          string            `json:"id"`
	Title       string            `json:"title"`
	Family      string            `json:"family,omitempty"`
	Score       int               `json:"score"`
	MaxScore    int               `json:"max_score"`
	MinScore    int               `json:"min_score"`
	Passed      bool              `json:"passed"`
	DurationMS  int64             `json:"duration_ms"`
	Criteria    []CriterionResult `json:"criteria"`
	AgentOutput string            `json:"agent_output,omitempty"`
	// AgentTimedOut reports that the agent hit its own timeout; grading still ran on what it left.
	AgentTimedOut         bool    `json:"agent_timed_out,omitempty"`
	AgentError            string  `json:"agent_error,omitempty"`
	AgentTurns            int     `json:"agent_turns,omitempty"`
	AgentToolCalls        int     `json:"agent_tool_calls,omitempty"`
	AgentPromptTokens     int     `json:"agent_prompt_tokens,omitempty"`
	AgentCompletionTokens int     `json:"agent_completion_tokens,omitempty"`
	Trials                int     `json:"trials"`
	PassRate              float64 `json:"pass_rate"`
	MinPassRate           float64 `json:"min_pass_rate,omitempty"`
	MeanScore             float64 `json:"mean_score"`
	StdDev                float64 `json:"stddev"`
	failingTranscript     *Transcript
}

// FamilyCriterionSummary aggregates pass/fail counts and earned points for one rubric criterion across a task family.
type FamilyCriterionSummary struct {
	Name        string  `json:"name"`
	PassedTasks int     `json:"passed_tasks"`
	TotalTasks  int     `json:"total_tasks"`
	PassRate    float64 `json:"pass_rate"`
	Earned      int     `json:"earned"`
	MaxWeight   int     `json:"max_weight"`
}

// FamilyReport summarizes task outcomes and per-criterion results for one task family so regressions point at a subsystem.
type FamilyReport struct {
	Family       string                   `json:"family"`
	PassedTasks  int                      `json:"passed_tasks"`
	TotalTasks   int                      `json:"total_tasks"`
	AverageScore float64                  `json:"average_score"`
	Criteria     []FamilyCriterionSummary `json:"criteria"`
}

// SuiteReport aggregates scores across every evaluated task.
type SuiteReport struct {
	Version      int                 `json:"version"`
	Timestamp    string              `json:"timestamp,omitempty"`
	Mode         string              `json:"mode"`
	Provider     string              `json:"provider,omitempty"`
	Model        string              `json:"model,omitempty"`
	AgentVersion string              `json:"agent_version,omitempty"`
	Skipped      bool                `json:"skipped,omitempty"`
	SkipReason   string              `json:"skip_reason,omitempty"`
	PassedTasks  int                 `json:"passed_tasks"`
	TotalTasks   int                 `json:"total_tasks"`
	AverageScore float64             `json:"average_score"`
	Passed       bool                `json:"passed"`
	Tasks        []TaskReport        `json:"tasks"`
	Families     []FamilyReport      `json:"families,omitempty"`
	CommitSHA    string              `json:"commit_sha,omitempty"`
	ContextHash  string              `json:"context_hash,omitempty"`
	MCPTools     map[string][]string `json:"mcp_tools,omitempty"`
	MCPToolsHash string              `json:"mcp_tools_hash,omitempty"`
}

// AggregateTaskReports combines repeated independent trials of one task into one report using a 100% pass-rate threshold (1.0).
func AggregateTaskReports(trials []TaskReport) TaskReport {
	return AggregateTaskReportsWithThreshold(trials, 1.0)
}

// AggregateTaskReportsWithThreshold combines repeated independent trials of one task into one report. The criteria, agent output, agent error, and failing transcript come from the first failing trial (or the first trial when all pass, without a failing transcript); duration, turns, tool calls, and tokens are summed over every trial. The task passes when pass_rate is at or above minPassRate.
func AggregateTaskReportsWithThreshold(trials []TaskReport, minPassRate float64) TaskReport {
	if len(trials) == 0 {
		return TaskReport{}
	}
	if math.IsNaN(minPassRate) {
		minPassRate = 1
	}
	if minPassRate < 0 {
		minPassRate = 0
	}
	if minPassRate > 1 {
		minPassRate = 1
	}
	out := trials[0]
	var failingTranscript *Transcript
	for _, t := range trials {
		if !t.Passed {
			out = t
			failingTranscript = t.failingTranscript
			break
		}
	}
	out.failingTranscript = failingTranscript
	out.Trials = len(trials)
	out.MinPassRate = minPassRate
	out.DurationMS = 0
	out.AgentTurns = 0
	out.AgentToolCalls = 0
	out.AgentPromptTokens = 0
	out.AgentCompletionTokens = 0
	var sum, pass float64
	for _, t := range trials {
		sum += float64(t.Score)
		if t.Passed {
			pass++
		}
		if t.AgentTimedOut {
			out.AgentTimedOut = true
		}
		out.DurationMS += t.DurationMS
		out.AgentTurns += t.AgentTurns
		out.AgentToolCalls += t.AgentToolCalls
		out.AgentPromptTokens += t.AgentPromptTokens
		out.AgentCompletionTokens += t.AgentCompletionTokens
	}
	n := float64(len(trials))
	out.MeanScore = sum / n
	out.PassRate = pass / n
	var variance float64
	for _, t := range trials {
		d := float64(t.Score) - out.MeanScore
		variance += d * d
	}
	out.StdDev = math.Sqrt(variance / n)
	out.Score = int(math.Round(out.MeanScore))
	out.Passed = out.PassRate+1e-9 >= minPassRate
	return out
}

// BuildSuiteReport computes aggregate totals and pass/fail status from task reports.
func BuildSuiteReport(mode string, tasks []TaskReport) SuiteReport {
	report := SuiteReport{
		Version:    CurrentTaskVersion,
		Mode:       mode,
		TotalTasks: len(tasks),
		Passed:     len(tasks) > 0,
		Tasks:      tasks,
	}
	sum := 0
	for _, t := range tasks {
		sum += t.Score
		if t.Passed {
			report.PassedTasks++
		} else {
			report.Passed = false
		}
	}
	if len(tasks) > 0 {
		report.AverageScore = float64(sum) / float64(len(tasks))
		report.Families = buildFamilyReports(tasks)
	}
	return report
}

func buildFamilyReports(tasks []TaskReport) []FamilyReport {
	type famAcc struct {
		passed        int
		total         int
		scoreSum      int
		criteriaOrder []string
		criteria      map[string]*FamilyCriterionSummary
	}
	byFamily := map[string]*famAcc{}
	for _, t := range tasks {
		fam := strings.TrimSpace(t.Family)
		if fam == "" {
			fam = "uncategorized"
		}
		acc := byFamily[fam]
		if acc == nil {
			acc = &famAcc{criteria: map[string]*FamilyCriterionSummary{}}
			byFamily[fam] = acc
		}
		acc.total++
		acc.scoreSum += t.Score
		if t.Passed {
			acc.passed++
		}
		for _, c := range t.Criteria {
			cs := acc.criteria[c.Name]
			if cs == nil {
				cs = &FamilyCriterionSummary{Name: c.Name}
				acc.criteria[c.Name] = cs
				acc.criteriaOrder = append(acc.criteriaOrder, c.Name)
			}
			cs.TotalTasks++
			if c.Passed {
				cs.PassedTasks++
			}
			cs.Earned += c.Earned
			cs.MaxWeight += c.Weight
		}
	}
	if len(byFamily) == 0 {
		return nil
	}
	names := make([]string, 0, len(byFamily))
	for name := range byFamily {
		names = append(names, name)
	}
	slices.Sort(names)

	out := make([]FamilyReport, 0, len(names))
	for _, name := range names {
		acc := byFamily[name]
		criteria := make([]FamilyCriterionSummary, 0, len(acc.criteriaOrder))
		for _, cname := range acc.criteriaOrder {
			cs := *acc.criteria[cname]
			if cs.TotalTasks > 0 {
				cs.PassRate = float64(cs.PassedTasks) / float64(cs.TotalTasks)
			}
			criteria = append(criteria, cs)
		}
		out = append(out, FamilyReport{
			Family:       name,
			PassedTasks:  acc.passed,
			TotalTasks:   acc.total,
			AverageScore: float64(acc.scoreSum) / float64(acc.total),
			Criteria:     criteria,
		})
	}
	return out
}

// BuildSkippedSuiteReport constructs a passing skipped report used when live agent evaluation is not configured.
func BuildSkippedSuiteReport(mode, reason string) SuiteReport {
	return SuiteReport{
		Version:    CurrentTaskVersion,
		Mode:       mode,
		Skipped:    true,
		SkipReason: strings.TrimSpace(reason),
		Passed:     true,
		Tasks:      []TaskReport{},
	}
}

// RenderMarkdown formats r as a GitHub-Flavored Markdown summary table suitable for stdout, files, or $GITHUB_STEP_SUMMARY.
func (r SuiteReport) RenderMarkdown() string {
	var b strings.Builder
	if r.Mode != "" {
		fmt.Fprintf(&b, "## Agent Evaluation Suite (%s)\n\n", r.Mode)
	} else {
		b.WriteString("## Agent Evaluation Suite\n\n")
	}
	fmt.Fprintf(&b, "- **Mode**: `%s`\n", r.Mode)
	if r.Provider != "" {
		fmt.Fprintf(&b, "- **Provider**: `%s`\n", r.Provider)
	}
	if r.Model != "" {
		fmt.Fprintf(&b, "- **Model**: `%s`\n", r.Model)
	}
	if r.AgentVersion != "" {
		fmt.Fprintf(&b, "- **Agent version**: `%s`\n", r.AgentVersion)
	}
	if r.CommitSHA != "" {
		fmt.Fprintf(&b, "- **Commit**: `%s`\n", shortSHA(r.CommitSHA))
	}
	if r.ContextHash != "" {
		fmt.Fprintf(&b, "- **Context hash**: `%s`\n", shortHash(r.ContextHash))
	}
	if r.MCPToolsHash != "" {
		fmt.Fprintf(&b, "- **MCP tools hash**: `%s`\n", shortHash(r.MCPToolsHash))
	}
	if r.Skipped {
		b.WriteString("- **Status**: SKIPPED\n")
		if r.SkipReason != "" {
			fmt.Fprintf(&b, "- **Reason**: %s\n", strings.TrimSpace(r.SkipReason))
		}
		return b.String()
	}

	fmt.Fprintf(&b, "- **Tasks passed**: %d / %d\n", r.PassedTasks, r.TotalTasks)
	fmt.Fprintf(&b, "- **Average score**: %.1f / 100\n", r.AverageScore)

	showAgentStats := r.Mode == ModeAgent || r.Mode == ModeEditor
	var totalPrompt, totalCompletion int
	for _, t := range r.Tasks {
		if t.AgentTurns > 0 || t.AgentToolCalls > 0 {
			showAgentStats = true
		}
		totalPrompt += t.AgentPromptTokens
		totalCompletion += t.AgentCompletionTokens
	}
	if totalPrompt > 0 || totalCompletion > 0 {
		fmt.Fprintf(&b, "- **Tokens**: %d prompt / %d completion\n", totalPrompt, totalCompletion)
	}
	b.WriteString("\n")

	if showAgentStats {
		b.WriteString("| Task | Score | Threshold | Criteria | Agent | Status | Duration |\n")
		b.WriteString("| --- | ---: | ---: | ---: | --- | --- | ---: |\n")
	} else {
		b.WriteString("| Task | Score | Threshold | Criteria | Status | Duration |\n")
		b.WriteString("| --- | ---: | ---: | ---: | --- | ---: |\n")
	}

	for _, t := range r.Tasks {
		passedCriteria := 0
		for _, c := range t.Criteria {
			if c.Passed {
				passedCriteria++
			}
		}
		status := "PASS"
		if !t.Passed {
			status = "FAIL"
		}
		if t.AgentTimedOut {
			status += " (agent timed out)"
		} else if t.AgentError != "" {
			status += " (agent error)"
		}
		if showAgentStats {
			agentStats := fmt.Sprintf("%d turns, %d tools", t.AgentTurns, t.AgentToolCalls)
			fmt.Fprintf(&b, "| `%s` (%s) | %d/%d | %d | %d/%d | %s | %s | %dms |\n",
				t.ID, mdCell(t.Title), t.Score, t.MaxScore, t.MinScore, passedCriteria, len(t.Criteria), agentStats, status, t.DurationMS)
		} else {
			fmt.Fprintf(&b, "| `%s` (%s) | %d/%d | %d | %d/%d | %s | %dms |\n",
				t.ID, mdCell(t.Title), t.Score, t.MaxScore, t.MinScore, passedCriteria, len(t.Criteria), status, t.DurationMS)
		}
	}

	if len(r.Families) > 0 {
		b.WriteString("\n### Results by Task Family\n\n")
		b.WriteString("| Family | Passed | Average | Per-Criterion Pass Rates |\n")
		b.WriteString("| --- | ---: | ---: | --- |\n")
		for _, fam := range r.Families {
			parts := make([]string, 0, len(fam.Criteria))
			for _, c := range fam.Criteria {
				parts = append(parts, fmt.Sprintf("`%s`: %d/%d", mdCell(c.Name), c.PassedTasks, c.TotalTasks))
			}
			fmt.Fprintf(&b, "| `%s` | %d/%d | %.1f | %s |\n",
				mdCell(fam.Family), fam.PassedTasks, fam.TotalTasks, fam.AverageScore, strings.Join(parts, ", "))
		}
	}

	b.WriteString("\n### Criterion Breakdown\n")
	for _, t := range r.Tasks {
		fmt.Fprintf(&b, "\n#### `%s` — %d/%d\n\n", t.ID, t.Score, t.MaxScore)
		if t.Trials > 1 {
			if t.MinPassRate > 0 && t.MinPassRate < 1 {
				fmt.Fprintf(&b, "%d trials: pass rate %.0f%%, mean score %.1f, standard deviation %.1f (min pass rate %.0f%%). The criteria below are from the first failing trial, or the first trial when all passed.\n\n", t.Trials, t.PassRate*100, t.MeanScore, t.StdDev, t.MinPassRate*100)
			} else {
				fmt.Fprintf(&b, "%d trials: pass rate %.0f%%, mean score %.1f, standard deviation %.1f. The criteria below are from the first failing trial, or the first trial when all passed.\n\n", t.Trials, t.PassRate*100, t.MeanScore, t.StdDev)
			}
		}
		if t.AgentError != "" {
			fmt.Fprintf(&b, "> Agent error: %s\n\n", mdCell(t.AgentError))
		}
		b.WriteString("| Criterion | Points | Status | Detail |\n")
		b.WriteString("| --- | ---: | --- | --- |\n")
		for _, c := range t.Criteria {
			status := "PASS"
			if !c.Passed {
				status = "FAIL"
			}
			fmt.Fprintf(&b, "| `%s` | %d/%d | %s | %s |\n", c.Name, c.Earned, c.Weight, status, mdCell(c.Detail))
		}
	}
	return b.String()
}

func mdCell(s string) string {
	s = strings.ReplaceAll(strings.TrimSpace(s), "\n", " ")
	return strings.ReplaceAll(s, "|", "\\|")
}

// WriteJSON writes r as formatted deterministic JSON to path.
func (r SuiteReport) WriteJSON(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create report directory: %w", err)
	}
	data, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal JSON report: %w", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write JSON report %s: %w", path, err)
	}
	return nil
}

// WriteMarkdown writes r.RenderMarkdown() to path, replacing any existing file.
func (r SuiteReport) WriteMarkdown(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create markdown report directory: %w", err)
	}
	if err := os.WriteFile(path, []byte(r.RenderMarkdown()), 0o644); err != nil {
		return fmt.Errorf("write markdown report %s: %w", path, err)
	}
	return nil
}

// WriteFailingTranscripts writes the scrubbed transcript of the first failing trial for each task that had a failing trial under dir, returning the written file paths in task order.
func (r SuiteReport) WriteFailingTranscripts(dir string) ([]string, error) {
	var written []string
	for _, task := range r.Tasks {
		if task.failingTranscript == nil {
			continue
		}
		if strings.TrimSpace(task.ID) == "" {
			return nil, errors.New("write failing transcript: task id is required")
		}
		if err := validateTaskID(task.ID); err != nil {
			return nil, fmt.Errorf("write failing transcript for %q: %w", task.ID, err)
		}
		outPath, err := safeJoin(dir, fmt.Sprintf("%s.transcript.json", task.ID))
		if err != nil {
			return nil, fmt.Errorf("write failing transcript for %q: %w", task.ID, err)
		}
		if err := task.failingTranscript.WriteJSON(outPath); err != nil {
			return nil, err
		}
		written = append(written, outPath)
	}
	return written, nil
}

// CompactForHistory returns a copy of r suitable for one compact JSONL history line: verbose agent transcripts are dropped while metadata, scores, trial statistics, and criterion outcomes stay intact.
func (r SuiteReport) CompactForHistory() SuiteReport {
	cp := r
	if r.MCPTools != nil {
		cp.MCPTools = normalizeMCPTools(r.MCPTools)
	}
	if len(r.Tasks) > 0 {
		cp.Tasks = make([]TaskReport, len(r.Tasks))
		for i, t := range r.Tasks {
			tc := t
			tc.AgentOutput = ""
			tc.failingTranscript = nil
			if len(tc.AgentError) > 512 {
				tc.AgentError = truncateUTF8(tc.AgentError, 512)
			}
			if len(t.Criteria) > 0 {
				tc.Criteria = make([]CriterionResult, len(t.Criteria))
				copy(tc.Criteria, t.Criteria)
			}
			cp.Tasks[i] = tc
		}
	}
	if len(r.Families) > 0 {
		cp.Families = make([]FamilyReport, len(r.Families))
		for i, f := range r.Families {
			fc := f
			if len(f.Criteria) > 0 {
				fc.Criteria = make([]FamilyCriterionSummary, len(f.Criteria))
				copy(fc.Criteria, f.Criteria)
			}
			cp.Families[i] = fc
		}
	}
	return cp
}

func shortSHA(sha string) string {
	sha = strings.TrimSpace(sha)
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

func shortHash(h string) string {
	h = strings.TrimSpace(h)
	if len(h) > 12 {
		return h[:12]
	}
	return h
}
