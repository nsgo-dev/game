package assetcheck

import (
	"strings"
	"testing"
	"testing/fstest"
)

func TestCheckSpawnFiles(t *testing.T) {
	t.Run("valid spawn file", func(t *testing.T) {
		fsys := fstest.MapFS{
			"data/waves.spawn.yaml": {Data: []byte("version: 1\nmaxLive: 20\nwaves:\n  - groups:\n      - enemy: bat\n        count: 3\n")},
		}
		rep, err := Check(fsys)
		if err != nil {
			t.Fatal(err)
		}
		if !rep.OK() || rep.Spawns != 1 {
			t.Fatalf("report Spawns=%d Problems=%+v", rep.Spawns, rep.Problems)
		}
		if !strings.Contains(rep.Summary(), "1 spawn schedule") {
			t.Fatalf("summary = %q, want 1 spawn schedule", rep.Summary())
		}
	})

	t.Run("invalid spawn file reports line", func(t *testing.T) {
		fsys := fstest.MapFS{
			"data/waves.spawn.yaml": {Data: []byte("version: 1\nmaxLive: 10\nwaves:\n  - groups:\n      - enemy: bat\n        count: 1\n        spawnAt:\n          kind: point\n          name: missing\n")},
		}
		rep, err := Check(fsys)
		if err != nil {
			t.Fatal(err)
		}
		if rep.OK() || len(rep.Problems) != 1 {
			t.Fatalf("problems = %+v, want 1", rep.Problems)
		}
		p := rep.Problems[0]
		if p.File != "data/waves.spawn.yaml" || p.Line != 9 || !strings.Contains(p.Message, "missing") {
			t.Fatalf("problem = %+v, want line 9 mentioning missing", p)
		}
	})
}
