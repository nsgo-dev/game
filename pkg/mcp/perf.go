package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/game/pkg/tooling/gamedebug"
	"github.com/nsgo-dev/nsgo/automation"
)

// Performance readout tool names registered by Bridge with github.com/nsgo-dev/nsgo/automation.
const (
	// ToolPerfReadout reads startup and live frame timing, draw statistics, allocation/GC telemetry, named monitor latest values, and optional frame history or profiler zones.
	ToolPerfReadout = "game_perf_readout"
	// ToolPerfZones lists named profiler timing zones sorted by recent cost.
	ToolPerfZones = "game_perf_zones"
	// ToolPerfMonitor returns the sampled history and summary statistics for one named runtime monitor.
	ToolPerfMonitor = "game_perf_monitor"
	// ToolPerfReset resets accumulated overlay frame stats, profiler zones, GC monitor history, and named monitor samples.
	ToolPerfReset = "game_perf_reset"
)

// PerfSources reports which telemetry providers contributed to a performance readout.
type PerfSources struct {
	Overlay   bool `json:"overlay"`
	Profiler  bool `json:"profiler"`
	GC        bool `json:"gc"`
	Memory    bool `json:"memory"`
	DrawStats bool `json:"draw_stats"`
	Render3D  bool `json:"render3d"`
	Monitors  bool `json:"monitors"`
	GPUTiming bool `json:"gpu_timing"`
}

// PerfFrameSample is one chronological frame timing entry from the debug overlay's ring buffer.
type PerfFrameSample struct {
	FrameMs  float64 `json:"frame_ms"`
	UpdateMs float64 `json:"update_ms"`
	DrawMs   float64 `json:"draw_ms"`
	GPUMs    float64 `json:"gpu_ms,omitempty"`
	GCHitch  bool    `json:"gc_hitch,omitempty"`
	Cause    string  `json:"cause,omitempty"`
}

// PerfPassTime reports one render pass's measured GPU execution duration in milliseconds.
type PerfPassTime struct {
	Label      string  `json:"label"`
	DurationMs float64 `json:"duration_ms"`
	Frame      uint64  `json:"frame,omitempty"`
}

// PerfZoneInfo summarizes one named timing scope from gamedebug.Profiler.
type PerfZoneInfo struct {
	Name   string  `json:"name"`
	LastMs float64 `json:"last_ms"`
	AvgMs  float64 `json:"avg_ms"`
	MaxMs  float64 `json:"max_ms"`
	Calls  int     `json:"calls"`
}

// PerfRender3DStats is a 3D renderer's per-frame statistics in snake_case JSON form,
// mirroring render3d.RenderStats (including optional GPU pass timings) without
// requiring game/mcp to link game/render3d.
type PerfRender3DStats struct {
	TotalItems       int            `json:"total_items"`
	CulledItems      int            `json:"culled_items"`
	Occluded         int            `json:"occluded"`
	VisibleItems     int            `json:"visible_items"`
	OpaqueDraws      int            `json:"opaque_draws"`
	TransparentDraws int            `json:"transparent_draws"`
	InstancedBatches int            `json:"instanced_batches"`
	TotalDrawCalls   int            `json:"total_draw_calls"`
	Triangles        uint64         `json:"triangles"`
	Vertices         uint64         `json:"vertices"`
	MaterialSwitches int            `json:"material_switches"`
	PipelineSwitches int            `json:"pipeline_switches"`
	TextureBytes     uint64         `json:"texture_bytes"`
	BufferBytes      uint64         `json:"buffer_bytes"`
	GPUMs            float64        `json:"gpu_ms,omitempty"`
	Passes           []PerfPassTime `json:"passes,omitempty"`
}

// PerfMemoryGroup summarizes tracked asset memory for one gamedebug.MemoryTracker group.
type PerfMemoryGroup struct {
	Group      string           `json:"group"`
	TotalBytes int64            `json:"total_bytes"`
	Budget     int64            `json:"budget,omitempty"`
	OverBudget bool             `json:"over_budget,omitempty"`
	Count      int              `json:"count"`
	ByKind     map[string]int64 `json:"by_kind,omitempty"`
}

// PerfMemorySummary summarizes tracked asset memory from a gamedebug.MemoryTracker.
type PerfMemorySummary struct {
	TotalBytes  int64             `json:"total_bytes"`
	TotalBudget int64             `json:"total_budget,omitempty"`
	OverBudget  bool              `json:"over_budget,omitempty"`
	Groups      []PerfMemoryGroup `json:"groups"`
}

// PerfMonitorValue summarizes one named runtime monitor's latest sample in game_perf_readout.
type PerfMonitorValue struct {
	Name        string  `json:"name"`
	Unit        string  `json:"unit,omitempty"`
	Value       float64 `json:"value"`
	SampleCount int     `json:"sample_count"`
}

// PerfMonitorResult is the JSON result of game_perf_monitor.
type PerfMonitorResult struct {
	Name         string    `json:"name"`
	Unit         string    `json:"unit,omitempty"`
	Latest       float64   `json:"latest"`
	Min          float64   `json:"min"`
	Max          float64   `json:"max"`
	Avg          float64   `json:"avg"`
	TotalSamples int       `json:"total_samples"`
	Samples      []float64 `json:"samples"`
}

// PerfReadoutResult is the JSON result of game_perf_readout.
type PerfReadoutResult struct {
	FPS            float64 `json:"fps"`
	FrameMs        float64 `json:"frame_ms"`
	UpdateMs       float64 `json:"update_ms"`
	DrawMs         float64 `json:"draw_ms"`
	GPUMs          float64 `json:"gpu_ms,omitempty"`
	SampleCount    int     `json:"sample_count"`
	LatestFrameMs  float64 `json:"latest_frame_ms"`
	LatestUpdateMs float64 `json:"latest_update_ms"`
	LatestDrawMs   float64 `json:"latest_draw_ms"`
	LatestGPUMs    float64 `json:"latest_gpu_ms,omitempty"`
	MinFrameMs     float64 `json:"min_frame_ms"`
	MaxFrameMs     float64 `json:"max_frame_ms"`
	P50FrameMs     float64 `json:"p50_frame_ms"`
	P95FrameMs     float64 `json:"p95_frame_ms"`
	P99FrameMs     float64 `json:"p99_frame_ms"`

	DrawCalls  int            `json:"draw_calls"`
	Sprites    int            `json:"sprites"`
	Batches    int            `json:"batches"`
	Triangles  uint64         `json:"triangles"`
	Vertices   uint64         `json:"vertices"`
	DrawBreaks map[string]int `json:"draw_breaks,omitempty"`

	AllocsPerFrame      float64 `json:"allocs_per_frame"`
	AllocBytesPerFrame  float64 `json:"alloc_bytes_per_frame"`
	LastFrameAllocs     uint64  `json:"last_frame_allocs"`
	LastFrameAllocBytes uint64  `json:"last_frame_alloc_bytes"`
	HeapBytes           uint64  `json:"heap_bytes"`
	GCCount             uint64  `json:"gc_count"`
	GCLastPauseMs       float64 `json:"gc_last_pause_ms"`
	GCMaxPauseMs        float64 `json:"gc_max_pause_ms"`
	GCRecentHitches     int     `json:"gc_recent_hitches"`

	Render3D    *PerfRender3DStats `json:"render3d,omitempty"`
	AssetMemory *PerfMemorySummary `json:"asset_memory,omitempty"`
	Monitors    []PerfMonitorValue `json:"monitors,omitempty"`
	History     []PerfFrameSample  `json:"history,omitempty"`
	Zones       []PerfZoneInfo     `json:"zones,omitempty"`
	Sources     PerfSources        `json:"sources"`
	Startup     *PerfStartup       `json:"startup,omitempty"`
}

// PerfStartup lists startup milestones in milliseconds. On the web, Origin is "navigation" and timings include Wasm download and compilation from performance.timeOrigin (with GoInitMs marking Go package initialization); on native targets, Origin is "go_init". An unset milestone is omitted.
type PerfStartup struct {
	Origin           string   `json:"origin,omitempty"`
	GoInitMs         *float64 `json:"go_init_ms,omitempty"`
	FirstUpdateMs    *float64 `json:"first_update_ms,omitempty"`
	FirstDrawMs      *float64 `json:"first_draw_ms,omitempty"`
	PlayableMs       *float64 `json:"playable_ms,omitempty"`
	FirstGroupName   string   `json:"first_group_name,omitempty"`
	FirstGroupLoadMs *float64 `json:"first_group_load_ms,omitempty"`
}

// PerfZonesResult is the JSON result of game_perf_zones.
type PerfZonesResult struct {
	Recording      bool           `json:"recording"`
	RecordedFrames int            `json:"recorded_frames"`
	Total          int            `json:"total"`
	Zones          []PerfZoneInfo `json:"zones"`
}

// PerfResetResult is the JSON result of game_perf_reset.
type PerfResetResult struct {
	ResetFrameStats bool `json:"reset_frame_stats"`
	ResetProfiler   bool `json:"reset_profiler"`
	ResetGC         bool `json:"reset_gc"`
	ResetDrawStats  bool `json:"reset_draw_stats"`
	ResetMonitors   bool `json:"reset_monitors"`
}

var (
	schemaPerfReadout = json.RawMessage(`{
		"type": "object",
		"additionalProperties": false,
		"properties": {
			"include_history": {
				"type": "boolean",
				"description": "Include chronological per-frame timing samples from the debug overlay ring buffer (default false)."
			},
			"history_limit": {
				"type": "integer",
				"minimum": 0,
				"description": "Maximum number of most recent frame samples to return when include_history is true (omit or 0 for all retained samples)."
			},
			"include_zones": {
				"type": "boolean",
				"description": "Include per-zone timing summaries from the debug profiler if configured (default false)."
			},
			"zones_limit": {
				"type": "integer",
				"minimum": 0,
				"description": "Maximum number of top timing zones to return when include_zones is true (omit or 0 for all zones)."
			}
		}
	}`)

	schemaPerfZones = json.RawMessage(`{
		"type": "object",
		"additionalProperties": false,
		"properties": {
			"limit": {
				"type": "integer",
				"minimum": 0,
				"description": "Maximum number of top zones to return, sorted by recent frame cost (omit or 0 for all zones)."
			}
		}
	}`)

	schemaPerfMonitor = json.RawMessage(`{
		"type": "object",
		"additionalProperties": false,
		"required": ["name"],
		"properties": {
			"name": {
				"type": "string",
				"description": "Registered monitor name (for example \"entities/alive\" or \"game/enemies_alive\")."
			},
			"limit": {
				"type": "integer",
				"minimum": 0,
				"description": "Maximum number of most recent samples to return chronologically (omit or 0 for all retained samples)."
			}
		}
	}`)

	schemaPerfReset = json.RawMessage(`{
		"type": "object",
		"additionalProperties": false,
		"properties": {}
	}`)
)

func (b *Bridge) perfTools() []automation.Tool {
	return []automation.Tool{
		{
			Name:        ToolPerfReadout,
			Description: "Read live performance metrics matching the debug overlay: FPS, frame/update/draw durations and percentiles, draw statistics, allocations per frame, heap/GC counters, asset memory, latest named monitor values, and optional frame history or profiler zones.",
			InputSchema: schemaPerfReadout,
			Handler:     b.handlePerfReadout,
		},
		{
			Name:        ToolPerfZones,
			Description: "List named profiler timing zones sorted by recent per-frame cost (last, rolling average, peak milliseconds and call count).",
			InputSchema: schemaPerfZones,
			Handler:     b.handlePerfZones,
		},
		{
			Name:        ToolPerfMonitor,
			Description: "Read the chronological sample history and summary statistics (latest, min, max, avg) for one named runtime monitor registered on gamedebug.Monitors.",
			InputSchema: schemaPerfMonitor,
			Handler:     b.handlePerfMonitor,
		},
		{
			Name:        ToolPerfReset,
			Description: "Reset accumulated debug overlay frame timings, pushed draw statistics, profiler zone timings, GC monitor history, and named monitor samples. An active profiler trace recording keeps running.",
			InputSchema: schemaPerfReset,
			Handler:     b.handlePerfReset,
		},
	}
}

func (b *Bridge) activeProfiler() *gamedebug.Profiler {
	if b == nil {
		return nil
	}
	if b.cfg.Profiler != nil {
		return b.cfg.Profiler
	}
	if b.cfg.Overlay != nil {
		return b.cfg.Overlay.Profiler()
	}
	return nil
}

func (b *Bridge) activeGC() *gamedebug.GCMonitor {
	if b == nil {
		return nil
	}
	if b.cfg.GC != nil {
		return b.cfg.GC
	}
	if b.cfg.Overlay != nil {
		return b.cfg.Overlay.GC()
	}
	return nil
}

func (b *Bridge) activeMemory() *gamedebug.MemoryTracker {
	if b == nil {
		return nil
	}
	if b.cfg.Memory != nil {
		return b.cfg.Memory
	}
	if b.cfg.Overlay != nil {
		return b.cfg.Overlay.Memory()
	}
	return nil
}

func (b *Bridge) activeMonitors() *gamedebug.Monitors {
	if b == nil {
		return nil
	}
	if b.cfg.Monitors != nil {
		return b.cfg.Monitors
	}
	if b.cfg.Overlay != nil {
		return b.cfg.Overlay.Monitors()
	}
	return nil
}

func (b *Bridge) hasMonitorsSource() bool {
	m := b.activeMonitors()
	if m == nil {
		return false
	}
	return b.cfg.Monitors != nil || m.Len() > 0
}

func (b *Bridge) activeDrawCounter() *gamedebug.DrawCounter {
	if b == nil {
		return nil
	}
	if b.cfg.DrawCounter != nil {
		return b.cfg.DrawCounter
	}
	if b.cfg.Overlay != nil {
		return b.cfg.Overlay.DrawCounter()
	}
	return nil
}
func (b *Bridge) hasPerfSource() bool {
	if b == nil {
		return false
	}
	return b.cfg.Overlay != nil ||
		b.cfg.Profiler != nil ||
		b.cfg.GC != nil ||
		b.cfg.Memory != nil ||
		b.cfg.Monitors != nil ||
		b.cfg.DrawStatsFunc != nil ||
		b.cfg.DrawCounter != nil ||
		b.cfg.RenderStatsFunc != nil
}

type perfReadoutArgs struct {
	IncludeHistory bool `json:"include_history"`
	HistoryLimit   int  `json:"history_limit"`
	IncludeZones   bool `json:"include_zones"`
	ZonesLimit     int  `json:"zones_limit"`
}

func (b *Bridge) handlePerfReadout(_ context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeArgs[perfReadoutArgs](raw)
	if err != nil {
		return nil, err
	}
	if args.HistoryLimit < 0 {
		return nil, fmt.Errorf("mcp: history_limit must be >= 0 (got %d)", args.HistoryLimit)
	}
	if args.ZonesLimit < 0 {
		return nil, fmt.Errorf("mcp: zones_limit must be >= 0 (got %d)", args.ZonesLimit)
	}
	if !b.hasPerfSource() {
		return nil, errors.New("mcp: no performance telemetry configured")
	}

	res := PerfReadoutResult{Startup: perfStartup()}
	var hasOverlayGPU bool

	if ov := b.cfg.Overlay; ov != nil {
		res.Sources.Overlay = true
		stats := ov.Stats()
		if stats != nil {
			n := stats.Len()
			res.SampleCount = n
			res.FPS = stats.FPS()
			avg := stats.Average()
			res.FrameMs = durationMs(avg.Total)
			res.UpdateMs = durationMs(avg.Update)
			res.DrawMs = durationMs(avg.Draw)
			if avg.HasGPU {
				res.GPUMs = durationMs(avg.GPU)
				hasOverlayGPU = true
			}

			latest := stats.Latest()
			res.LatestFrameMs = durationMs(latest.Total)
			res.LatestUpdateMs = durationMs(latest.Update)
			res.LatestDrawMs = durationMs(latest.Draw)
			if latest.HasGPU {
				res.LatestGPUMs = durationMs(latest.GPU)
				hasOverlayGPU = true
			}

			if n > 0 {
				samples := stats.Samples(make([]gamedebug.FrameSample, 0, n))
				totals := make([]time.Duration, len(samples))
				for i, s := range samples {
					totals[i] = s.Total
					if s.HasGPU {
						hasOverlayGPU = true
					}
				}
				slices.Sort(totals)
				res.MinFrameMs = durationMs(totals[0])
				res.MaxFrameMs = durationMs(totals[len(totals)-1])
				res.P50FrameMs = durationMs(percentileDuration(totals, 50))
				res.P95FrameMs = durationMs(percentileDuration(totals, 95))
				res.P99FrameMs = durationMs(percentileDuration(totals, 99))

				if args.IncludeHistory {
					start := 0
					if args.HistoryLimit > 0 && args.HistoryLimit < len(samples) {
						start = len(samples) - args.HistoryLimit
					}
					hist := make([]PerfFrameSample, 0, len(samples)-start)
					for _, s := range samples[start:] {
						var gpuMs float64
						if s.HasGPU {
							gpuMs = durationMs(s.GPU)
						}
						hist = append(hist, PerfFrameSample{
							FrameMs:  durationMs(s.Total),
							UpdateMs: durationMs(s.Update),
							DrawMs:   durationMs(s.Draw),
							GPUMs:    gpuMs,
							GCHitch:  s.GCHitch,
							Cause:    s.Cause,
						})
					}
					res.History = hist
				}
			}
		}
	}

	if b.cfg.DrawStatsFunc != nil {
		ds := b.cfg.DrawStatsFunc()
		res.Sources.DrawStats = true
		res.DrawCalls = ds.DrawCalls
		res.Sprites = ds.Sprites
		res.Batches = ds.Batches
		res.Triangles = ds.Triangles
		res.Vertices = ds.Vertices
	} else if b.cfg.DrawCounter != nil {
		dc := b.cfg.DrawCounter
		res.Sources.DrawStats = true
		res.DrawCalls = dc.DrawCalls()
		res.Sprites = dc.Sprites()
		res.Batches = dc.Batches()
	} else if b.cfg.Overlay != nil && b.cfg.Overlay.HasDrawStats() {
		ds := b.cfg.Overlay.DrawStats()
		res.Sources.DrawStats = true
		res.DrawCalls = ds.DrawCalls
		res.Sprites = ds.Sprites
		res.Batches = ds.Batches
		res.Triangles = ds.Triangles
		res.Vertices = ds.Vertices
	}
	if dc := b.activeDrawCounter(); dc != nil && len(dc.Reasons) > 0 {
		for reason, count := range dc.Reasons {
			if count <= 0 {
				continue
			}
			if res.DrawBreaks == nil {
				res.DrawBreaks = make(map[string]int, len(dc.Reasons))
			}
			res.DrawBreaks[reason] = count
		}
	}

	if b.cfg.RenderStatsFunc != nil {
		rs := b.cfg.RenderStatsFunc()
		rs.GPUMs = sanitizeJSONFloat(rs.GPUMs)
		if rs.GPUMs < 0 {
			rs.GPUMs = 0
		}
		if len(rs.Passes) > 0 {
			passes := make([]PerfPassTime, len(rs.Passes))
			var sumMs float64
			for i, pt := range rs.Passes {
				d := sanitizeJSONFloat(pt.DurationMs)
				if d < 0 {
					d = 0
				}
				passes[i] = PerfPassTime{
					Label:      pt.Label,
					DurationMs: d,
					Frame:      pt.Frame,
				}
				sumMs += d
			}
			rs.Passes = passes
			if rs.GPUMs == 0 && sumMs > 0 {
				rs.GPUMs = sumMs
			}
		}
		res.Sources.Render3D = true
		res.Render3D = &rs
		if !res.Sources.DrawStats {
			res.DrawCalls = rs.TotalDrawCalls
			res.Batches = rs.InstancedBatches
			res.Triangles = rs.Triangles
			res.Vertices = rs.Vertices
		}
		if res.GPUMs == 0 && rs.GPUMs > 0 {
			res.GPUMs = rs.GPUMs
		}
		if res.LatestGPUMs == 0 && rs.GPUMs > 0 {
			res.LatestGPUMs = rs.GPUMs
		}
	}

	if b.cfg.GPUTimingSupported != nil {
		res.Sources.GPUTiming = b.cfg.GPUTimingSupported()
	} else if hasOverlayGPU || (res.Render3D != nil && (res.Render3D.GPUMs > 0 || len(res.Render3D.Passes) > 0)) {
		res.Sources.GPUTiming = true
	}

	if gc := b.activeGC(); gc != nil {
		res.Sources.GC = true
		res.AllocsPerFrame = gc.AllocsPerFrame()
		res.AllocBytesPerFrame = gc.AllocBytesPerFrame()
		latestGC := gc.Latest()
		res.LastFrameAllocs = latestGC.AllocsDelta
		res.LastFrameAllocBytes = latestGC.AllocBytesDelta
		res.HeapBytes = gc.HeapObjectsBytes()
		res.GCCount = gc.TotalCycles()
		res.GCLastPauseMs = durationMs(gc.LastPause())
		res.GCMaxPauseMs = durationMs(gc.MaxPause())
		res.GCRecentHitches = gc.RecentHitches()
	}

	if mem := b.activeMemory(); mem != nil {
		res.Sources.Memory = true
		res.AssetMemory = memorySummaryFrom(mem)
	}

	if p := b.activeProfiler(); p != nil {
		res.Sources.Profiler = true
		if args.IncludeZones {
			res.Zones, _ = collectZones(p, args.ZonesLimit)
		}
	}

	if b.hasMonitorsSource() {
		res.Sources.Monitors = true
		series := b.activeMonitors().Series()
		if len(series) > 0 {
			monitors := make([]PerfMonitorValue, 0, len(series))
			for _, s := range series {
				monitors = append(monitors, PerfMonitorValue{
					Name:        s.Name,
					Unit:        s.Unit,
					Value:       sanitizeJSONFloat(s.Latest),
					SampleCount: len(s.Samples),
				})
			}
			res.Monitors = monitors
		}
	}

	return res, nil
}

func perfStartup() *PerfStartup {
	timing := gamedebug.StartupTimings()
	if !timing.HasMarks() {
		return nil
	}
	ms := func(mark gamedebug.StartupMark) *float64 {
		if !mark.Recorded {
			return nil
		}
		value := durationMs(mark.Elapsed)
		return &value
	}
	origin := "go_init"
	if timing.GoInit.Recorded {
		origin = "navigation"
	}
	return &PerfStartup{
		Origin:           origin,
		GoInitMs:         ms(timing.GoInit),
		FirstUpdateMs:    ms(timing.FirstUpdate),
		FirstDrawMs:      ms(timing.FirstDraw),
		PlayableMs:       ms(timing.Playable),
		FirstGroupName:   timing.FirstGroupName,
		FirstGroupLoadMs: ms(timing.FirstGroup),
	}
}

type perfZonesArgs struct {
	Limit int `json:"limit"`
}

func (b *Bridge) handlePerfZones(_ context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeArgs[perfZonesArgs](raw)
	if err != nil {
		return nil, err
	}
	if args.Limit < 0 {
		return nil, fmt.Errorf("mcp: limit must be >= 0 (got %d)", args.Limit)
	}
	p := b.activeProfiler()
	if p == nil {
		return nil, errors.New("mcp: no profiler configured")
	}
	zones, total := collectZones(p, args.Limit)
	return PerfZonesResult{
		Recording:      p.Recording(),
		RecordedFrames: p.RecordedFrames(),
		Total:          total,
		Zones:          zones,
	}, nil
}

type perfMonitorArgs struct {
	Name  string `json:"name"`
	Limit int    `json:"limit"`
}

func (b *Bridge) handlePerfMonitor(_ context.Context, raw json.RawMessage) (any, error) {
	args, err := decodeArgs[perfMonitorArgs](raw)
	if err != nil {
		return nil, err
	}
	name := strings.TrimSpace(args.Name)
	if name == "" {
		return nil, errors.New("mcp: monitor name is required")
	}
	if args.Limit < 0 {
		return nil, fmt.Errorf("mcp: limit must be >= 0 (got %d)", args.Limit)
	}
	if !b.hasMonitorsSource() {
		return nil, errors.New("mcp: no monitors configured")
	}
	s, ok := b.activeMonitors().Get(name)
	if !ok {
		return nil, fmt.Errorf("mcp: monitor %q not found", name)
	}
	total := len(s.Samples)
	samples := s.Samples
	if args.Limit > 0 && args.Limit < len(samples) {
		samples = samples[len(samples)-args.Limit:]
	}
	outSamples := make([]float64, len(samples))
	var minV, maxV, sum float64
	for i, v := range samples {
		v = sanitizeJSONFloat(v)
		outSamples[i] = v
		if i == 0 || v < minV {
			minV = v
		}
		if i == 0 || v > maxV {
			maxV = v
		}
		sum += v
	}
	avgV := 0.0
	if len(outSamples) > 0 {
		avgV = sanitizeJSONFloat(sum / float64(len(outSamples)))
	}
	return PerfMonitorResult{
		Name:         s.Name,
		Unit:         s.Unit,
		Latest:       sanitizeJSONFloat(s.Latest),
		Min:          minV,
		Max:          maxV,
		Avg:          avgV,
		TotalSamples: total,
		Samples:      outSamples,
	}, nil
}

func (b *Bridge) handlePerfReset(_ context.Context, raw json.RawMessage) (any, error) {
	if _, err := decodeArgs[struct{}](raw); err != nil {
		return nil, err
	}
	if !b.hasPerfSource() {
		return nil, errors.New("mcp: no performance telemetry configured")
	}

	var res PerfResetResult
	if ov := b.cfg.Overlay; ov != nil {
		hadDraw := ov.HasDrawStats()
		hadCounter := ov.DrawCounter() != nil
		ov.ResetStats()
		res.ResetFrameStats = true
		if hadCounter || (hadDraw && !ov.HasDrawStats()) {
			res.ResetDrawStats = true
		}
	}
	if b.cfg.DrawCounter != nil {
		b.cfg.DrawCounter.Reset()
		res.ResetDrawStats = true
	}
	if p := b.activeProfiler(); p != nil {
		p.Reset()
		res.ResetProfiler = true
	}
	if gc := b.activeGC(); gc != nil {
		gc.Reset()
		res.ResetGC = true
	}
	if b.hasMonitorsSource() {
		b.activeMonitors().Reset()
		res.ResetMonitors = true
	}
	return res, nil
}

func collectZones(p *gamedebug.Profiler, limit int) ([]PerfZoneInfo, int) {
	all := p.TopScopes(0)
	total := len(all)
	if limit > 0 && len(all) > limit {
		all = all[:limit]
	}
	zones := make([]PerfZoneInfo, 0, len(all))
	for _, sc := range all {
		zones = append(zones, PerfZoneInfo{
			Name:   sc.Name,
			LastMs: durationMs(sc.Total),
			AvgMs:  durationMs(sc.Avg),
			MaxMs:  durationMs(sc.Max),
			Calls:  sc.Calls,
		})
	}
	return zones, total
}

func memorySummaryFrom(mem *gamedebug.MemoryTracker) *PerfMemorySummary {
	total := mem.TotalBytes()
	budget := mem.TotalBudget()
	rawGroups := mem.Groups()
	groups := make([]PerfMemoryGroup, 0, len(rawGroups))
	for _, g := range rawGroups {
		var byKind map[string]int64
		if len(g.ByKind) > 0 {
			byKind = make(map[string]int64, len(g.ByKind))
			for kind, bytes := range g.ByKind {
				byKind[kind.String()] = bytes
			}
		}
		groups = append(groups, PerfMemoryGroup{
			Group:      g.Group,
			TotalBytes: g.TotalBytes,
			Budget:     g.Budget,
			OverBudget: g.OverBudget,
			Count:      g.Count,
			ByKind:     byKind,
		})
	}
	return &PerfMemorySummary{
		TotalBytes:  total,
		TotalBudget: budget,
		OverBudget:  budget > 0 && total > budget,
		Groups:      groups,
	}
}

func sanitizeJSONFloat(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return v
}

func durationMs(d time.Duration) float64 {
	return float64(d) / float64(time.Millisecond)
}

func percentileDuration(sorted []time.Duration, pct int) time.Duration {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	idx := (pct*(n-1) + 99) / 100
	if idx < 0 {
		idx = 0
	}
	if idx >= n {
		idx = n - 1
	}
	return sorted[idx]
}
