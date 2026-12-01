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

// Grid arranges visible Children into a fixed-column, row-major grid of equal-sized cells using GridRects.
type Grid struct {
	Children       []Widget
	Columns        int
	Spacing        float32
	Padding        core.Edges
	Width          float32
	Height         float32
	MinWidth       float32
	MinHeight      float32
	Flex           float32
	Align          Align
	Hidden         bool
	Transform      Transform
	DrawBackground func(*core.Drawing, core.Bounds)
	FrameDrawer    FrameDrawer
	NineSlice      *NineSlice

	bounds core.Bounds
}

// Bounds returns the grid's laid-out rectangle.
func (g *Grid) Bounds() core.Bounds { return g.bounds }

// ChildWidgets returns the grid's direct children.
func (g *Grid) ChildWidgets() []Widget { return g.Children }

func (g *Grid) spec() layoutSpec {
	return layoutSpec{
		Width:     g.Width,
		Height:    g.Height,
		MinWidth:  g.MinWidth,
		MinHeight: g.MinHeight,
		Flex:      g.Flex,
		Align:     g.Align,
		Hidden:    g.Hidden,
	}
}

func (g *Grid) focusable() bool         { return false }
func (g *Grid) childWidgets() []Widget  { return g.Children }
func (g *Grid) setBounds(r core.Bounds) { g.bounds = r }
func (g *Grid) widgetTransform() *Transform {
	return &g.Transform
}

func (g *Grid) measure(theme *Theme) core.Size {
	padX := float32(g.Padding.Left + g.Padding.Right)
	padY := float32(g.Padding.Top + g.Padding.Bottom)
	cols := max(1, g.Columns)
	spacing := max(0, g.Spacing)
	var maxW, maxH float32
	visible := 0
	for _, c := range g.Children {
		if c == nil || c.spec().Hidden {
			continue
		}
		cs := c.measure(theme)
		if float32(cs.Width) > maxW {
			maxW = float32(cs.Width)
		}
		if float32(cs.Height) > maxH {
			maxH = float32(cs.Height)
		}
		visible++
	}
	if visible == 0 {
		return applySizeConstraints(padX, padY, g.spec())
	}
	rows := (visible + cols - 1) / cols
	prefW := float32(cols)*maxW + float32(cols-1)*spacing + padX
	prefH := float32(rows)*maxH + float32(rows-1)*spacing + padY
	return applySizeConstraints(prefW, prefH, g.spec())
}

func (g *Grid) layout(bounds core.Bounds, theme *Theme) {
	g.bounds = bounds
	inner := core.Bounds{
		Origin: core.Point{
			X: bounds.Origin.X + g.Padding.Left,
			Y: bounds.Origin.Y + g.Padding.Top,
		},
		Size: core.Size{
			Width:  core.Points(max(0, float32(bounds.Size.Width)-float32(g.Padding.Left+g.Padding.Right))),
			Height: core.Points(max(0, float32(bounds.Size.Height)-float32(g.Padding.Top+g.Padding.Bottom))),
		},
	}
	visible := make([]Widget, 0, len(g.Children))
	for _, c := range g.Children {
		if c == nil {
			continue
		}
		if c.spec().Hidden {
			zeroTreeBounds(c)
			continue
		}
		visible = append(visible, c)
	}
	rects := GridRects(len(visible), g.Columns, inner, g.Spacing)
	for i, c := range visible {
		c.layout(rects[i], theme)
	}
}

func (g *Grid) draw(d *core.Drawing, _ *Theme, state WidgetState) {
	if g.bounds.Size.Width > 0 && g.bounds.Size.Height > 0 {
		drawCustomFrame(d, g.bounds, state, g.DrawBackground, g.FrameDrawer, g.NineSlice, nil, nil)
	}
}
