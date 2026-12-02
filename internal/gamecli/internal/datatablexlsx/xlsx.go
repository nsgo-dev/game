// Package datatablexlsx reads .xlsx worksheets as raw cell grids for the
// `game datatable import` CLI subcommand.
//
// This package lives under internal/gamecli/internal so Go's internal-package
// visibility prevents games, pkg/datatable, and pkg/editor from ever linking
// github.com/xuri/excelize/v2. Workbooks are import-only sources; canonical
// data tables are always version 1 YAML.
package datatablexlsx

import (
	"fmt"
	"slices"
	"strings"

	"github.com/xuri/excelize/v2"
)

// ReadSheet opens the .xlsx workbook at path and returns all rows of sheet as
// raw display strings. When sheet is empty, the workbook's first sheet is read.
func ReadSheet(path, sheet string) ([][]string, error) {
	f, err := excelize.OpenFile(path)
	if err != nil {
		return nil, fmt.Errorf("open workbook %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return nil, fmt.Errorf("workbook %s has no worksheets", path)
	}
	target := strings.TrimSpace(sheet)
	if target == "" {
		target = sheets[0]
	} else if !slices.Contains(sheets, target) {
		return nil, fmt.Errorf("workbook %s has no sheet %q (available: %s)", path, target, strings.Join(sheets, ", "))
	}

	rows, err := f.GetRows(target)
	if err != nil {
		return nil, fmt.Errorf("read sheet %q in %s: %w", target, path, err)
	}
	return rows, nil
}
