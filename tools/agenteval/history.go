package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

const (
	// TrackerMarker identifies the single open regression tracking issue updated by the scheduled workflow.
	TrackerMarker = "<!-- agent-eval-regression-tracker -->"

	// DefaultDropWindow is the default number of recent comparable runs used to compute the rolling median pass rate.
	DefaultDropWindow = 7
	// DefaultDropMargin is the default pass-rate drop below the rolling median that triggers a regression alert.
	DefaultDropMargin = 0.20
	// DefaultDropMinRuns is the default minimum number of prior comparable runs required before alerting on a drop.
	DefaultDropMinRuns = 3
)

// CommitRef identifies one commit in the range between two comparable evaluation runs.
type CommitRef struct {
	SHA     string `json:"sha"`
	Subject string `json:"subject"`
}

// TaskDrop records a task whose pass rate dropped below its rolling median by more than the configured margin.
type TaskDrop struct {
	TaskID           string            `json:"task_id"`
	CurrentPassRate  float64           `json:"current_pass_rate"`
	MedianPassRate   float64           `json:"median_pass_rate"`
	Drop             float64           `json:"drop"`
	BaselineRuns     int               `json:"baseline_runs"`
	CurrentMeanScore float64           `json:"current_mean_score"`
	ChangedCriteria  []CriterionChange `json:"changed_criteria,omitempty"`
}

// DropCheckOptions configures rolling-median regression detection.
type DropCheckOptions struct {
	Window   int
	Margin   float64
	MinRuns  int
	Repo     string // optional "owner/repo" used to construct GitHub compare and commit links
	RepoRoot string // optional git repository root used to enumerate commits between SHAs
	RunURL   string // optional workflow run URL linked in the alert issue body
}

// DropAlert describes the result of checking a SuiteReport against prior history.
type DropAlert struct {
	Dropped              bool              `json:"dropped"`
	Marker               string            `json:"marker"`
	Title                string            `json:"title,omitempty"`
	Mode                 string            `json:"mode"`
	Provider             string            `json:"provider,omitempty"`
	Model                string            `json:"model,omitempty"`
	AgentVersion         string            `json:"agent_version,omitempty"`
	Timestamp            string            `json:"timestamp,omitempty"`
	Window               int               `json:"window"`
	Margin               float64           `json:"margin"`
	MinRuns              int               `json:"min_runs"`
	PreviousCommitSHA    string            `json:"previous_commit_sha,omitempty"`
	CurrentCommitSHA     string            `json:"current_commit_sha,omitempty"`
	PreviousContextHash  string            `json:"previous_context_hash,omitempty"`
	CurrentContextHash   string            `json:"current_context_hash,omitempty"`
	PreviousMCPToolsHash string            `json:"previous_mcp_tools_hash,omitempty"`
	CurrentMCPToolsHash  string            `json:"current_mcp_tools_hash,omitempty"`
	CompareURL           string            `json:"compare_url,omitempty"`
	RunURL               string            `json:"run_url,omitempty"`
	Repo                 string            `json:"repo,omitempty"`
	Commits              []CommitRef       `json:"commits,omitempty"`
	Tasks                []TaskDrop        `json:"tasks,omitempty"`
	ChangedCriteria      []CriterionChange `json:"changed_criteria,omitempty"`
}

// AppendHistory appends report (compacted for history) as a single deterministic JSON line to path.
func AppendHistory(path string, report SuiteReport) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create history directory: %w", err)
	}
	line, err := json.Marshal(report.CompactForHistory())
	if err != nil {
		return fmt.Errorf("marshal history entry: %w", err)
	}
	line = append(line, '\n')
	if needsLeadingNewline(path) {
		line = append([]byte{'\n'}, line...)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("open history %s: %w", path, err)
	}
	if _, err := f.Write(line); err != nil {
		_ = f.Close()
		return fmt.Errorf("append history %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close history %s: %w", path, err)
	}
	return nil
}

func needsLeadingNewline(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil || info.Size() == 0 {
		return false
	}
	var last [1]byte
	if _, err := f.ReadAt(last[:], info.Size()-1); err != nil {
		return false
	}
	return last[0] != '\n'
}

// CheckPassRateDrop checks whether any task in current dropped in pass_rate by more than opts.Margin from its rolling median across the last opts.Window comparable non-skipped runs (same mode and model).
func CheckPassRateDrop(current SuiteReport, history []SuiteReport, opts DropCheckOptions) DropAlert {
	window := opts.Window
	if window <= 0 {
		window = DefaultDropWindow
	}
	margin := opts.Margin
	if math.IsNaN(margin) || math.IsInf(margin, 0) || margin <= 0 || margin > 1 {
		margin = DefaultDropMargin
	}
	minRuns := opts.MinRuns
	if minRuns <= 0 {
		minRuns = DefaultDropMinRuns
	}

	alert := DropAlert{
		Marker:              TrackerMarker,
		Mode:                current.Mode,
		Provider:            current.Provider,
		Model:               current.Model,
		AgentVersion:        current.AgentVersion,
		Timestamp:           current.Timestamp,
		Window:              window,
		Margin:              margin,
		MinRuns:             minRuns,
		CurrentCommitSHA:    current.CommitSHA,
		CurrentContextHash:  current.ContextHash,
		CurrentMCPToolsHash: current.MCPToolsHash,
		RunURL:              strings.TrimSpace(opts.RunURL),
		Repo:                strings.TrimSpace(opts.Repo),
	}
	if current.Skipped {
		return alert
	}

	var comparableRuns []SuiteReport
	for _, h := range history {
		if h.Skipped {
			continue
		}
		if h.Mode == current.Mode && h.Model == current.Model {
			comparableRuns = append(comparableRuns, h)
		}
	}
	if len(comparableRuns) == 0 {
		return alert
	}

	last := comparableRuns[len(comparableRuns)-1]
	alert.PreviousCommitSHA = last.CommitSHA
	alert.PreviousContextHash = last.ContextHash
	alert.PreviousMCPToolsHash = last.MCPToolsHash
	allChanges := CompareSuiteReports(current, last)
	alert.ChangedCriteria = allChanges

	changesByTask := map[string][]CriterionChange{}
	for _, ch := range allChanges {
		changesByTask[ch.TaskID] = append(changesByTask[ch.TaskID], ch)
	}

	for _, task := range current.Tasks {
		rates := make([]float64, 0, window)
		for i := len(comparableRuns) - 1; i >= 0 && len(rates) < window; i-- {
			if prevTask, ok := findTaskInReport(comparableRuns[i], task.ID); ok {
				rates = append(rates, prevTask.PassRate)
			}
		}
		if len(rates) < minRuns {
			continue
		}
		median := medianFloat64(rates)
		drop := median - task.PassRate
		if drop > margin+1e-9 {
			alert.Tasks = append(alert.Tasks, TaskDrop{
				TaskID:           task.ID,
				CurrentPassRate:  task.PassRate,
				MedianPassRate:   median,
				Drop:             drop,
				BaselineRuns:     len(rates),
				CurrentMeanScore: task.MeanScore,
				ChangedCriteria:  changesByTask[task.ID],
			})
		}
	}

	if len(alert.Tasks) == 0 {
		return alert
	}

	alert.Dropped = true
	ids := make([]string, len(alert.Tasks))
	for i, td := range alert.Tasks {
		ids[i] = td.TaskID
	}
	alert.Title = fmt.Sprintf("Agent eval: pass rate drop on %s", strings.Join(ids, ", "))

	if isHexSHA(alert.PreviousCommitSHA) && isHexSHA(alert.CurrentCommitSHA) && alert.PreviousCommitSHA != alert.CurrentCommitSHA {
		if alert.Repo != "" {
			alert.CompareURL = fmt.Sprintf("https://github.com/%s/compare/%s...%s", alert.Repo, alert.PreviousCommitSHA, alert.CurrentCommitSHA)
		}
		if strings.TrimSpace(opts.RepoRoot) != "" {
			alert.Commits = gitCommitsBetween(opts.RepoRoot, alert.PreviousCommitSHA, alert.CurrentCommitSHA, 50)
		}
	}

	return alert
}

func findTaskInReport(rep SuiteReport, taskID string) (TaskReport, bool) {
	for _, t := range rep.Tasks {
		if t.ID == taskID {
			return t, true
		}
	}
	return TaskReport{}, false
}

func medianFloat64(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	cp := append([]float64(nil), values...)
	slices.Sort(cp)
	mid := len(cp) / 2
	if len(cp)%2 == 1 {
		return cp[mid]
	}
	return (cp[mid-1] + cp[mid]) / 2.0
}

func isHexSHA(s string) bool {
	if len(s) < 4 || len(s) > 64 {
		return false
	}
	for i := range len(s) {
		c := s[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')) {
			return false
		}
	}
	return true
}

func gitCommitsBetween(repoRoot, prevSHA, currSHA string, limit int) []CommitRef {
	if !isHexSHA(prevSHA) || !isHexSHA(currSHA) {
		return nil
	}
	if limit <= 0 {
		limit = 50
	}
	cmd := exec.Command("git", "-C", repoRoot, "log", fmt.Sprintf("--max-count=%d", limit), "--format=%H\t%s", prevSHA+".."+currSHA)
	out, err := cmd.Output()
	if err != nil {
		return nil
	}
	var commits []CommitRef
	for line := range strings.SplitSeq(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		sha, subj, ok := strings.Cut(line, "\t")
		if !ok {
			continue
		}
		commits = append(commits, CommitRef{
			SHA:     strings.TrimSpace(sha),
			Subject: strings.TrimSpace(subj),
		})
	}
	return commits
}

// WriteJSON writes a as deterministic indented JSON to path.
func (a DropAlert) WriteJSON(path string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create alert directory: %w", err)
	}
	data, err := json.MarshalIndent(a, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal alert JSON: %w", err)
	}
	data = append(data, '\n')
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("write alert JSON %s: %w", path, err)
	}
	return nil
}

// RenderMarkdown formats a as the GitHub tracking issue body, starting with TrackerMarker.
func (a DropAlert) RenderMarkdown() string {
	var b strings.Builder
	b.WriteString(TrackerMarker + "\n")
	b.WriteString("## Agent Eval Pass-Rate Regression\n\n")
	fmt.Fprintf(&b, "- **Mode**: `%s`\n", a.Mode)
	if a.Provider != "" {
		fmt.Fprintf(&b, "- **Provider**: `%s`\n", a.Provider)
	}
	if a.Model != "" {
		fmt.Fprintf(&b, "- **Model**: `%s`\n", a.Model)
	}
	if a.AgentVersion != "" {
		fmt.Fprintf(&b, "- **Agent version**: `%s`\n", a.AgentVersion)
	}
	if a.Timestamp != "" {
		fmt.Fprintf(&b, "- **Run timestamp**: `%s`\n", a.Timestamp)
	}
	if a.CurrentCommitSHA != "" {
		fmt.Fprintf(&b, "- **Current commit**: `%s`\n", shortSHA(a.CurrentCommitSHA))
	}
	if a.PreviousCommitSHA != "" {
		fmt.Fprintf(&b, "- **Last comparable commit**: `%s`\n", shortSHA(a.PreviousCommitSHA))
	}
	fmt.Fprintf(&b, "- **Alert rule**: drop > %.0f%% below rolling median (window %d, min %d runs)\n", a.Margin*100, a.Window, a.MinRuns)
	if a.CurrentContextHash != "" && a.PreviousContextHash != "" && a.CurrentContextHash != a.PreviousContextHash {
		fmt.Fprintf(&b, "- **Staged docs/skill hash changed**: `%s` -> `%s`\n", shortHash(a.PreviousContextHash), shortHash(a.CurrentContextHash))
	}
	if a.CurrentMCPToolsHash != "" && a.PreviousMCPToolsHash != "" && a.CurrentMCPToolsHash != a.PreviousMCPToolsHash {
		fmt.Fprintf(&b, "- **MCP tool list hash changed**: `%s` -> `%s`\n", shortHash(a.PreviousMCPToolsHash), shortHash(a.CurrentMCPToolsHash))
	}
	if a.RunURL != "" {
		fmt.Fprintf(&b, "- **Workflow run**: %s\n", a.RunURL)
	}
	b.WriteString("\n### Dropped Tasks\n\n")
	b.WriteString("| Task | Pass Rate | Rolling Median | Drop | Baseline Runs | Mean Score |\n")
	b.WriteString("| --- | ---: | ---: | ---: | ---: | ---: |\n")
	for _, td := range a.Tasks {
		fmt.Fprintf(&b, "| `%s` | %.0f%% | %.0f%% | -%.0f%% | %d | %.1f |\n",
			td.TaskID, td.CurrentPassRate*100, td.MedianPassRate*100, td.Drop*100, td.BaselineRuns, td.CurrentMeanScore)
	}

	if len(a.ChangedCriteria) > 0 {
		b.WriteString("\n### Changed Criteria (vs. last comparable run)\n\n")
		b.WriteString("| Task | Criterion | Previous | Current |\n")
		b.WriteString("| --- | --- | --- | --- |\n")
		for _, ch := range a.ChangedCriteria {
			fmt.Fprintf(&b, "| `%s` | `%s` | %s | %s |\n",
				ch.TaskID, ch.Criterion, passLabel(ch.PreviousPassed), passLabel(ch.CurrentPassed))
		}
	}

	if a.CompareURL != "" || len(a.Commits) > 0 {
		b.WriteString("\n### Commits in Between\n\n")
		if a.CompareURL != "" {
			fmt.Fprintf(&b, "Compare: %s\n\n", a.CompareURL)
		}
		for _, c := range a.Commits {
			if a.Repo != "" {
				fmt.Fprintf(&b, "- [`%s`](https://github.com/%s/commit/%s) %s\n", shortSHA(c.SHA), a.Repo, c.SHA, c.Subject)
			} else {
				fmt.Fprintf(&b, "- `%s` %s\n", shortSHA(c.SHA), c.Subject)
			}
		}
	}

	return b.String()
}

func passLabel(passed bool) string {
	if passed {
		return "PASS"
	}
	return "FAIL"
}

// RenderHistoryREADME renders a deterministic Markdown summary page for the agent-eval-history branch with per-task trends and recent runs.
func RenderHistoryREADME(history []SuiteReport) string {
	var b strings.Builder
	b.WriteString("# Agent Eval History\n\n")
	b.WriteString("This branch records scheduled `tools/agenteval` runs as one JSON object per line in `history.jsonl`. Compare a local run against the last comparable entry (same mode and model) with:\n\n")
	b.WriteString("```sh\n")
	b.WriteString("go run ./tools/agenteval -mode=agent -compare history.jsonl\n")
	b.WriteString("```\n\n")

	if len(history) == 0 {
		b.WriteString("No evaluation runs have been recorded yet.\n")
		return b.String()
	}

	latest := history[len(history)-1]
	b.WriteString("## Latest Run\n\n")
	if latest.Timestamp != "" {
		fmt.Fprintf(&b, "- **Timestamp**: `%s`\n", latest.Timestamp)
	}
	fmt.Fprintf(&b, "- **Mode**: `%s`\n", latest.Mode)
	if latest.Provider != "" {
		fmt.Fprintf(&b, "- **Provider**: `%s`\n", latest.Provider)
	}
	if latest.Model != "" {
		fmt.Fprintf(&b, "- **Model**: `%s`\n", latest.Model)
	}
	if latest.AgentVersion != "" {
		fmt.Fprintf(&b, "- **Agent version**: `%s`\n", latest.AgentVersion)
	}
	if latest.CommitSHA != "" {
		fmt.Fprintf(&b, "- **Commit**: `%s`\n", shortSHA(latest.CommitSHA))
	}
	if latest.ContextHash != "" {
		fmt.Fprintf(&b, "- **Context hash**: `%s`\n", shortHash(latest.ContextHash))
	}
	if latest.MCPToolsHash != "" {
		fmt.Fprintf(&b, "- **MCP tools hash**: `%s`\n", shortHash(latest.MCPToolsHash))
	}
	switch {
	case latest.Skipped:
		if reason := strings.TrimSpace(latest.SkipReason); reason != "" {
			fmt.Fprintf(&b, "- **Status**: SKIPPED (%s)\n", reason)
		} else {
			b.WriteString("- **Status**: SKIPPED\n")
		}
	case latest.Passed:
		fmt.Fprintf(&b, "- **Status**: PASS (%d/%d tasks, avg %.1f/100)\n", latest.PassedTasks, latest.TotalTasks, latest.AverageScore)
	default:
		fmt.Fprintf(&b, "- **Status**: FAIL (%d/%d tasks, avg %.1f/100)\n", latest.PassedTasks, latest.TotalTasks, latest.AverageScore)
	}
	b.WriteString("\n")

	type seriesKey struct {
		mode  string
		model string
	}
	groups := map[seriesKey][]SuiteReport{}
	for _, rep := range history {
		if rep.Skipped {
			continue
		}
		k := seriesKey{mode: rep.Mode, model: rep.Model}
		groups[k] = append(groups[k], rep)
	}

	if len(groups) > 0 {
		keys := make([]seriesKey, 0, len(groups))
		for k := range groups {
			keys = append(keys, k)
		}
		slices.SortFunc(keys, func(a, b seriesKey) int {
			if c := cmp.Compare(a.mode, b.mode); c != 0 {
				return c
			}
			return cmp.Compare(a.model, b.model)
		})

		b.WriteString("## Per-Task Trends\n\n")
		for _, k := range keys {
			runs := groups[k]
			label := k.mode
			if k.model != "" {
				label = fmt.Sprintf("%s / %s", k.mode, k.model)
			}
			fmt.Fprintf(&b, "### `%s` (%d runs)\n\n", label, len(runs))
			b.WriteString("| Task | Latest Pass Rate | Rolling Median (7) | Delta | Latest Mean | Recent Pass Rates (oldest → newest) |\n")
			b.WriteString("| --- | ---: | ---: | ---: | ---: | --- |\n")

			taskIDs := collectSortedTaskIDs(runs)
			for _, id := range taskIDs {
				var rates []float64
				var latestTask TaskReport
				for _, run := range runs {
					if tr, ok := findTaskInReport(run, id); ok {
						rates = append(rates, tr.PassRate)
						latestTask = tr
					}
				}
				if len(rates) == 0 {
					continue
				}
				windowRates := rates
				if len(windowRates) > DefaultDropWindow {
					windowRates = windowRates[len(windowRates)-DefaultDropWindow:]
				}
				median := medianFloat64(windowRates)
				delta := latestTask.PassRate - median
				if math.Abs(delta) < 0.005 {
					delta = 0
				}
				trendParts := make([]string, len(windowRates))
				for i, r := range windowRates {
					trendParts[i] = fmt.Sprintf("%.0f%%", r*100)
				}
				fmt.Fprintf(&b, "| `%s` | %.0f%% | %.0f%% | %+.0f%% | %.1f | %s |\n",
					id, latestTask.PassRate*100, median*100, delta*100, latestTask.MeanScore, strings.Join(trendParts, " → "))
			}
			b.WriteString("\n")
		}
	}

	b.WriteString("## Recent Runs\n\n")
	b.WriteString("| Timestamp | Commit | Mode | Model | Status | Tasks | Avg Score | Context | MCP |\n")
	b.WriteString("| --- | --- | --- | --- | --- | ---: | ---: | --- | --- |\n")
	limit := 20
	for i := len(history) - 1; i >= 0 && len(history)-1-i < limit; i-- {
		r := history[i]
		ts := r.Timestamp
		if ts == "" {
			ts = "-"
		}
		commit := shortSHA(r.CommitSHA)
		if commit == "" {
			commit = "-"
		}
		model := r.Model
		if model == "" {
			model = "-"
		}
		ctxHash := shortHash(r.ContextHash)
		if ctxHash == "" {
			ctxHash = "-"
		}
		mcpHash := shortHash(r.MCPToolsHash)
		if mcpHash == "" {
			mcpHash = "-"
		}
		status := "PASS"
		tasksCol := fmt.Sprintf("%d/%d", r.PassedTasks, r.TotalTasks)
		avgCol := fmt.Sprintf("%.1f", r.AverageScore)
		if r.Skipped {
			status = "SKIPPED"
			tasksCol = "-"
			avgCol = "-"
		} else if !r.Passed {
			status = "FAIL"
		}
		fmt.Fprintf(&b, "| `%s` | `%s` | `%s` | `%s` | %s | %s | %s | `%s` | `%s` |\n",
			mdCell(ts), mdCell(commit), mdCell(r.Mode), mdCell(model), status, tasksCol, avgCol, mdCell(ctxHash), mdCell(mcpHash))
	}

	return b.String()
}

func collectSortedTaskIDs(runs []SuiteReport) []string {
	seen := map[string]bool{}
	var ids []string
	for _, r := range runs {
		for _, t := range r.Tasks {
			if !seen[t.ID] {
				seen[t.ID] = true
				ids = append(ids, t.ID)
			}
		}
	}
	slices.Sort(ids)
	return ids
}
