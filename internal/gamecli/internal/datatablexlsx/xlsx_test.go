package datatablexlsx

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func writeWorkbook(t *testing.T, sheets map[string][][]any, order []string) string {
	t.Helper()
	f := excelize.NewFile()
	defer func() { _ = f.Close() }()

	for i, name := range order {
		if i == 0 {
			if err := f.SetSheetName("Sheet1", name); err != nil {
				t.Fatalf("SetSheetName: %v", err)
			}
		} else {
			if _, err := f.NewSheet(name); err != nil {
				t.Fatalf("NewSheet %q: %v", name, err)
			}
		}
		for r, row := range sheets[name] {
			for c, val := range row {
				cell, err := excelize.CoordinatesToCellName(c+1, r+1)
				if err != nil {
					t.Fatalf("CoordinatesToCellName: %v", err)
				}
				if err := f.SetCellValue(name, cell, val); err != nil {
					t.Fatalf("SetCellValue(%s!%s): %v", name, cell, err)
				}
			}
		}
	}

	path := filepath.Join(t.TempDir(), "balance.xlsx")
	if err := f.SaveAs(path); err != nil {
		t.Fatalf("SaveAs: %v", err)
	}
	return path
}

func TestReadSheetDefaultAndNamed(t *testing.T) {
	wb := writeWorkbook(t, map[string][][]any{
		"Items": {
			{"id", "price"},
			{"potion", 10},
		},
		"Enemies": {
			{"id", "name", "hp"},
			{"goblin", "Cave Goblin", 45},
			{"dragon", "Ancient Wyrm", 1200},
		},
	}, []string{"Items", "Enemies"})

	gotDefault, err := ReadSheet(wb, "")
	if err != nil {
		t.Fatalf("ReadSheet default: %v", err)
	}
	wantDefault := [][]string{
		{"id", "price"},
		{"potion", "10"},
	}
	if !reflect.DeepEqual(gotDefault, wantDefault) {
		t.Fatalf("default sheet = %#v, want %#v", gotDefault, wantDefault)
	}

	gotEnemies, err := ReadSheet(wb, "Enemies")
	if err != nil {
		t.Fatalf("ReadSheet Enemies: %v", err)
	}
	wantEnemies := [][]string{
		{"id", "name", "hp"},
		{"goblin", "Cave Goblin", "45"},
		{"dragon", "Ancient Wyrm", "1200"},
	}
	if !reflect.DeepEqual(gotEnemies, wantEnemies) {
		t.Fatalf("Enemies sheet = %#v, want %#v", gotEnemies, wantEnemies)
	}
}

func TestReadSheetMissingSheetListsAvailable(t *testing.T) {
	wb := writeWorkbook(t, map[string][][]any{
		"Items":   {{"id"}},
		"Enemies": {{"id"}},
	}, []string{"Items", "Enemies"})

	_, err := ReadSheet(wb, "Bosses")
	if err == nil {
		t.Fatal("expected error for missing sheet")
	}
	for _, want := range []string{`no sheet "Bosses"`, "Items", "Enemies"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q missing %q", err.Error(), want)
		}
	}
}
