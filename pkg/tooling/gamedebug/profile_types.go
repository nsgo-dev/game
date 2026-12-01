package gamedebug

import "errors"

var (
	// ErrCPUProfileActive reports calling StartCPUProfile or ProfileCPU while another CPU profile is already running.
	ErrCPUProfileActive = errors.New("gamedebug: CPU profile is already running")
	// ErrCPUProfileUnsupported reports requesting a CPU profile on a target where runtime CPU sampling is unavailable, such as WebAssembly.
	ErrCPUProfileUnsupported = errors.New("gamedebug: CPU profiling is unavailable in WebAssembly")
)

// ProfileKind identifies the kind of Go pprof profile summarized by ProfileSummary.
type ProfileKind string

const (
	// ProfileKindCPU identifies a sampled CPU profile.
	ProfileKindCPU ProfileKind = "cpu"
	// ProfileKindHeap identifies a heap allocation / in-use memory profile.
	ProfileKindHeap ProfileKind = "heap"
	// ProfileKindUnknown identifies any other valid pprof profile kind.
	ProfileKindUnknown ProfileKind = "unknown"
)

// ProfileEntry summarizes one function's flat and cumulative cost in a pprof CPU or heap profile.
type ProfileEntry struct {
	Function      string  `json:"function"`
	File          string  `json:"file,omitempty"`
	Line          int     `json:"line,omitempty"`
	Location      string  `json:"location,omitempty"`
	Flat          int64   `json:"flat"`
	FlatPct       float64 `json:"flat_pct"`
	Cum           int64   `json:"cum"`
	CumPct        float64 `json:"cum_pct"`
	InuseBytes    int64   `json:"inuse_bytes,omitempty"`
	InusePct      float64 `json:"inuse_pct,omitempty"`
	InuseCumBytes int64   `json:"inuse_cum_bytes,omitempty"`
	InuseCumPct   float64 `json:"inuse_cum_pct,omitempty"`
	AllocBytes    int64   `json:"alloc_bytes,omitempty"`
	AllocPct      float64 `json:"alloc_pct,omitempty"`
	AllocCumBytes int64   `json:"alloc_cum_bytes,omitempty"`
	AllocCumPct   float64 `json:"alloc_cum_pct,omitempty"`
}

// ProfileSummary is a structured function-level summary produced by Summarize from a Go pprof profile.
type ProfileSummary struct {
	Kind           ProfileKind    `json:"kind"`
	SampleType     string         `json:"sample_type,omitempty"`
	Unit           string         `json:"unit,omitempty"`
	DurationNanos  int64          `json:"duration_nanos,omitempty"`
	Total          int64          `json:"total"`
	TotalInuse     int64          `json:"total_inuse_bytes,omitempty"`
	TotalAlloc     int64          `json:"total_alloc_bytes,omitempty"`
	TotalFunctions int            `json:"total_functions"`
	Entries        []ProfileEntry `json:"entries"`
}
