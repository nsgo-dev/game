package fuzztest

import (
	"errors"
	"math"
	"testing"
)

func TestAllocBound(t *testing.T) {
	if got := AllocBound(0, 256, 1024); got != 1024 {
		t.Fatalf("AllocBound(0, 256, 1024) = %d, want 1024", got)
	}
	if got := AllocBound(-5, 256, 1024); got != 1024 {
		t.Fatalf("AllocBound(-5, 256, 1024) = %d, want 1024", got)
	}
	if got := AllocBound(10, 0, 1024); got != 1024 {
		t.Fatalf("AllocBound(10, 0, 1024) = %d, want 1024", got)
	}
	if got := AllocBound(10, 256, 1024); got != 3584 {
		t.Fatalf("AllocBound(10, 256, 1024) = %d, want 3584", got)
	}
	if got := AllocBound(math.MaxInt, 1024, 1<<20); got != math.MaxUint64 {
		t.Fatalf("AllocBound overflow = %d, want MaxUint64", got)
	}
}

func TestMeasureAndCheckAlloc(t *testing.T) {
	var sink []byte
	grew := MeasureAlloc(func() {
		sink = make([]byte, 256<<10)
		sink[0] = 1
	})
	if grew < 256<<10 {
		t.Fatalf("MeasureAlloc = %d, want at least %d", grew, 256<<10)
	}
	CheckAlloc(t, "small", 16, DefaultAllocMult, DefaultAllocFloor, func() {
		sink = make([]byte, 1024)
		sink[0] = 2
	})
	_ = sink
}

func TestRoundTripYAML(t *testing.T) {
	parse := func(b []byte) (string, error) {
		if len(b) == 0 {
			return "", errors.New("empty")
		}
		return string(b), nil
	}
	encode := func(s string) ([]byte, error) {
		return []byte(s), nil
	}

	if _, ok := RoundTripYAML(t, "empty", nil, DefaultAllocMult, DefaultAllocFloor, parse, encode); ok {
		t.Fatal("RoundTripYAML accepted empty input")
	}
	doc, ok := RoundTripYAML(t, "valid", []byte("version: 1\n"), DefaultAllocMult, DefaultAllocFloor, parse, encode)
	if !ok || doc != "version: 1\n" {
		t.Fatalf("RoundTripYAML = (%q, %v), want (%q, true)", doc, ok, "version: 1\n")
	}
}
