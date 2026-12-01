// Package fuzztest provides shared helpers for loader fuzz targets: seed
// loading from testdata globs, heap allocation bounds against allocation-bomb
// inputs, and canonical YAML parse/encode round-trip checks.
package fuzztest

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

const (
	// DefaultAllocMult is the default per-input-byte allocation multiplier for
	// structured text loaders (YAML, JSON, Yarn).
	DefaultAllocMult uint64 = 256
	// DefaultAllocFloor is the default fixed heap-allocation allowance on top of
	// the per-byte budget, absorbing small fixed buffers and runtime noise while
	// catching unbounded allocation bombs from small inputs.
	DefaultAllocFloor uint64 = 8 << 20
)

// MeasureAlloc returns the cumulative heap bytes allocated while fn runs.
func MeasureAlloc(fn func()) uint64 {
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	fn()
	runtime.ReadMemStats(&after)
	if after.TotalAlloc < before.TotalAlloc {
		return 0
	}
	return after.TotalAlloc - before.TotalAlloc
}

// AllocBound computes uint64(max(inputLen, 0))*mult + floor, saturating at
// math.MaxUint64 instead of overflowing.
func AllocBound(inputLen int, mult, floor uint64) uint64 {
	if inputLen <= 0 || mult == 0 {
		return floor
	}
	n := uint64(inputLen)
	if n > (math.MaxUint64-floor)/mult {
		return math.MaxUint64
	}
	return n*mult + floor
}

// CheckAlloc runs fn and fails tb if the heap bytes allocated during fn exceed
// AllocBound(inputLen, mult, floor).
func CheckAlloc(tb testing.TB, name string, inputLen int, mult, floor uint64, fn func()) {
	tb.Helper()
	grew := MeasureAlloc(fn)
	limit := AllocBound(inputLen, mult, floor)
	if grew > limit {
		tb.Fatalf("%s allocated %d bytes for %d-byte input (limit %d)", name, grew, inputLen, limit)
	}
}

// SeedGlob adds every file matching each glob pattern relative to the package
// directory as a []byte seed to f. It fails f if any pattern is invalid,
// matches no files, or cannot be read.
func SeedGlob(f *testing.F, patterns ...string) {
	f.Helper()
	for _, pattern := range patterns {
		matches, err := filepath.Glob(pattern)
		if err != nil {
			f.Fatalf("fuzztest: glob %q: %v", pattern, err)
		}
		if len(matches) == 0 {
			f.Fatalf("fuzztest: glob %q matched no seed files", pattern)
		}
		for _, path := range matches {
			data, err := os.ReadFile(path)
			if err != nil {
				f.Fatalf("fuzztest: read seed %q: %v", path, err)
			}
			f.Add(data)
		}
	}
}

// RoundTripYAML parses data under an allocation bound and, when parsing
// succeeds, verifies that encode -> parse -> encode succeeds and produces
// byte-identical canonical output.
func RoundTripYAML[T any](
	t *testing.T,
	name string,
	data []byte,
	mult, floor uint64,
	parse func([]byte) (T, error),
	encode func(T) ([]byte, error),
) (T, bool) {
	t.Helper()
	var (
		doc T
		err error
	)
	CheckAlloc(t, name, len(data), mult, floor, func() {
		doc, err = parse(data)
	})
	if err != nil {
		var zero T
		return zero, false
	}

	first, err := encode(doc)
	if err != nil {
		t.Fatalf("%s: encode parsed document failed: %v", name, err)
	}
	again, err := parse(first)
	if err != nil {
		t.Fatalf("%s: re-parse encoded output failed: %v\n%s", name, err, first)
	}
	second, err := encode(again)
	if err != nil {
		t.Fatalf("%s: re-encode parsed output failed: %v", name, err)
	}
	if !bytes.Equal(first, second) {
		t.Fatalf("%s: non-deterministic canonical output:\n--- first ---\n%s\n--- second ---\n%s", name, first, second)
	}
	return doc, true
}
