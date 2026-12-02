// Command agenteval runs fixed evaluation tasks for the game layer: in reference mode it grades the hand-written reference solutions as an API regression suite, in command mode it runs an external agent command on each task's starter workspace, in agent mode it runs a built-in tool-calling coding agent against the staged docs, skill, and MCP config, and in editor mode it boots a headless editor with in-memory editormcp and grades the pending turn or review, reporting a score (0..100) per task in Markdown and optional JSON.
//
//	go run ./tools/agenteval
//	go run ./tools/agenteval -out report.json -markdown-out summary.md -summary "$GITHUB_STEP_SUMMARY"
//	go run ./tools/agenteval -mode=command -agent-cmd='my-agent --prompt "$AGENTEVAL_PROMPT_FILE"'
//	go run ./tools/agenteval -mode=agent -agent-provider=auto -skip-if-unconfigured
//	go run ./tools/agenteval -mode=agent -trials 3 -min-pass-rate 0.66 -compare history.jsonl -transcripts-dir transcripts
//	go run ./tools/agenteval history append -history history.jsonl -report report.json -readme README.md
//	go run ./tools/agenteval history check-drop -history history.jsonl -report report.json -out alert.json -markdown-out alert.md
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	if err := runCLI(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func runCLI(args []string) error {
	if len(args) > 0 && args[0] == "history" {
		return runHistoryCLI(args[1:])
	}

	fs := flag.NewFlagSet("agenteval", flag.ContinueOnError)
	var (
		mode               = fs.String("mode", ModeReference, "evaluation mode: reference, command, agent, or editor")
		agentCmd           = fs.String("agent-cmd", "", "shell command executed per task when -mode=command (defaults to $AGENT_EVAL_COMMAND)")
		agentProvider      = fs.String("agent-provider", "", "LLM provider for -mode=agent or -mode=editor: auto, anthropic, or openai (defaults to $AGENT_EVAL_PROVIDER or auto)")
		agentModel         = fs.String("agent-model", "", "model name for -mode=agent, -mode=editor, or -mode=command (defaults to $AGENT_EVAL_MODEL or provider default)")
		agentBaseURL       = fs.String("agent-base-url", "", "API base URL override for -mode=agent or -mode=editor (defaults to $AGENT_EVAL_BASE_URL)")
		agentMaxTurns      = fs.Int("agent-max-turns", 0, "maximum model turns per task in -mode=agent or -mode=editor (0 uses $AGENT_EVAL_MAX_TURNS or 25)")
		agentVersion       = fs.String("agent-version", "", "optional agent CLI version stamp override (defaults to $AGENT_EVAL_AGENT_VERSION or auto-detected)")
		skipIfUnconfigured = fs.Bool("skip-if-unconfigured", false, "write a skipped report and exit 0 when -mode=agent, -mode=editor, or -mode=command lacks credentials or a command")
		tasksDir           = fs.String("tasks-dir", "", "directory containing versioned task YAML files (defaults to tools/agenteval/tasks)")
		taskFilter         = fs.String("task", "", "comma-separated list of task IDs to run (default: all)")
		minScore           = fs.Int("min-score", -1, "override minimum passing score per task (0..100; -1 uses each task's threshold)")
		minPassRate        = fs.Float64("min-pass-rate", -1, "override minimum passing trial rate per task (0..1; -1 uses each task's min_pass_rate or 1.0)")
		outPath            = fs.String("out", "", "optional path to write machine-readable JSON report")
		markdownOut        = fs.String("markdown-out", "", "optional path to write standalone Markdown report")
		transcriptsDir     = fs.String("transcripts-dir", "", "optional directory to write scrubbed failing-trial transcripts")
		summaryPath        = fs.String("summary", "", "optional path to append Markdown summary (defaults to $GITHUB_STEP_SUMMARY when set)")
		timeout            = fs.Duration("timeout", 5*time.Minute, "per-task grading timeout (nsgo check and the MCP verification test)")
		agentTimeout       = fs.Duration("agent-timeout", 15*time.Minute, "per-task agent budget in -mode=command, -mode=agent, or -mode=editor, separate from -timeout")
		trials             = fs.Int("trials", 1, "independent trials per task")
		comparePath        = fs.String("compare", "", "optional previous JSON report or JSONL history file to compare criterion pass states against the last comparable run")
	)
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("agenteval: unexpected positional argument(s): %s", strings.Join(fs.Args(), " "))
	}
	if *minScore < -1 || *minScore > 100 {
		return fmt.Errorf("agenteval: -min-score must be between -1 and 100 (got %d)", *minScore)
	}
	if math.IsNaN(*minPassRate) || math.IsInf(*minPassRate, 0) || (*minPassRate != -1 && (*minPassRate < 0 || *minPassRate > 1)) {
		return fmt.Errorf("agenteval: -min-pass-rate must be -1 or between 0 and 1 (got %v)", *minPassRate)
	}
	if *agentMaxTurns < 0 {
		return fmt.Errorf("agenteval: -agent-max-turns must be non-negative (got %d)", *agentMaxTurns)
	}
	if *timeout < 0 {
		return fmt.Errorf("agenteval: -timeout must be non-negative (got %s)", *timeout)
	}
	if *agentTimeout < 0 {
		return fmt.Errorf("agenteval: -agent-timeout must be non-negative (got %s)", *agentTimeout)
	}
	if *trials < 1 {
		return fmt.Errorf("agenteval: -trials must be at least 1 (got %d)", *trials)
	}

	root, err := findRepoRoot()
	if err != nil {
		return err
	}
	resolvedTasks := *tasksDir
	if resolvedTasks == "" {
		resolvedTasks = filepath.Join(root, "tools", "agenteval", "tasks")
	}

	var filter []string
	if strings.TrimSpace(*taskFilter) != "" {
		filter = strings.Split(*taskFilter, ",")
	}

	var minPassRatePtr *float64
	if *minPassRate >= 0 {
		v := *minPassRate
		minPassRatePtr = &v
	}

	report, err := RunSuite(context.Background(), RunOptions{
		RepoRoot: root,
		TasksDir: resolvedTasks,
		Mode:     *mode,
		AgentCmd: *agentCmd,
		Agent: AgentConfig{
			Provider: *agentProvider,
			Model:    *agentModel,
			BaseURL:  *agentBaseURL,
			MaxTurns: *agentMaxTurns,
		},
		AgentVersion:       *agentVersion,
		SkipIfUnconfigured: *skipIfUnconfigured,
		TaskFilter:         filter,
		MinScoreOverride:   *minScore,
		MinPassRate:        minPassRatePtr,
		Timeout:            *timeout,
		AgentTimeout:       *agentTimeout,
		Trials:             *trials,
	})
	if err != nil {
		return err
	}

	md := report.RenderMarkdown()

	var compareLines []string
	if *comparePath != "" {
		previousReports, err := LoadReports(*comparePath)
		if err != nil {
			return fmt.Errorf("read comparison report: %w", err)
		}
		if previous, ok := FindLastComparable(report, previousReports); ok {
			changes := CompareSuiteReports(report, previous)
			for _, change := range changes {
				compareLines = append(compareLines, fmt.Sprintf("criterion changed: %s/%s %t -> %t", change.TaskID, change.Criterion, change.PreviousPassed, change.CurrentPassed))
			}
			if len(changes) > 0 {
				var cb strings.Builder
				cb.WriteString("\n### Criterion Changes vs. Last Comparable Run\n\n")
				if previous.CommitSHA != "" {
					fmt.Fprintf(&cb, "Baseline commit: `%s`\n\n", shortSHA(previous.CommitSHA))
				}
				cb.WriteString("| Task | Criterion | Previous | Current |\n")
				cb.WriteString("| --- | --- | --- | --- |\n")
				for _, ch := range changes {
					fmt.Fprintf(&cb, "| `%s` | `%s` | %s | %s |\n", ch.TaskID, ch.Criterion, passLabel(ch.PreviousPassed), passLabel(ch.CurrentPassed))
				}
				md += cb.String()
			}
		}
	}

	fmt.Print(md)
	for _, line := range compareLines {
		fmt.Println(line)
	}

	if *outPath != "" {
		if err := report.WriteJSON(*outPath); err != nil {
			return err
		}
	}
	if *markdownOut != "" {
		if err := os.MkdirAll(filepath.Dir(*markdownOut), 0o755); err != nil {
			return fmt.Errorf("create markdown report directory: %w", err)
		}
		if err := os.WriteFile(*markdownOut, []byte(md), 0o644); err != nil {
			return fmt.Errorf("write markdown report %s: %w", *markdownOut, err)
		}
	}
	if *transcriptsDir != "" {
		if _, err := report.WriteFailingTranscripts(*transcriptsDir); err != nil {
			return err
		}
	}

	summary := *summaryPath
	if summary == "" {
		summary = os.Getenv("GITHUB_STEP_SUMMARY")
	}
	if summary != "" {
		if err := appendSummary(summary, md); err != nil {
			return err
		}
	}

	if !report.Passed {
		return fmt.Errorf("agenteval: %d of %d tasks passed (average %.1f/100)", report.PassedTasks, report.TotalTasks, report.AverageScore)
	}
	return nil
}

func runHistoryCLI(args []string) error {
	if len(args) == 0 {
		return errors.New("agenteval history: subcommand required (append, check-drop, or render-readme)")
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "append":
		fs := flag.NewFlagSet("agenteval history append", flag.ContinueOnError)
		historyPath := fs.String("history", "", "path to JSON Lines history file (created if missing)")
		reportPath := fs.String("report", "", "path to SuiteReport JSON file to append")
		readmePath := fs.String("readme", "", "optional path to write updated trend summary README.md")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		if *historyPath == "" || *reportPath == "" {
			return errors.New("agenteval history append: -history and -report are required")
		}
		rep, err := readSingleSuiteReport(*reportPath)
		if err != nil {
			return err
		}
		if err := AppendHistory(*historyPath, rep); err != nil {
			return err
		}
		if *readmePath != "" {
			history, err := LoadReports(*historyPath)
			if err != nil {
				return fmt.Errorf("reload history: %w", err)
			}
			if err := writeTextFile(*readmePath, RenderHistoryREADME(history)); err != nil {
				return err
			}
		}
		return nil

	case "check-drop":
		fs := flag.NewFlagSet("agenteval history check-drop", flag.ContinueOnError)
		historyPath := fs.String("history", "", "path to JSON Lines history file (missing file is treated as empty history)")
		reportPath := fs.String("report", "", "path to current SuiteReport JSON file")
		window := fs.Int("window", DefaultDropWindow, "number of recent comparable runs for the rolling median")
		margin := fs.Float64("margin", DefaultDropMargin, "pass-rate drop margin below the rolling median (0..1)")
		minRuns := fs.Int("min-runs", DefaultDropMinRuns, "minimum prior comparable runs required before alerting")
		repo := fs.String("repo", "", "optional GitHub owner/repo for compare and commit links")
		repoRoot := fs.String("repo-root", "", "optional git repository root to list commits between runs")
		runURL := fs.String("run-url", "", "optional workflow run URL linked in the alert body")
		outPath := fs.String("out", "", "optional path to write DropAlert JSON")
		markdownOut := fs.String("markdown-out", "", "optional path to write alert Markdown body when dropped")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		if *reportPath == "" {
			return errors.New("agenteval history check-drop: -report is required")
		}
		if math.IsNaN(*margin) || math.IsInf(*margin, 0) || *margin <= 0 || *margin > 1 {
			return fmt.Errorf("agenteval history check-drop: -margin must be in (0, 1] (got %v)", *margin)
		}
		rep, err := readSingleSuiteReport(*reportPath)
		if err != nil {
			return err
		}
		var history []SuiteReport
		if *historyPath != "" {
			loaded, loadErr := LoadReports(*historyPath)
			if loadErr != nil && !errors.Is(loadErr, os.ErrNotExist) {
				return fmt.Errorf("read history %s: %w", *historyPath, loadErr)
			}
			history = loaded
		}
		alert := CheckPassRateDrop(rep, history, DropCheckOptions{
			Window:   *window,
			Margin:   *margin,
			MinRuns:  *minRuns,
			Repo:     *repo,
			RepoRoot: *repoRoot,
			RunURL:   *runURL,
		})
		if *outPath != "" {
			if err := alert.WriteJSON(*outPath); err != nil {
				return err
			}
		}
		if *markdownOut != "" {
			if alert.Dropped {
				if err := writeTextFile(*markdownOut, alert.RenderMarkdown()); err != nil {
					return err
				}
			} else {
				_ = os.Remove(*markdownOut)
			}
		}
		if alert.Dropped {
			fmt.Println(alert.RenderMarkdown())
		}
		return nil

	case "render-readme":
		fs := flag.NewFlagSet("agenteval history render-readme", flag.ContinueOnError)
		historyPath := fs.String("history", "", "path to JSON Lines history file")
		outPath := fs.String("out", "", "path to write rendered README.md")
		if err := fs.Parse(rest); err != nil {
			return err
		}
		if *historyPath == "" || *outPath == "" {
			return errors.New("agenteval history render-readme: -history and -out are required")
		}
		history, err := LoadReports(*historyPath)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("read history %s: %w", *historyPath, err)
		}
		return writeTextFile(*outPath, RenderHistoryREADME(history))

	default:
		return fmt.Errorf("agenteval history: unknown subcommand %q (want append, check-drop, or render-readme)", sub)
	}
}

func readSingleSuiteReport(path string) (SuiteReport, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return SuiteReport{}, fmt.Errorf("read report %s: %w", path, err)
	}
	var rep SuiteReport
	if err := json.Unmarshal(data, &rep); err != nil {
		return SuiteReport{}, fmt.Errorf("decode report %s: %w", path, err)
	}
	return rep, nil
}

func writeTextFile(path, content string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create directory for %s: %w", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}
	return nil
}

func appendSummary(path, content string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("open summary %s: %w", path, err)
	}
	defer f.Close()
	if _, err := f.WriteString(content + "\n"); err != nil {
		return fmt.Errorf("write summary %s: %w", path, err)
	}
	return nil
}

func findRepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.work")); err == nil {
			if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
				return dir, nil
			}
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", errors.New("agenteval: could not locate repository root containing go.work and go.mod")
		}
		dir = parent
	}
}
