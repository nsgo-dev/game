package liveops

import (
	"errors"
	"io/fs"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/game/pkg/loaderr"
)

func TestLoadAdsConfigFS(t *testing.T) {
	data := []byte("version: 1\nplacements:\n  - name: reward\n    kind: rewarded\n    unitId: reward-unit\n")
	cfg, err := LoadAdsConfigFS(fstest.MapFS{"ads.yaml": &fstest.MapFile{Data: data}}, "ads.yaml")
	if err != nil {
		t.Fatalf("LoadAdsConfigFS: %v", err)
	}
	if len(cfg.Placements) != 1 || cfg.Placements[0].UnitID != "reward-unit" {
		t.Fatalf("unexpected placements: %#v", cfg.Placements)
	}
}

func TestLoadAdsConfigFSMissingFile(t *testing.T) {
	_, err := LoadAdsConfigFS(fstest.MapFS{}, "ads.yaml")
	if err == nil {
		t.Fatal("LoadAdsConfigFS accepted a missing file")
	}
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("err = %v, want fs.ErrNotExist", err)
	}
}

func TestLoadAdsConfigFSNilFS(t *testing.T) {
	if _, err := LoadAdsConfigFS(nil, "ads.yaml"); err == nil {
		t.Fatal("LoadAdsConfigFS accepted a nil fs.FS")
	}
}

func TestLoadAdsConfigFSErrorIncludesFilenameAndLine(t *testing.T) {
	data := []byte("version: 1\nunknown: true\n")
	_, err := LoadAdsConfigFS(fstest.MapFS{"config/ads.yaml": &fstest.MapFile{Data: data}}, "config/ads.yaml")
	if err == nil {
		t.Fatal("LoadAdsConfigFS accepted an unknown field")
	}
	le, ok := loaderr.As(err)
	if !ok {
		t.Fatalf("err = %T (%v), want *loaderr.Error", err, err)
	}
	if le.File != "config/ads.yaml" || le.Line != 2 {
		t.Fatalf("loaderr = %+v, want File=config/ads.yaml Line=2", le)
	}
}
