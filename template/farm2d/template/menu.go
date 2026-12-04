package main

import (
	"slices"
	"strings"
)

// menuKind is which menu shows.
type menuKind uint8

const (
	// menuEarnings is what the shipping bin paid out overnight, shown every morning.
	menuEarnings menuKind = iota
	// menuShop buys seeds while the shop is open.
	menuShop
	// menuWorkbench makes the recipes of recipes.yaml.
	menuWorkbench
)

// menuItem is one entry of a menu.
type menuItem struct {
	id, label string
	disabled  bool
}

// menu is a menu over the farm: its title, lines of text and entries, one of them selected for keyboard and gamepad players.
type menu struct {
	kind  menuKind
	title string
	lines []string
	items []menuItem
	sel   int
}

// showMenu shows m with the clock stopped.
func (g *Game) showMenu(m *menu) {
	g.menu, g.mode = m, modeMenu
	g.rev++
}

// closeMenu goes back to the farm.
func (g *Game) closeMenu() {
	g.menu, g.mode = nil, modeField
	g.rev++
}

// updateMenu moves the selection with up and down, picks it with use and closes the menu with cancel; the morning's earnings close only through their entry.
func (g *Game) updateMenu(in intent) {
	m := g.menu
	switch {
	case in.cancel && m.kind != menuEarnings:
		g.closeMenu()
	case in.use:
		g.pick(m.items[m.sel].id)
	case in.turned && (in.dir == dirUp || in.dir == dirDown):
		step := 1
		if in.dir == dirUp {
			step = -1
		}
		m.sel = (m.sel + step + len(m.items)) % len(m.items)
		g.rev++
	}
}

// pick picks the menu's entry id, ignoring a disabled one.
func (g *Game) pick(id string) {
	m := g.menu
	if m == nil {
		return
	}
	i := slices.IndexFunc(m.items, func(it menuItem) bool { return it.id == id })
	if i < 0 || m.items[i].disabled {
		return
	}
	m.sel = i
	switch {
	case id == "continue" || id == "leave":
		g.closeMenu()
	case strings.HasPrefix(id, "buy-"):
		g.buy(strings.TrimPrefix(id, "buy-"))
	case strings.HasPrefix(id, "craft-"):
		g.craft(strings.TrimPrefix(id, "craft-"))
	}
}
