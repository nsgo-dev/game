//go:build !release

package gamedebug

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"io"
	"runtime"
	"runtime/pprof"
	"slices"

	pprofprofile "github.com/google/pprof/profile"
)

// ProfileHeap runs a garbage collection and returns the current heap profile in pprof format.
func ProfileHeap() ([]byte, error) {
	var b bytes.Buffer
	if err := WriteHeapProfile(&b); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// WriteHeapProfile runs runtime.GC so live in-use counts are up to date, then writes the heap profile (inuse and alloc samples) to w in pprof format.
func WriteHeapProfile(w io.Writer) error {
	if w == nil {
		return errors.New("gamedebug: nil heap profile writer")
	}
	runtime.GC()
	return pprof.WriteHeapProfile(w)
}

// Summarize parses a Go pprof profile (CPU or heap) and returns a deterministic flat/cumulative breakdown by function.
// When top > 0, Entries is capped at top functions; top == 0 returns all functions with non-zero cost.
func Summarize(data []byte, top int) (ProfileSummary, error) {
	if len(data) == 0 {
		return ProfileSummary{}, errors.New("gamedebug: empty profile data")
	}
	if top < 0 {
		return ProfileSummary{}, fmt.Errorf("gamedebug: invalid top %d (must be >= 0)", top)
	}
	p, err := pprofprofile.ParseData(data)
	if err != nil {
		return ProfileSummary{}, fmt.Errorf("gamedebug: parse pprof profile: %w", err)
	}
	return summarizePprof(p, top), nil
}

func summarizePprof(p *pprofprofile.Profile, top int) ProfileSummary {
	if p == nil || len(p.SampleType) == 0 {
		return ProfileSummary{Kind: ProfileKindUnknown}
	}

	kind := ProfileKindUnknown
	cpuIdx := -1
	inuseIdx := -1
	allocIdx := -1
	for i, st := range p.SampleType {
		switch st.Type {
		case "cpu":
			cpuIdx = i
			kind = ProfileKindCPU
		case "samples":
			if kind == ProfileKindUnknown {
				kind = ProfileKindCPU
			}
		case "inuse_space":
			inuseIdx = i
			kind = ProfileKindHeap
		case "alloc_space":
			allocIdx = i
			kind = ProfileKindHeap
		case "inuse_objects", "alloc_objects":
			if kind == ProfileKindUnknown {
				kind = ProfileKindHeap
			}
		}
	}

	// Compute totals for each sample index so heap profiles can fall back to alloc_space when inuse_space is zero.
	totals := make([]int64, len(p.SampleType))
	for _, s := range p.Sample {
		for i := 0; i < len(totals) && i < len(s.Value); i++ {
			totals[i] += s.Value[i]
		}
	}

	primaryIdx := len(p.SampleType) - 1
	if p.DefaultSampleType != "" {
		if idx, err := p.SampleIndexByName(p.DefaultSampleType); err == nil && idx >= 0 && idx < len(p.SampleType) {
			primaryIdx = idx
		}
	}
	switch kind {
	case ProfileKindCPU:
		if cpuIdx >= 0 {
			primaryIdx = cpuIdx
		}
	case ProfileKindHeap:
		switch {
		case inuseIdx >= 0 && totals[inuseIdx] > 0:
			primaryIdx = inuseIdx
		case allocIdx >= 0 && totals[allocIdx] > 0:
			primaryIdx = allocIdx
		case inuseIdx >= 0:
			primaryIdx = inuseIdx
		case allocIdx >= 0:
			primaryIdx = allocIdx
		}
	}

	type funcAgg struct {
		name         string
		file         string
		line         int
		bestLineFlat int64
		bestLineCum  int64
		flat         int64
		cum          int64
		inuseFlat    int64
		inuseCum     int64
		allocFlat    int64
		allocCum     int64
	}

	byFunc := make(map[string]*funcAgg, len(p.Function))
	getAgg := func(name, file string, line int, flatAdd, cumAdd int64) *funcAgg {
		agg := byFunc[name]
		if agg == nil {
			agg = &funcAgg{
				name:         name,
				file:         file,
				line:         line,
				bestLineFlat: flatAdd,
				bestLineCum:  cumAdd,
			}
			byFunc[name] = agg
			return agg
		}
		if file != "" && (agg.file == "" ||
			flatAdd > agg.bestLineFlat ||
			(flatAdd == agg.bestLineFlat && cumAdd > agg.bestLineCum) ||
			(agg.line <= 0 && line > 0)) {
			agg.file = file
			agg.line = line
			agg.bestLineFlat = flatAdd
			agg.bestLineCum = cumAdd
		}
		return agg
	}

	sampleVal := func(s *pprofprofile.Sample, idx int) int64 {
		if idx < 0 || idx >= len(s.Value) {
			return 0
		}
		return s.Value[idx]
	}

	frameInfo := func(loc *pprofprofile.Location, ln *pprofprofile.Line) (name, file string, line int) {
		if ln != nil && ln.Function != nil {
			fn := ln.Function
			name = fn.Name
			if name == "" {
				name = fn.SystemName
			}
			file = fn.Filename
			if ln.Line > 0 {
				line = int(ln.Line)
			} else if fn.StartLine > 0 {
				line = int(fn.StartLine)
			}
		}
		if name == "" && loc != nil {
			name = fmt.Sprintf("0x%x", loc.Address)
		}
		return name, file, line
	}

	seen := make(map[string]struct{}, 32)
	for _, s := range p.Sample {
		if len(s.Location) == 0 {
			continue
		}
		vPrimary := sampleVal(s, primaryIdx)
		vInuse := sampleVal(s, inuseIdx)
		vAlloc := sampleVal(s, allocIdx)
		if vPrimary == 0 && vInuse == 0 && vAlloc == 0 {
			continue
		}

		// Leaf frame receives flat credit.
		leafLoc := s.Location[0]
		var leafName, leafFile string
		var leafLine int
		if len(leafLoc.Line) > 0 {
			leafName, leafFile, leafLine = frameInfo(leafLoc, &leafLoc.Line[0])
		} else {
			leafName, leafFile, leafLine = frameInfo(leafLoc, nil)
		}
		if leafName != "" {
			agg := getAgg(leafName, leafFile, leafLine, vPrimary, vPrimary)
			agg.flat += vPrimary
			agg.inuseFlat += vInuse
			agg.allocFlat += vAlloc
		}

		// Every distinct function in the stack receives cumulative credit once per sample.
		clear(seen)
		for _, loc := range s.Location {
			if len(loc.Line) == 0 {
				name, file, line := frameInfo(loc, nil)
				if name == "" {
					continue
				}
				if _, dup := seen[name]; dup {
					continue
				}
				seen[name] = struct{}{}
				agg := getAgg(name, file, line, 0, vPrimary)
				agg.cum += vPrimary
				agg.inuseCum += vInuse
				agg.allocCum += vAlloc
				continue
			}
			for i := range loc.Line {
				name, file, line := frameInfo(loc, &loc.Line[i])
				if name == "" {
					continue
				}
				if _, dup := seen[name]; dup {
					continue
				}
				seen[name] = struct{}{}
				agg := getAgg(name, file, line, 0, vPrimary)
				agg.cum += vPrimary
				agg.inuseCum += vInuse
				agg.allocCum += vAlloc
			}
		}
	}

	totalPrimary := totals[primaryIdx]
	var totalInuse, totalAlloc int64
	if inuseIdx >= 0 {
		totalInuse = totals[inuseIdx]
	}
	if allocIdx >= 0 {
		totalAlloc = totals[allocIdx]
	}

	pct := func(v, total int64) float64 {
		if total <= 0 || v <= 0 {
			return 0
		}
		return float64(v) * 100 / float64(total)
	}

	entries := make([]ProfileEntry, 0, len(byFunc))
	for _, agg := range byFunc {
		if agg.flat == 0 && agg.cum == 0 && agg.inuseFlat == 0 && agg.inuseCum == 0 && agg.allocFlat == 0 && agg.allocCum == 0 {
			continue
		}
		loc := agg.file
		if agg.file != "" && agg.line > 0 {
			loc = fmt.Sprintf("%s:%d", agg.file, agg.line)
		}
		entries = append(entries, ProfileEntry{
			Function:      agg.name,
			File:          agg.file,
			Line:          agg.line,
			Location:      loc,
			Flat:          agg.flat,
			FlatPct:       pct(agg.flat, totalPrimary),
			Cum:           agg.cum,
			CumPct:        pct(agg.cum, totalPrimary),
			InuseBytes:    agg.inuseFlat,
			InusePct:      pct(agg.inuseFlat, totalInuse),
			InuseCumBytes: agg.inuseCum,
			InuseCumPct:   pct(agg.inuseCum, totalInuse),
			AllocBytes:    agg.allocFlat,
			AllocPct:      pct(agg.allocFlat, totalAlloc),
			AllocCumBytes: agg.allocCum,
			AllocCumPct:   pct(agg.allocCum, totalAlloc),
		})
	}

	slices.SortFunc(entries, func(a, b ProfileEntry) int {
		if c := cmp.Compare(b.Flat, a.Flat); c != 0 {
			return c
		}
		if c := cmp.Compare(b.Cum, a.Cum); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Function, b.Function); c != 0 {
			return c
		}
		return cmp.Compare(a.Location, b.Location)
	})

	totalFuncs := len(entries)
	if top > 0 && len(entries) > top {
		entries = entries[:top]
	}

	return ProfileSummary{
		Kind:           kind,
		SampleType:     p.SampleType[primaryIdx].Type,
		Unit:           p.SampleType[primaryIdx].Unit,
		DurationNanos:  p.DurationNanos,
		Total:          totalPrimary,
		TotalInuse:     totalInuse,
		TotalAlloc:     totalAlloc,
		TotalFunctions: totalFuncs,
		Entries:        entries,
	}
}
