package gameui

import "github.com/nsgo-dev/nsgo/core"

// GridRects returns deterministic cell rectangles for count children in a fixed-column grid. Columns below one become one, negative spacing becomes zero, and a cell never gets a negative size when the spacing does not fit.
func GridRects(count, columns int, bounds core.Bounds, spacing float32) []core.Bounds {
	if count <= 0 {
		return nil
	}
	if columns <= 0 {
		columns = 1
	}
	if spacing < 0 {
		spacing = 0
	}
	cellW := max(0, (float32(bounds.Size.Width)-spacing*float32(columns-1))/float32(columns))
	rows := (count + columns - 1) / columns
	cellH := max(0, (float32(bounds.Size.Height)-spacing*float32(rows-1))/float32(rows))
	out := make([]core.Bounds, count)
	for i := range count {
		col, row := i%columns, i/columns
		out[i] = core.Bounds{Origin: core.Point{X: bounds.Origin.X + core.Points(float32(col)*(cellW+spacing)), Y: bounds.Origin.Y + core.Points(float32(row)*(cellH+spacing))}, Size: core.Size{Width: core.Points(cellW), Height: core.Points(cellH)}}
	}
	return out
}
