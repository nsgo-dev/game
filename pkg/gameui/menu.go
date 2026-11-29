package gameui

import "github.com/nsgo-dev/nsgo/core"

// MenuItem is an actionable or separator row in a popup menu.
type MenuItem struct {
	ID        string
	Text      string
	Disabled  bool
	Separator bool
	Checked   bool
	Submenu   *Menu
}

// Menu is a deterministic ordered popup menu model.
type Menu struct{ Items []MenuItem }

// NextEnabled returns the next item Selectable accepts, moving one item forward for a positive step and one back for a negative one, wrapping around and skipping separators, disabled items and items without an ID. It returns -1 when no item is selectable. An index outside the items, such as -1 for no selection, starts from the matching end.
func (m Menu) NextEnabled(index, step int) int {
	n := len(m.Items)
	if n == 0 {
		return -1
	}
	dir := 1
	if step < 0 {
		dir = -1
	}
	i := index
	if i < 0 || i >= n {
		if dir > 0 {
			i = -1
		} else {
			i = n
		}
	}
	for range n {
		i = ((i+dir)%n + n) % n
		if m.Selectable(i) {
			return i
		}
	}
	return -1
}

// Selectable reports whether index can be activated.
func (m Menu) Selectable(index int) bool {
	return index >= 0 && index < len(m.Items) && !m.Items[index].Disabled && !m.Items[index].Separator && m.Items[index].ID != ""
}

// MenuPlacement describes a popup rectangle constrained to a safe area.
type MenuPlacement struct {
	Bounds core.Bounds
	Sheet  bool
}

// PlaceMenu places a popup below owner, flipping above or clamping inside safe.
func PlaceMenu(owner, safe core.Bounds, width, height core.Points) MenuPlacement {
	if width > safe.Size.Width {
		width = safe.Size.Width
	}
	if height > safe.Size.Height {
		height = safe.Size.Height
	}
	x := owner.Origin.X
	if x+width > safe.Origin.X+safe.Size.Width {
		x = safe.Origin.X + safe.Size.Width - width
	}
	if x < safe.Origin.X {
		x = safe.Origin.X
	}
	y := owner.Origin.Y + owner.Size.Height
	sheet := false
	if y+height > safe.Origin.Y+safe.Size.Height {
		y = owner.Origin.Y - height
	}
	if y < safe.Origin.Y {
		y = safe.Origin.Y
		sheet = true
	}
	return MenuPlacement{Bounds: core.Bounds{Origin: core.Point{X: x, Y: y}, Size: core.Size{Width: width, Height: height}}, Sheet: sheet}
}
