package datatable

import (
	"fmt"
	"strconv"
	"strings"
)

// RowChangeKind identifies how a row changed between two data table documents.
type RowChangeKind uint8

const (
	// RowAdded is a row only the second document has.
	RowAdded RowChangeKind = iota
	// RowRemoved is a row only the first document has.
	RowRemoved
	// RowChanged is a row both documents have whose cells differ.
	RowChanged
)

// CellChange is one column of a row that differs between two data table documents.
type CellChange struct {
	// Column is the column's key as it is written in the row.
	Column string
	// Before is the cell's value in the first document in display form, or nil when the row or column is absent there.
	Before *string
	// After is the cell's value in the second document in display form, or nil when the row or column is absent there.
	After *string
}

// RowChange is one row a data table added, removed or changed, with the cells that differ.
type RowChange struct {
	// Key is the row's identity: the value of its "id", "ID", "key" or "name" column, else of its first column, else "row_N" for its 1-based position. A repeated key is suffixed with "#2", "#3" and so on in document order.
	Key string
	// Kind says whether the row was added, removed or changed.
	Kind RowChangeKind
	// Cells are the changed cells: removed and changed cells in the first document's row order, then added cells in the second document's row order. It is nil for added and removed rows, whose contents appear in Before and After.
	Cells []CellChange
	// Before is a copy of the row in the first document, or nil when it was added.
	Before *Row
	// After is a copy of the row in the second document, or nil when it was removed.
	After *Row
}

// DiffDocuments compares two untyped YAML data table documents row by row. Rows are matched by their identity column, as RowChange.Key describes, so changing a non-key column reports one changed row, while changing the identity itself reports one removed and one added row. It returns the removed and changed rows in the first document's order, followed by the added rows in the second document's order, so the same two documents always give the same list. A nil document has no rows.
func DiffDocuments(before, after *Document) []RowChange {
	left, leftOrder := indexDiffRows(before)
	right, rightOrder := indexDiffRows(after)
	var out []RowChange
	for _, key := range leftOrder {
		old := left[key]
		now, exists := right[key]
		if !exists {
			r := old.Clone()
			out = append(out, RowChange{Key: key, Kind: RowRemoved, Before: &r})
			continue
		}
		cells := diffRowCells(old, now)
		if len(cells) == 0 {
			continue
		}
		r, n := old.Clone(), now.Clone()
		out = append(out, RowChange{Key: key, Kind: RowChanged, Cells: cells, Before: &r, After: &n})
	}
	for _, key := range rightOrder {
		if _, exists := left[key]; exists {
			continue
		}
		r := right[key].Clone()
		out = append(out, RowChange{Key: key, Kind: RowAdded, After: &r})
	}
	return out
}

// indexDiffRows returns doc's rows by their change key, in document order, suffixing repeated keys as RowChange.Key describes.
func indexDiffRows(doc *Document) (map[string]Row, []string) {
	out := make(map[string]Row)
	var order []string
	if doc == nil {
		return out, order
	}
	seen := make(map[string]int)
	for i, r := range doc.Rows() {
		base := rowDiffKey(r, i)
		seen[base]++
		key := base
		if seen[base] > 1 {
			key = fmt.Sprintf("%s#%d", base, seen[base])
		}
		out[key] = r
		order = append(order, key)
	}
	return out, order
}

// rowDiffKey returns r's identity column value, else its first cell's, else its 1-based position.
func rowDiffKey(r Row, index int) string {
	for _, column := range []string{"id", "ID", "key", "name"} {
		if v, ok := r.Get(column); ok && strings.TrimSpace(v.Display()) != "" {
			return v.Display()
		}
	}
	if len(r.Cells) > 0 && strings.TrimSpace(r.Cells[0].Value.Display()) != "" {
		return r.Cells[0].Value.Display()
	}
	return fmt.Sprintf("row_%d", index+1)
}

// diffRowCells returns the cells that differ between two rows of the same key, in before column order and then after-only columns.
func diffRowCells(before, after Row) []CellChange {
	afterValues := make(map[string]Value, len(after.Cells))
	for _, c := range after.Cells {
		afterValues[c.Key] = c.Value
	}
	beforeKeys := make(map[string]bool, len(before.Cells))
	var out []CellChange
	for _, c := range before.Cells {
		beforeKeys[c.Key] = true
		next, exists := afterValues[c.Key]
		switch {
		case !exists:
			out = append(out, CellChange{Column: c.Key, Before: cellText(c.Value)})
		case !c.Value.Equal(next):
			out = append(out, CellChange{Column: c.Key, Before: cellText(c.Value), After: cellText(next)})
		}
	}
	for _, c := range after.Cells {
		if !beforeKeys[c.Key] {
			out = append(out, CellChange{Column: c.Key, After: cellText(c.Value)})
		}
	}
	return out
}

// cellText returns v in a one-line display form: null, a quoted empty string, a compact list, or its text.
func cellText(v Value) *string {
	s := valueText(v)
	return &s
}

func valueText(v Value) string {
	switch v.Kind {
	case KindNull:
		return "null"
	case KindList:
		parts := make([]string, len(v.List))
		for i, item := range v.List {
			parts[i] = valueText(item)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	default:
		return quoteCellText(v.Text)
	}
}

func quoteCellText(s string) string {
	if s == "" || strings.ContainsAny(s, "\n\r\t") {
		return strconv.Quote(s)
	}
	return s
}
