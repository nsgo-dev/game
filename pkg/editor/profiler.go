package editor

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"time"

	sdkmcp "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/nsgo-dev/game/pkg/editor/internal/profiler"
	"github.com/nsgo-dev/game/pkg/editor/theme"
	"github.com/nsgo-dev/game/pkg/mcp"
	"github.com/nsgo-dev/nsgo/core"
)

var (
	// ErrProfilerNotConnected is returned by PollProfiler when no running game profiler client is connected.
	ErrProfilerNotConnected = profiler.ErrNotConnected
	// ErrNoProfilerFrames is returned by ExportProfilerTrace when no frames have been recorded yet.
	ErrNoProfilerFrames = profiler.ErrNoFrames
	// ErrProfilerProfileInProgress is returned when a second CPU profile is requested while one is already running.
	ErrProfilerProfileInProgress = profiler.ErrProfileInProgress
	// ErrNoProfilerProfileFile is returned by OpenProfilerInPprof when no saved .pprof profile file is available.
	ErrNoProfilerProfileFile = profiler.ErrNoProfileFile
)

type (
	// ProfilerMetric selects which time-series chart is shown in the full Profiler panel.
	ProfilerMetric = profiler.Metric
	// ProfilerProfileSortColumn selects which column orders the sampled CPU/heap function table.
	ProfilerProfileSortColumn = profiler.ProfileSortColumn
	// ProfilerClient invokes a running game's MCP performance tools (game_perf_readout, game_perf_zones, game_perf_reset, game_profile_cpu, game_profile_heap). Implementations must be safe to Close more than once.
	ProfilerClient = profiler.Client
	// ProfilerFrame is one chronological sample recorded by the editor's profiler from game_perf_readout and game_perf_zones.
	ProfilerFrame = profiler.Frame
	// ProfilerSpike describes the most prominent frame-time spike in the 60 s strip window.
	ProfilerSpike = profiler.Spike
	// ProfilerMonitorSeries is one named runtime monitor's recorded history and selection state in the editor's profiler.
	ProfilerMonitorSeries = profiler.MonitorSeries
	// ProfilerGPUPass summarizes one render pass's GPU execution time (last, rolling avg, peak) in the editor's profiler.
	ProfilerGPUPass = profiler.GPUPassSummary
	// ProfilerSnapshot is an immutable snapshot of the editor's profiler state for UI rendering and tests.
	ProfilerSnapshot = profiler.Snapshot
)

const (
	// ProfilerMetricFrame charts total frame, update, and draw times in milliseconds.
	ProfilerMetricFrame = profiler.MetricFrame
	// ProfilerMetricFPS charts frames per second over time.
	ProfilerMetricFPS = profiler.MetricFPS
	// ProfilerMetricAllocsGC charts allocations per frame, live heap bytes, and GC hitches over time.
	ProfilerMetricAllocsGC = profiler.MetricAllocsGC
	// ProfilerMetricMemory charts tracked asset memory against budgets over time.
	ProfilerMetricMemory = profiler.MetricMemory
	// ProfilerMetricMonitors charts selected named runtime monitors with their units over time.
	ProfilerMetricMonitors = profiler.MetricMonitors
	// ProfilerMetricProfiles displays the sampled CPU or heap function table and pprof actions.
	ProfilerMetricProfiles = profiler.MetricProfiles
	// ProfilerMetricGPU charts per-pass stacked GPU execution times and lists the per-pass table.
	ProfilerMetricGPU = profiler.MetricGPU

	// ProfilerSortFlat orders sampled functions by self/flat time or bytes.
	ProfilerSortFlat = profiler.ProfileSortFlat
	// ProfilerSortCum orders sampled functions by cumulative time or bytes.
	ProfilerSortCum = profiler.ProfileSortCum
	// ProfilerSortFunction orders sampled functions alphabetically by function name.
	ProfilerSortFunction = profiler.ProfileSortFunction
)

// ConnectProfilerMCP connects to a running game's MCP server over transport using the official MCP Go SDK.
// Use it with &sdkmcp.CommandTransport{Command: ...}, &sdkmcp.IOTransport{...}, or sdkmcp.NewInMemoryTransports().
func ConnectProfilerMCP(ctx context.Context, transport sdkmcp.Transport) (ProfilerClient, error) {
	return profiler.ConnectMCP(ctx, transport)
}

// ConnectProfilerCommand connects to the running game in dir by launching `go tool nsgo mcp` (or custom args when provided) over an MCP stdio CommandTransport.
func ConnectProfilerCommand(ctx context.Context, dir string, args ...string) (ProfilerClient, error) {
	return profiler.ConnectCommand(ctx, dir, args...)
}

// ConnectProfilerScope returns a ProfilerClient that calls game_perf_* tools registered on cx via github.com/nsgo-dev/nsgo/automation.
// Call PollProfiler on cx's graph goroutine when invoking manually; background polling dispatches automatically onto cx.
func ConnectProfilerScope(cx *core.Scope) ProfilerClient {
	return profiler.ConnectScope(cx)
}

// NewBridgeProfilerClient returns a ProfilerClient backed directly by b's tool handlers without registering tools on a core.Scope.
func NewBridgeProfilerClient(b *mcp.Bridge) ProfilerClient {
	return profiler.NewBridgeClient(b)
}

// ProfilerStripView renders the Play-mode "FRAME TIME · LAST 60 S" strip directly below the game view while Play mode is active or a running game is connected to the profiler, matching design/editor/PlayMode.dc.html. Pressing the strip's Profiler button opens the full Profiler panel.
func ProfilerStripView(cx *core.Scope, ed *Editor, rev *core.Signal[uint64]) core.Node {
	return profiler.StripView(cx, ed.profiler, rev)
}

// ProfilerPanelView renders the full docked Profiler panel below the viewport when Editor.ProfilerOpen reports true.
// It charts frame, update and draw time, FPS, allocations per frame, GC and asset memory over time, lists profiler zones from game_perf_zones sorted by cost, and provides Reset (game_perf_reset) and Chrome/Perfetto trace export through gamedebug.Profiler.WriteChromeTrace.
func ProfilerPanelView(cx *core.Scope, ed *Editor, rev *core.Signal[uint64]) core.Node {
	return profiler.PanelView(cx, ed.profiler, rev)
}

// newProfilerHost returns the callbacks the profiler reads the editor through.
func (e *Editor) newProfilerHost() profiler.Host {
	return profiler.Host{
		Notify:            e.notify,
		Report:            e.report,
		ReportStatusError: e.reportStatusError,
		SetStatus:         func(status string) { e.Status = status },
		Playing:           e.Playing,
		MarkFrames: func() []int {
			marks := e.PlayMarks()
			frames := make([]int, len(marks))
			for i, m := range marks {
				frames[i] = m.Frame
			}
			return frames
		},
		CurrentPlayFrameAndRate: e.currentPlayFrameAndRate,
		ReplayWindowSeconds:     rollingReplayWindowSeconds,
		ProjectName: func() string {
			if e.Project == nil {
				return ""
			}
			return e.Project.Name
		},
		Palette:           func(cx *core.Scope) theme.Palette { return e.Palette(cx) },
		T:                 e.T,
		DockedStyle:       dockedStyle,
		OnExportTrace:     func() func(data []byte) error { return e.OnExportProfilerTrace },
		OpenSourceFile:    e.openProfilerSourceFile,
		OnOpenPprof:       func() func(profilePath string) error { return e.OnOpenProfilerPprof },
		CPUProfileSeconds: func() float64 { return e.ProfilerCPUSeconds },
		PollInterval:      func() time.Duration { return e.ProfilerPollInterval },
	}
}

func (e *Editor) openProfilerSourceFile(file string, line int) error {
	clean := strings.TrimSpace(file)
	if filepath.IsAbs(clean) {
		if root := e.codeReviewProjectRoot(); root != "" {
			if rel, ok := profilerRelativeToRoot(root, clean); ok {
				clean = rel
			}
		}
	}
	return e.OpenCodeReviewInExternalEditor(filepath.ToSlash(clean), line)
}

func profilerRelativeToRoot(root, target string) (string, bool) {
	if rel, err := filepath.Rel(root, target); err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
		return rel, true
	}
	rootEval, rErr := filepath.EvalSymlinks(root)
	targetEval, tErr := filepath.EvalSymlinks(target)
	if rErr == nil && tErr == nil {
		if rel, err := filepath.Rel(rootEval, targetEval); err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel) {
			return rel, true
		}
	}
	return "", false
}

// prof returns the editor's profiler, nil for a nil editor or one not made by New, which the profiler treats as disconnected.
func (e *Editor) prof() *profiler.State {
	if e == nil {
		return nil
	}
	return e.profiler
}

// ProfilerOpen reports whether the full Profiler panel is currently visible below the viewport.
func (e *Editor) ProfilerOpen() bool { return e.prof().Open() }

// SetProfilerOpen opens or closes the full Profiler panel below the viewport.
func (e *Editor) SetProfilerOpen(open bool) { e.prof().SetOpen(open) }

// ProfilerConnected reports whether the editor's profiler is currently connected to a running game (remote MCP client or active Play-in-editor session).
func (e *Editor) ProfilerConnected() bool { return e.prof().Connected() }

// ProfilerMetric returns the currently active chart metric in the full Profiler panel.
func (e *Editor) ProfilerMetric() ProfilerMetric { return e.prof().Metric() }

// SetProfilerMetric selects the active time-series chart in the full Profiler panel.
func (e *Editor) SetProfilerMetric(metric ProfilerMetric) { e.prof().SetMetric(metric) }

// ProfilerMonitorSearch returns the current search query filtering the Profiler panel's Monitors tab.
func (e *Editor) ProfilerMonitorSearch() string { return e.prof().MonitorSearch() }

// SetProfilerMonitorSearch sets the search query filtering the Profiler panel's Monitors tab.
func (e *Editor) SetProfilerMonitorSearch(query string) { e.prof().SetMonitorSearch(query) }

// ProfilerMonitorSelected reports whether the named monitor is currently ticked for charting.
func (e *Editor) ProfilerMonitorSelected(name string) bool { return e.prof().MonitorSelected(name) }

// SetProfilerMonitorSelected explicitly ticks or unticks the named monitor on the Monitors chart.
func (e *Editor) SetProfilerMonitorSelected(name string, selected bool) {
	e.prof().SetMonitorSelected(name, selected)
}

// ToggleProfilerMonitor flips whether the named monitor is ticked on the Monitors chart.
func (e *Editor) ToggleProfilerMonitor(name string) { e.prof().ToggleMonitor(name) }

// ConnectProfiler connects the editor's profiler to client, polling game_perf_readout and game_perf_zones while connected.
// Any previously connected profiler client is closed first. Passing nil disconnects the profiler.
func (e *Editor) ConnectProfiler(client ProfilerClient) { e.prof().Connect(client) }

// DisconnectProfiler stops live polling and closes the connected profiler client, preserving recorded frames so the user can inspect or export them.
func (e *Editor) DisconnectProfiler() error { return e.prof().Disconnect() }

// PollProfiler queries game_perf_readout (including frame history) and game_perf_zones from the connected game, updates the recorded frame history and zone table, and refreshes the UI.
func (e *Editor) PollProfiler(ctx context.Context) error { return e.prof().Poll(ctx) }

// ResetProfiler resets accumulated performance counters in the connected game via game_perf_reset (when connected) and clears the editor's recorded profiler timeline and zone table.
func (e *Editor) ResetProfiler(ctx context.Context) error { return e.prof().Reset(ctx) }

// ProfilerSnapshot returns an immutable snapshot of the editor's current profiler readout, recorded frames, sorted zones, and highlighted spike. It is safe to call from any goroutine.
func (e *Editor) ProfilerSnapshot() ProfilerSnapshot { return e.prof().Snapshot() }

// ExportProfilerTrace exports all recorded frames (and their zones) as Chrome/Perfetto Trace Event Format JSON through gamedebug.Profiler.WriteChromeTrace.
func (e *Editor) ExportProfilerTrace(w io.Writer) error { return e.prof().ExportTrace(w) }

// ExportProfilerTraceFile writes the recorded profiler frames as Chrome/Perfetto Trace Event Format JSON to path.
func (e *Editor) ExportProfilerTraceFile(path string) error { return e.prof().ExportTraceFile(path) }

// RecordProfilerCPU invokes game_profile_cpu on the connected game for seconds (default 5 when <= 0), stores the summary, and switches the Profiler panel to the Profiles tab.
func (e *Editor) RecordProfilerCPU(ctx context.Context, seconds float64) (*mcp.ProfileResult, error) {
	return e.prof().RecordCPUProfile(ctx, seconds)
}

// CaptureProfilerHeap invokes game_profile_heap on the connected game, stores the summary, and switches the Profiler panel to the Profiles tab.
func (e *Editor) CaptureProfilerHeap(ctx context.Context) (*mcp.ProfileResult, error) {
	return e.prof().CaptureHeapProfile(ctx)
}

// SetProfilerProfileSort sets the sort column and direction of the sampled function table.
func (e *Editor) SetProfilerProfileSort(col ProfilerProfileSortColumn, desc bool) {
	e.prof().SetProfileSort(col, desc)
}

// ToggleProfilerProfileSort toggles the active sort column of the sampled function table.
func (e *Editor) ToggleProfilerProfileSort(col ProfilerProfileSortColumn) {
	e.prof().ToggleProfileSort(col)
}

// OpenProfilerFunction opens entry's source file and line in the author's external editor via OpenCodeReviewInExternalEditor.
func (e *Editor) OpenProfilerFunction(entry mcp.ProfileFunctionResult) error {
	return e.prof().OpenProfileFunction(entry)
}

// OpenProfilerInPprof launches `go tool pprof -http` on the latest saved profile file on desktop (or calls OnOpenProfilerPprof when set).
func (e *Editor) OpenProfilerInPprof() error {
	return e.prof().OpenProfileInPprof()
}
