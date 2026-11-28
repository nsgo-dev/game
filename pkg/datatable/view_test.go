package datatable_test

import (
	"github.com/nsgo-dev/game/pkg/datatable"
	"os"
	"path/filepath"
	"testing"
)

type viewRow struct {
	Name string `yaml:"name"`
}

func TestViewRowsAndVersionAgree(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "view.yaml")
	if err := os.WriteFile(path, []byte("version: 1\nrows:\n  - name: old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	tbl, err := datatable.NewTable[viewRow](path)
	if err != nil {
		t.Fatal(err)
	}
	rows, v := tbl.View()
	if v != 1 || len(rows) != 1 || rows[0].Name != "old" {
		t.Fatalf("view=%v,%d", v, len(rows))
	}
	rows[0].Name = "mutated"
	again, _ := tbl.View()
	if again[0].Name != "mutated" {
		t.Fatal("View should expose shared immutable rows by contract")
	}
}
