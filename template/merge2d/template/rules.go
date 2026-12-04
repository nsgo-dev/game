package main

import (
	"errors"
	"fmt"
	"time"

	"github.com/nsgo-dev/game/pkg/mergegame"
)

// orderSlots is how many orders the order bar shows.
const orderSlots = 3

// errGeneratorSale refuses selling a generator, which would lose it for good.
var errGeneratorSale = errors.New("generators cannot be sold")

// move drags the item on from onto to, as mergegame.Board.Move does, and carries the generators' charge meters with them: a generator that moves or swaps keeps its charges, and two generators that merge make a fully charged one of the next tier.
func (g *garden) move(d *gameData, from, to mergegame.Cell) (mergegame.Move, error) {
	mv, err := g.board.Move(d.Chains, from, to)
	if err != nil {
		return mv, err
	}
	switch mv.Kind {
	case mergegame.Moved:
		if m, ok := g.charges[from]; ok {
			g.charges[to] = m
			delete(g.charges, from)
		}
	case mergegame.Swapped:
		a, aok := g.charges[from]
		b, bok := g.charges[to]
		delete(g.charges, from)
		delete(g.charges, to)
		if aok {
			g.charges[to] = a
		}
		if bok {
			g.charges[from] = b
		}
	case mergegame.Merged:
		delete(g.charges, from)
		delete(g.charges, to)
	}
	g.reconcileCharges(d)
	return mv, nil
}

// tap taps the generator on c at now: it spends its energy and a charge and drops an item, as mergegame.Board.Tap does, on the free cell nearest to it, which it returns.
func (g *garden) tap(d *gameData, c mergegame.Cell, now time.Time) (mergegame.Cell, mergegame.Item, error) {
	gen, ok := d.Generators.Generator(g.board.At(c))
	if !ok {
		return mergegame.Cell{}, mergegame.Item{}, fmt.Errorf("%w: %s", mergegame.ErrNotGenerator, c)
	}
	return g.board.Tap(c, gen, &g.energy, g.charges[c], g.rng, now)
}

// sell sells the item on c for its tier's value, which the undo takes back. Generators are not sold.
func (g *garden) sell(d *gameData, c mergegame.Cell) (mergegame.Sale, error) {
	if d.isGenerator(g.board.At(c)) {
		return mergegame.Sale{}, errGeneratorSale
	}
	s, err := g.board.Sell(d.Chains, c)
	if err != nil {
		return s, err
	}
	g.coins += s.Value
	return s, nil
}

// canUndoSell reports whether the last sale can be taken back: there is one, the coins it paid are still there, and the board has room for the item.
func (g *garden) canUndoSell() bool {
	s, ok := g.board.LastSale()
	if !ok || g.coins < s.Value {
		return false
	}
	_, free := g.board.FreeCellNear(s.Cell)
	return free
}

// undoSell puts the last sold item back and takes back what it paid.
func (g *garden) undoSell() (mergegame.Sale, error) {
	if !g.canUndoSell() {
		return mergegame.Sale{}, mergegame.ErrNoSale
	}
	s, err := g.board.UndoSell()
	if err != nil {
		return s, err
	}
	g.coins -= s.Value
	return s, nil
}

// levelUp is a level reached by filling an order: the cells it opened and the items it placed on them.
type levelUp struct {
	Level  int
	Opened []mergegame.Cell
	Placed []mergegame.Cell
}

// deliver fills the order in slot: it takes the order's items off the board, pays its coins and XP, applies each level the XP reaches, and puts the next order on the slot. It returns the cells the items left and the levels reached.
func (g *garden) deliver(d *gameData, slot int, now time.Time) ([]mergegame.Cell, []levelUp, error) {
	if slot < 0 || slot >= orderSlots || g.orders[slot] == "" {
		return nil, nil, fmt.Errorf("no order in slot %d", slot)
	}
	o, ok := d.order(g.orders[slot])
	if !ok {
		return nil, nil, fmt.Errorf("order %q is not in data/orders.yaml", g.orders[slot])
	}
	taken, err := g.board.Fill(o)
	if err != nil {
		return nil, nil, err
	}
	g.reconcileCharges(d)
	before := g.level(d)
	g.coins += o.Coins
	g.xp += o.XP
	var ups []levelUp
	for lvl := before + 1; lvl <= g.level(d); lvl++ {
		ups = append(ups, g.reach(d, lvl, now))
	}
	g.orders[slot] = ""
	g.fillOrders(d)
	return taken, ups, nil
}

// reach applies level lvl of the curve: it opens its regions, adds its energy over the meter's maximum if need be, and places its items on the cells it opened.
func (g *garden) reach(d *gameData, lvl int, now time.Time) levelUp {
	up := levelUp{Level: lvl}
	lv, ok := d.Levels.level(lvl)
	if !ok {
		return up
	}
	for _, c := range lv.Cells() {
		if g.board.IsLocked(c) {
			if err := g.board.Unlock(c); err != nil {
				panic(err)
			}
			up.Opened = append(up.Opened, c)
		}
	}
	if lv.Energy > 0 {
		g.energy.Add(lv.Energy, now)
	}
	for _, it := range lv.Items {
		var near mergegame.Cell
		if len(lv.Cells()) > 0 {
			near = lv.Cells()[0]
		}
		c, ok := g.board.FreeCellNear(near)
		if !ok {
			break
		}
		if err := g.board.Place(c, it); err != nil {
			panic(err)
		}
		up.Placed = append(up.Placed, c)
	}
	g.reconcileCharges(d)
	return up
}
