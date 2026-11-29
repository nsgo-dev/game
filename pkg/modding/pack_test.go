package modding_test

import (
	"archive/zip"
	"github.com/nsgo-dev/game/pkg/modding"
	"os"
	"path/filepath"
	"testing"
)

func TestPackDirDeterministic(t *testing.T) {
	d := t.TempDir()
	os.WriteFile(filepath.Join(d, "mod.yaml"), []byte("manifestVersion: 2\nid: test-pack\nname: Test\nversion: 1.0.0\nentry: entry.ts\n"), 0644)
	os.WriteFile(filepath.Join(d, "entry.ts"), []byte("export const x = 1"), 0644)
	a, b := filepath.Join(t.TempDir(), "a.zip"), filepath.Join(t.TempDir(), "b.zip")
	if err := modding.PackDir(d, a); err != nil {
		t.Fatal(err)
	}
	if err := modding.PackDir(d, b); err != nil {
		t.Fatal(err)
	}
	x, _ := os.ReadFile(a)
	y, _ := os.ReadFile(b)
	if string(x) != string(y) {
		t.Fatal("pack is not deterministic")
	}
	z, err := zip.OpenReader(a)
	if err != nil || len(z.File) != 2 {
		t.Fatalf("zip=%v files=%d", err, len(z.File))
	}
}
