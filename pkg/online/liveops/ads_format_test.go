package liveops

import (
	"testing"
	"testing/fstest"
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
	if _, err := LoadAdsConfigFS(fstest.MapFS{}, "ads.yaml"); err == nil {
		t.Fatal("LoadAdsConfigFS accepted a missing file")
	}
}
