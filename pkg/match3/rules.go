package match3

import (
	"cmp"
	"maps"
	"slices"
)

// Shape classifies a detected match group.
type Shape string

const (
	// ShapeLine3 is a straight run of 3 matching pieces.
	ShapeLine3 Shape = "line3"
	// ShapeLine4 is a straight run of 4 matching pieces.
	ShapeLine4 Shape = "line4"
	// ShapeLine5 is a straight run of 5 or more matching pieces (or a compound match containing one).
	ShapeLine5 Shape = "line5"
	// ShapeL is an intersecting horizontal and vertical run meeting at a corner endpoint of both runs.
	ShapeL Shape = "L"
	// ShapeT is an intersecting horizontal and vertical run meeting at a non-corner (T or + cross).
	ShapeT Shape = "T"
)

// Orientation identifies whether a match runs horizontally, vertically, or both.
type Orientation string

const (
	// OrientationNone indicates an unset orientation.
	OrientationNone Orientation = ""
	// OrientationHorizontal indicates a horizontal run.
	OrientationHorizontal Orientation = "horizontal"
	// OrientationVertical indicates a vertical run.
	OrientationVertical Orientation = "vertical"
	// OrientationBoth indicates intersecting horizontal and vertical runs (L or T).
	OrientationBoth Orientation = "both"
)

// SpecialKind identifies a special piece's activation behavior.
type SpecialKind string

const (
	// SpecialNone indicates a regular non-special piece.
	SpecialNone SpecialKind = ""
	// SpecialLineH clears every playable cell in the piece's row.
	SpecialLineH SpecialKind = "line_h"
	// SpecialLineV clears every playable cell in the piece's column.
	SpecialLineV SpecialKind = "line_v"
	// SpecialArea clears the 3x3 area centered on the piece.
	SpecialArea SpecialKind = "area"
	// SpecialColor clears every piece matching the target color (colorless special).
	SpecialColor SpecialKind = "color"
)

// Piece is the occupant of a playable board cell.
type Piece struct {
	// Color is the 1-based color ID (0 for empty, drop items, or colorless specials like SpecialColor).
	Color int `json:"color,omitempty" yaml:"color,omitempty"`
	// Special identifies a special piece effect, or SpecialNone for a regular piece.
	Special SpecialKind `json:"special,omitempty" yaml:"special,omitempty"`
	// Item marks a bring-down collectible item that cannot match by color and is collected at exits.
	Item bool `json:"item,omitempty" yaml:"item,omitempty"`
}

// Empty reports whether p represents an unoccupied cell.
func (p Piece) Empty() bool {
	return p.Color == 0 && p.Special == SpecialNone && !p.Item
}

// Match describes one detected match group and its shape.
type Match struct {
	// Shape is the classified match shape (line3, line4, line5, L, or T).
	Shape Shape
	// Orientation is horizontal, vertical, or both.
	Orientation Orientation
	// Color is the 1-based color ID of the matched pieces.
	Color int
	// Cells lists the unique coordinates in this match, sorted by Y then X.
	Cells []Point
	// Origin is the preferred cell where any special created by this match spawns.
	Origin Point
}

// CreatedSpecial records a special piece spawned by a match.
type CreatedSpecial struct {
	// At is the cell where the special piece was placed.
	At Point
	// Piece is the spawned special piece.
	Piece Piece
	// Shape is the match shape that created it.
	Shape Shape
}

// TriggeredSpecial records one special activation or special-swap combination.
type TriggeredSpecial struct {
	// Origin is the cell from which the special triggered.
	Origin Point
	// Kind is the activated special kind.
	Kind SpecialKind
	// Partner is non-empty when this trigger was a swap combination with another special.
	Partner SpecialKind
	// TargetColor is the target color cleared (used by SpecialColor activations).
	TargetColor int
	// Cells lists the unique playable cells targeted by this activation, sorted by Y then X.
	Cells []Point
}

// ClearedCell records a piece removed from the board during a cascade step.
type ClearedCell struct {
	// At is the cleared cell coordinate.
	At Point
	// Piece is the piece that was removed.
	Piece Piece
}

// BlockerHit records damage dealt to a blocker or jelly underlay during a cascade step.
type BlockerHit struct {
	// At is the damaged cell coordinate.
	At Point
	// Kind is jelly, ice, chain, or crate.
	Kind BlockerKind
	// Damage is the hit points removed in this hit.
	Damage int
	// RemainingHP is the blocker's remaining hit points after damage (0 when destroyed).
	RemainingHP int
	// Destroyed is true when RemainingHP reached 0.
	Destroyed bool
}

// Fall records an existing piece moving under gravity (vertically or diagonally).
type Fall struct {
	// From is the piece's coordinate before gravity in this step.
	From Point
	// To is the piece's coordinate after gravity in this step.
	To Point
	// Piece is the piece that moved.
	Piece Piece
}

// Spawn records a newly generated piece entering from a column spawner.
type Spawn struct {
	// From is the virtual starting coordinate above the spawner (Y < spawner row) for smooth drop-in animation.
	From Point
	// To is the landing board coordinate.
	To Point
	// Column is the spawner column index that produced the piece.
	Column int
	// Piece is the spawned piece.
	Piece Piece
}

// Step is one cascade wave within a [Resolution].
type Step struct {
	// Combo is the 1-based cascade depth (1 for the initial swap, 2 for the first refill cascade, ...).
	Combo int
	// Matches lists all match groups detected in this step.
	Matches []Match
	// SpecialsCreated lists special pieces spawned by matches in this step.
	SpecialsCreated []CreatedSpecial
	// SpecialsTriggered lists specials and special combinations activated in this step, in trigger order.
	SpecialsTriggered []TriggeredSpecial
	// Cleared lists all pieces removed in this step, sorted by Y then X.
	Cleared []ClearedCell
	// BlockerDamage lists all blocker and jelly hits in this step, sorted by Y, X, Kind.
	BlockerDamage []BlockerHit
	// ItemsCollected lists bring-down items collected at exit cells during this step.
	ItemsCollected []Point
	// Falls lists existing pieces displaced by gravity in this step.
	Falls []Fall
	// Spawns lists newly generated pieces entering the board in this step.
	Spawns []Spawn
	// Score is the total points awarded for this step (including the Combo multiplier).
	Score int
}

// Resolution is the complete deterministic outcome of one [Board.Swap] call.
type Resolution struct {
	// Valid is true when the swap was legal and produced matches or a special activation.
	Valid bool
	// A and B are the swapped cell coordinates.
	A Point
	B Point
	// Steps is the ordered list of cascade waves produced by the swap.
	Steps []Step
	// TotalScore is the sum of Score across all Steps.
	TotalScore int
}

// Move describes one legal adjacent swap and its immediate score estimate.
type Move struct {
	// A and B are the adjacent cell coordinates to swap.
	A Point
	B Point
	// Score is the immediate step-1 score produced by this swap (used to rank hints).
	Score int
	// MaxShape is the strongest match shape produced by this swap, if any.
	MaxShape Shape
	// IsCombo is true when this swap activates a special-piece combination.
	IsCombo bool
}

// CreationRule maps a detected [Match] to the special piece spawned at Match.Origin.
type CreationRule func(m Match) (Piece, bool)

// TriggerContext provides read-only board context to a [TriggerRule].
type TriggerContext struct {
	Board       *Board
	Origin      Point
	Piece       Piece
	TargetColor int
}

// TriggerRule returns the cells affected when a special piece activates.
type TriggerRule func(ctx TriggerContext) []Point

// ComboContext provides read-only board context to a [ComboRule].
type ComboContext struct {
	Board  *Board
	A      Point
	B      Point
	PieceA Piece
	PieceB Piece
}

// ComboOutcome describes the cells affected and any secondary special activations
// produced by swapping two pieces in a special combination.
type ComboOutcome struct {
	// Cells are the playable cells directly hit by the combination.
	Cells []Point
	// TargetColor records the target color when a color-clear special participates.
	TargetColor int
	// ExtraTriggers optionally schedules additional special activations (such as color + line
	// triggering a line clear at every cell of the partner's color).
	ExtraTriggers []ExtraTrigger
}

// ExtraTrigger schedules a synthetic special trigger at Origin during a combo resolution.
type ExtraTrigger struct {
	Origin Point
	Piece  Piece
}

// ComboRule computes the effect of swapping two special pieces (or a colorless special with a piece).
type ComboRule func(ctx ComboContext) ComboOutcome

// ScoreFunc computes the points awarded for one cascade step.
type ScoreFunc func(step Step) int

type comboKey struct {
	a SpecialKind
	b SpecialKind
}

func makeComboKey(a, b SpecialKind) comboKey {
	if a > b {
		a, b = b, a
	}
	return comboKey{a: a, b: b}
}

// RuleSet holds game-registered rules for special creation, special triggers,
// special-swap combinations, and step scoring.
type RuleSet struct {
	creations map[Shape]CreationRule
	triggers  map[SpecialKind]TriggerRule
	combos    map[comboKey]ComboRule
	scoring   ScoreFunc
}

// NewRuleSet returns an empty RuleSet with only default scoring configured.
func NewRuleSet() *RuleSet {
	return &RuleSet{
		creations: make(map[Shape]CreationRule),
		triggers:  make(map[SpecialKind]TriggerRule),
		combos:    make(map[comboKey]ComboRule),
		scoring:   DefaultScore,
	}
}

// DefaultRules returns a fresh RuleSet preloaded with standard match-3 rules:
//   - ShapeLine4 -> SpecialLineH (horizontal) / SpecialLineV (vertical)
//   - ShapeL and ShapeT -> SpecialArea (3x3 blast)
//   - ShapeLine5 -> SpecialColor (color clear)
//   - Combinations: line+line (cross), line+area (3-row+3-col cross), area+area (5x5),
//     color+normal (color clear), color+line/area (activate special on every cell of that color),
//     and color+color (full board wipe).
func DefaultRules() *RuleSet {
	r := NewRuleSet()

	r.RegisterCreation(ShapeLine4, func(m Match) (Piece, bool) {
		kind := SpecialLineH
		if m.Orientation == OrientationVertical {
			kind = SpecialLineV
		}
		return Piece{Color: m.Color, Special: kind}, true
	})
	r.RegisterCreation(ShapeL, func(m Match) (Piece, bool) {
		return Piece{Color: m.Color, Special: SpecialArea}, true
	})
	r.RegisterCreation(ShapeT, func(m Match) (Piece, bool) {
		return Piece{Color: m.Color, Special: SpecialArea}, true
	})
	r.RegisterCreation(ShapeLine5, func(m Match) (Piece, bool) {
		return Piece{Special: SpecialColor}, true
	})

	r.RegisterSpecial(SpecialLineH, triggerLineH)
	r.RegisterSpecial(SpecialLineV, triggerLineV)
	r.RegisterSpecial(SpecialArea, triggerArea)
	r.RegisterSpecial(SpecialColor, triggerColor)

	r.RegisterCombo(SpecialLineH, SpecialLineH, comboCross)
	r.RegisterCombo(SpecialLineV, SpecialLineV, comboCross)
	r.RegisterCombo(SpecialLineH, SpecialLineV, comboCross)
	r.RegisterCombo(SpecialLineH, SpecialArea, comboGiantCross)
	r.RegisterCombo(SpecialLineV, SpecialArea, comboGiantCross)
	r.RegisterCombo(SpecialArea, SpecialArea, comboMegaArea)
	r.RegisterCombo(SpecialColor, SpecialNone, comboColorNormal)
	r.RegisterCombo(SpecialColor, SpecialLineH, comboColorSpecial)
	r.RegisterCombo(SpecialColor, SpecialLineV, comboColorSpecial)
	r.RegisterCombo(SpecialColor, SpecialArea, comboColorSpecial)
	r.RegisterCombo(SpecialColor, SpecialColor, comboBoardWipe)

	return r
}

// Clone returns an independent copy of r.
func (r *RuleSet) Clone() *RuleSet {
	if r == nil {
		return DefaultRules()
	}
	cp := &RuleSet{
		creations: maps.Clone(r.creations),
		triggers:  maps.Clone(r.triggers),
		combos:    maps.Clone(r.combos),
		scoring:   r.scoring,
	}
	if cp.creations == nil {
		cp.creations = make(map[Shape]CreationRule)
	}
	if cp.triggers == nil {
		cp.triggers = make(map[SpecialKind]TriggerRule)
	}
	if cp.combos == nil {
		cp.combos = make(map[comboKey]ComboRule)
	}
	if cp.scoring == nil {
		cp.scoring = DefaultScore
	}
	return cp
}

// RegisterCreation registers a rule that creates a special piece for shape.
// Passing nil removes the rule for shape.
func (r *RuleSet) RegisterCreation(shape Shape, rule CreationRule) {
	if r == nil {
		return
	}
	if rule == nil {
		delete(r.creations, shape)
		return
	}
	if r.creations == nil {
		r.creations = make(map[Shape]CreationRule)
	}
	r.creations[shape] = rule
}

// RegisterSpecial registers the activation rule for special kind.
// Passing nil removes the rule for kind.
func (r *RuleSet) RegisterSpecial(kind SpecialKind, rule TriggerRule) {
	if r == nil {
		return
	}
	if rule == nil {
		delete(r.triggers, kind)
		return
	}
	if r.triggers == nil {
		r.triggers = make(map[SpecialKind]TriggerRule)
	}
	r.triggers[kind] = rule
}

// RegisterCombo registers the combination rule when swapping specials a and b
// (order-independent). Use SpecialNone for b to handle swapping a colorless
// special (such as SpecialColor) with a regular colored piece.
// Passing nil removes the combo rule.
func (r *RuleSet) RegisterCombo(a, b SpecialKind, rule ComboRule) {
	if r == nil {
		return
	}
	key := makeComboKey(a, b)
	if rule == nil {
		delete(r.combos, key)
		return
	}
	if r.combos == nil {
		r.combos = make(map[comboKey]ComboRule)
	}
	r.combos[key] = rule
}

// SetScoring sets the step scoring function. Passing nil restores [DefaultScore].
func (r *RuleSet) SetScoring(fn ScoreFunc) {
	if r == nil {
		return
	}
	if fn == nil {
		r.scoring = DefaultScore
		return
	}
	r.scoring = fn
}

// DefaultScore computes standard match-3 step points:
// 30 per cleared piece, shape bonuses (+40 for 4-line, +120 for 5-line, +90 for L/T),
// +50 per additional simultaneous match, +80 per triggered special, and +20 per blocker hit,
// all multiplied by step.Combo.
func DefaultScore(step Step) int {
	base := len(step.Cleared) * 30
	for _, m := range step.Matches {
		switch m.Shape {
		case ShapeLine4:
			base += 40
		case ShapeL, ShapeT:
			base += 90
		case ShapeLine5:
			base += 120
		default:
			if len(m.Cells) > 3 {
				base += (len(m.Cells) - 3) * 40
			}
		}
	}
	if len(step.Matches) > 1 {
		base += (len(step.Matches) - 1) * 50
	}
	base += len(step.SpecialsTriggered) * 80
	base += len(step.BlockerDamage) * 20
	base += len(step.ItemsCollected) * 100
	combo := step.Combo
	if combo < 1 {
		combo = 1
	}
	return base * combo
}

func triggerLineH(ctx TriggerContext) []Point {
	w := ctx.Board.Width()
	out := make([]Point, 0, w)
	for x := range w {
		p := Point{X: x, Y: ctx.Origin.Y}
		if !ctx.Board.IsHole(p) {
			out = append(out, p)
		}
	}
	return out
}

func triggerLineV(ctx TriggerContext) []Point {
	h := ctx.Board.Height()
	out := make([]Point, 0, h)
	for y := range h {
		p := Point{X: ctx.Origin.X, Y: y}
		if !ctx.Board.IsHole(p) {
			out = append(out, p)
		}
	}
	return out
}

func triggerArea(ctx TriggerContext) []Point {
	return areaCells(ctx.Board, ctx.Origin, 1)
}

func areaCells(b *Board, center Point, radius int) []Point {
	out := make([]Point, 0, (2*radius+1)*(2*radius+1))
	for dy := -radius; dy <= radius; dy++ {
		for dx := -radius; dx <= radius; dx++ {
			p := Point{X: center.X + dx, Y: center.Y + dy}
			if b.InBounds(p) && !b.IsHole(p) {
				out = append(out, p)
			}
		}
	}
	return out
}

func triggerColor(ctx TriggerContext) []Point {
	target := ctx.TargetColor
	if target == 0 {
		target = ctx.Board.mostCommonColor()
	}
	out := []Point{ctx.Origin}
	if target == 0 {
		return out
	}
	for y := range ctx.Board.Height() {
		for x := range ctx.Board.Width() {
			p := Point{X: x, Y: y}
			c := ctx.Board.CellAt(p)
			if c.Hole || c.Piece.Empty() || c.Piece.Item {
				continue
			}
			if c.Piece.Color == target {
				out = append(out, p)
			}
		}
	}
	return out
}

func comboCross(ctx ComboContext) ComboOutcome {
	w, h := ctx.Board.Width(), ctx.Board.Height()
	out := make([]Point, 0, w+h)
	for x := range w {
		p := Point{X: x, Y: ctx.B.Y}
		if !ctx.Board.IsHole(p) {
			out = append(out, p)
		}
	}
	for y := range h {
		p := Point{X: ctx.B.X, Y: y}
		if !ctx.Board.IsHole(p) {
			out = append(out, p)
		}
	}
	out = append(out, ctx.A, ctx.B)
	return ComboOutcome{Cells: out}
}

func comboGiantCross(ctx ComboContext) ComboOutcome {
	w, h := ctx.Board.Width(), ctx.Board.Height()
	out := make([]Point, 0, 3*(w+h))
	for dy := -1; dy <= 1; dy++ {
		y := ctx.B.Y + dy
		if y < 0 || y >= h {
			continue
		}
		for x := range w {
			p := Point{X: x, Y: y}
			if !ctx.Board.IsHole(p) {
				out = append(out, p)
			}
		}
	}
	for dx := -1; dx <= 1; dx++ {
		x := ctx.B.X + dx
		if x < 0 || x >= w {
			continue
		}
		for y := range h {
			p := Point{X: x, Y: y}
			if !ctx.Board.IsHole(p) {
				out = append(out, p)
			}
		}
	}
	out = append(out, ctx.A, ctx.B)
	return ComboOutcome{Cells: out}
}

func comboMegaArea(ctx ComboContext) ComboOutcome {
	out := areaCells(ctx.Board, ctx.B, 2)
	out = append(out, ctx.A, ctx.B)
	return ComboOutcome{Cells: out}
}

func comboColorNormal(ctx ComboContext) ComboOutcome {
	target := ctx.PieceB.Color
	if ctx.PieceB.Special == SpecialColor {
		target = ctx.PieceA.Color
	}
	if target == 0 {
		target = ctx.Board.mostCommonColor()
	}
	out := []Point{ctx.A, ctx.B}
	if target != 0 {
		for y := range ctx.Board.Height() {
			for x := range ctx.Board.Width() {
				p := Point{X: x, Y: y}
				c := ctx.Board.CellAt(p)
				if !c.Hole && !c.Piece.Empty() && !c.Piece.Item && c.Piece.Color == target {
					out = append(out, p)
				}
			}
		}
	}
	return ComboOutcome{Cells: out, TargetColor: target}
}

func comboColorSpecial(ctx ComboContext) ComboOutcome {
	partner := ctx.PieceB
	if ctx.PieceB.Special == SpecialColor {
		partner = ctx.PieceA
	}
	target := partner.Color
	if target == 0 {
		target = ctx.Board.mostCommonColor()
	}
	out := []Point{ctx.A, ctx.B}
	var extras []ExtraTrigger
	if target != 0 {
		for y := range ctx.Board.Height() {
			for x := range ctx.Board.Width() {
				p := Point{X: x, Y: y}
				c := ctx.Board.CellAt(p)
				if c.Hole || c.Piece.Empty() || c.Piece.Item || c.Piece.Color != target {
					continue
				}
				out = append(out, p)
				if c.Blocker.HP == 0 {
					extras = append(extras, ExtraTrigger{
						Origin: p,
						Piece:  Piece{Color: target, Special: partner.Special},
					})
				}
			}
		}
	}
	return ComboOutcome{Cells: out, TargetColor: target, ExtraTriggers: extras}
}

func comboBoardWipe(ctx ComboContext) ComboOutcome {
	w, h := ctx.Board.Width(), ctx.Board.Height()
	out := make([]Point, 0, w*h)
	for y := range h {
		for x := range w {
			p := Point{X: x, Y: y}
			if !ctx.Board.IsHole(p) {
				out = append(out, p)
			}
		}
	}
	return ComboOutcome{Cells: out}
}

func sortUniquePoints(pts []Point, b *Board) []Point {
	if len(pts) == 0 {
		return nil
	}
	out := make([]Point, 0, len(pts))
	for _, p := range pts {
		if b == nil || (b.InBounds(p) && !b.IsHole(p)) {
			out = append(out, p)
		}
	}
	slices.SortFunc(out, comparePoint)
	return slices.Compact(out)
}

func comparePoint(a, b Point) int {
	if c := cmp.Compare(a.Y, b.Y); c != 0 {
		return c
	}
	return cmp.Compare(a.X, b.X)
}

func shapeRank(s Shape) int {
	switch s {
	case ShapeLine5:
		return 5
	case ShapeT:
		return 4
	case ShapeL:
		return 3
	case ShapeLine4:
		return 2
	case ShapeLine3:
		return 1
	default:
		return 0
	}
}
