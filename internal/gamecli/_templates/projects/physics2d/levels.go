package main

import (
	_ "embed"
	"errors"
	"fmt"
	"strings"
)

// LevelsVersion is the version of the levels file format this game reads and writes.
const LevelsVersion = 1

// The shapes a body takes.
const (
	shapeBox   = "box"
	shapeWedge = "wedge"
	shapeBall  = "ball"
)

// The kinds of joint a level ties bodies with.
const (
	jointDistance = "distance"
	jointRevolute = "revolute"
)

// levelsYAML is the game's levels, in the order the level select lists them and each unlocks the next.
//
//go:embed levels.yaml
var levelsYAML []byte

// Levels are the game's parsed levels, checked against Physics's materials.
var Levels = MustParseLevels(levelsYAML, Physics)

// LevelFile is levels.yaml: a version, the packs the level select groups levels in, and the levels in play order.
type LevelFile struct {
	// Version is the format version, LevelsVersion.
	Version int `yaml:"version"`
	// Packs are the groups of levels, in order.
	Packs []Pack `yaml:"packs"`
	// Levels are the levels in play order; clearing one unlocks the next. The levels of a pack follow each other, in the packs' order.
	Levels []Level `yaml:"levels"`
}

// Pack is a group of levels the level select shows together.
type Pack struct {
	// ID names the pack in its levels' pack field; lower-case letters, digits and -.
	ID string `yaml:"id"`
	// Name is the title the game shows.
	Name string `yaml:"name"`
}

// Level is one stage: bodies on the ground, the joints between them, and how many launches clear its targets.
type Level struct {
	// ID names the level in the save file, so renaming or reordering levels keeps the stars earned; lower-case letters, digits and -.
	ID string `yaml:"id"`
	// Name is the title the game shows.
	Name string `yaml:"name"`
	// Pack is the ID of the pack the level is in.
	Pack string `yaml:"pack"`
	// Launches is how many projectiles the player has to clear every target.
	Launches int `yaml:"launches"`
	// Stars are the launches a win may use for three and two stars; any win earns one.
	Stars Stars `yaml:"stars"`
	// Bodies are the level's blocks and targets, at rest on the ground or on each other.
	Bodies []Body `yaml:"bodies"`
	// Joints tie bodies together.
	Joints []Joint `yaml:"joints,omitempty"`
}

// Stars are the most launches a win may use for each star rating: the more launches left, the more stars.
type Stars struct {
	// Three is the most launches that earn three stars, the level's par.
	Three int `yaml:"three"`
	// Two is the most launches that earn two stars; at least Three and at most the level's Launches.
	Two int `yaml:"two"`
}

// Body is one block or target. Positions and sizes are world units, y downward; a body rests where it is placed, so stack bodies edge to edge.
type Body struct {
	// ID names the body for joints; optional, lower-case letters, digits and -.
	ID string `yaml:"id,omitempty"`
	// Shape is box, wedge (a triangle with its point up) or ball.
	Shape string `yaml:"shape"`
	// At is the center of the body's bounding box: [x, y].
	At []int `yaml:"at,flow"`
	// Size is the bounding box: [width, height]; a ball's are its diameter, twice.
	Size []int `yaml:"size,flow"`
	// Angle turns a box about its center or a wedge about its centroid, clockwise, in degrees.
	Angle int `yaml:"angle,omitempty"`
	// Material names a material of physics.yaml.
	Material string `yaml:"material"`
	// Target marks a body the player must clear, by breaking it or knocking it off the stage. A target is a ball, which the stage draws with a face.
	Target bool `yaml:"target,omitempty"`
	// Fixed makes the body static: a hook or a post that never moves or breaks.
	Fixed bool `yaml:"fixed,omitempty"`
}

// Joint ties two bodies together.
type Joint struct {
	// Kind is distance, which keeps two anchors at the distance they start at, or revolute, which pins two bodies at a point they turn about.
	Kind string `yaml:"kind"`
	// A and B are the IDs of the bodies; at least one moves.
	A string `yaml:"a"`
	B string `yaml:"b"`
	// At is the anchor on A, or a revolute joint's pivot: [x, y] in the world.
	At []int `yaml:"at,flow"`
	// To is a distance joint's anchor on B: [x, y] in the world.
	To []int `yaml:"to,flow,omitempty"`
	// BreakForce is the reaction force that breaks the joint; 0 never breaks.
	BreakForce float64 `yaml:"breakForce,omitempty"`
}

// ParseLevels decodes and validates a levels file against the materials of t, refusing unknown fields and any version but LevelsVersion.
func ParseLevels(data []byte, t *Tuning) (*LevelFile, error) {
	var f LevelFile
	if err := decodeStrict(data, &f); err != nil {
		return nil, fmt.Errorf("levels: %w", err)
	}
	if err := f.Validate(t); err != nil {
		return nil, err
	}
	return &f, nil
}

// MustParseLevels is ParseLevels for the levels the game embeds, which its tests check, so it panics on an error.
func MustParseLevels(data []byte, t *Tuning) *LevelFile {
	f, err := ParseLevels(data, t)
	if err != nil {
		panic(err)
	}
	return f
}

// EncodeLevels writes f in the canonical form levels.yaml is kept in: fields in declaration order, two-space indents, no comments. ParseLevels of the result gives f back.
func EncodeLevels(f *LevelFile, t *Tuning) ([]byte, error) {
	if err := f.Validate(t); err != nil {
		return nil, err
	}
	return encodeYAML(f)
}

// Validate reports the first problem with f: a wrong version, no packs or levels, a pack or level the rules refuse, two with one ID, or a pack whose levels do not follow each other.
func (f *LevelFile) Validate(t *Tuning) error {
	if f.Version != LevelsVersion {
		return fmt.Errorf("levels: version %d, want %d", f.Version, LevelsVersion)
	}
	if len(f.Packs) == 0 {
		return errors.New("levels: no packs")
	}
	if len(f.Levels) == 0 {
		return errors.New("levels: no levels")
	}
	packAt := map[string]int{}
	for i, p := range f.Packs {
		if !namePattern.MatchString(p.ID) {
			return fmt.Errorf("levels: pack %d: id %q: use lower-case letters, digits and -, starting with a letter", i+1, p.ID)
		}
		if strings.TrimSpace(p.Name) == "" {
			return fmt.Errorf("levels: pack %s: no name", p.ID)
		}
		if _, dup := packAt[p.ID]; dup {
			return fmt.Errorf("levels: pack id %q is used twice", p.ID)
		}
		packAt[p.ID] = i
	}
	seen := map[string]bool{}
	lastPack := 0
	for i := range f.Levels {
		l := &f.Levels[i]
		if err := l.Validate(t); err != nil {
			return fmt.Errorf("levels: level %d: %w", i+1, err)
		}
		if seen[l.ID] {
			return fmt.Errorf("levels: level %d: id %q is used twice", i+1, l.ID)
		}
		seen[l.ID] = true
		at, ok := packAt[l.Pack]
		if !ok {
			return fmt.Errorf("levels: level %s: pack %q is not in packs", l.ID, l.Pack)
		}
		if at < lastPack {
			return fmt.Errorf("levels: level %s: pack %q comes after pack %q; keep each pack's levels together, in the packs' order", l.ID, l.Pack, f.Packs[lastPack].ID)
		}
		lastPack = at
	}
	for _, p := range f.Packs {
		if len(f.PackLevels(p.ID)) == 0 {
			return fmt.Errorf("levels: pack %s has no levels", p.ID)
		}
	}
	return nil
}

// PackLevels returns the indexes in f.Levels of the levels in the pack id.
func (f *LevelFile) PackLevels(id string) []int {
	var out []int
	for i := range f.Levels {
		if f.Levels[i].Pack == id {
			out = append(out, i)
		}
	}
	return out
}

// Validate reports the first problem with l: a bad ID or name, star thresholds out of order, a body or joint the rules refuse, two bodies with one ID, or no target.
func (l *Level) Validate(t *Tuning) error {
	if !namePattern.MatchString(l.ID) {
		return fmt.Errorf("id %q: use lower-case letters, digits and -, starting with a letter", l.ID)
	}
	if strings.TrimSpace(l.Name) == "" {
		return fmt.Errorf("%s: no name", l.ID)
	}
	if l.Stars.Three < 1 || l.Stars.Two < l.Stars.Three || l.Launches < l.Stars.Two {
		return fmt.Errorf("%s: want 1 <= stars.three (%d) <= stars.two (%d) <= launches (%d)", l.ID, l.Stars.Three, l.Stars.Two, l.Launches)
	}
	ids := map[string]*Body{}
	targets := 0
	for i := range l.Bodies {
		b := &l.Bodies[i]
		if err := b.validate(t); err != nil {
			return fmt.Errorf("%s: body %d: %w", l.ID, i+1, err)
		}
		if b.ID != "" {
			if ids[b.ID] != nil {
				return fmt.Errorf("%s: body id %q is used twice", l.ID, b.ID)
			}
			ids[b.ID] = b
		}
		if b.Target {
			targets++
		}
	}
	if targets == 0 {
		return fmt.Errorf("%s: no targets", l.ID)
	}
	for i, j := range l.Joints {
		if err := j.validate(ids); err != nil {
			return fmt.Errorf("%s: joint %d: %w", l.ID, i+1, err)
		}
	}
	return nil
}

func (b *Body) validate(t *Tuning) error {
	if b.ID != "" && !namePattern.MatchString(b.ID) {
		return fmt.Errorf("id %q: use lower-case letters, digits and -, starting with a letter", b.ID)
	}
	if len(b.At) != 2 {
		return fmt.Errorf("at holds %d numbers, want [x, y]", len(b.At))
	}
	if len(b.Size) != 2 || b.Size[0] <= 0 || b.Size[1] <= 0 {
		return fmt.Errorf("size %v: want [width, height], both positive", b.Size)
	}
	switch b.Shape {
	case shapeBox, shapeWedge:
	case shapeBall:
		if b.Size[0] != b.Size[1] {
			return fmt.Errorf("a ball's size %v must be its diameter twice", b.Size)
		}
		if b.Angle != 0 {
			return errors.New("a ball has no angle")
		}
	default:
		return fmt.Errorf("shape %q: want box, wedge or ball", b.Shape)
	}
	if b.Angle < -180 || b.Angle > 180 {
		return fmt.Errorf("angle %d must be from -180 to 180", b.Angle)
	}
	w := t.World
	if b.At[0] < 0 || b.At[0] > w.Width || b.At[1] < 0 || b.At[1] > w.GroundY {
		return fmt.Errorf("at %v is off the stage", b.At)
	}
	if t.Material(b.Material) == nil {
		return fmt.Errorf("material %q is not in physics.yaml", b.Material)
	}
	if b.Target && b.Fixed {
		return errors.New("a target cannot be fixed")
	}
	if b.Target && b.Shape != shapeBall {
		return errors.New("a target must be a ball")
	}
	return nil
}

func (j *Joint) validate(ids map[string]*Body) error {
	a, b := ids[j.A], ids[j.B]
	switch {
	case a == nil:
		return fmt.Errorf("a %q names no body", j.A)
	case b == nil:
		return fmt.Errorf("b %q names no body", j.B)
	case a == b:
		return errors.New("a and b are the same body")
	case a.Fixed && b.Fixed:
		return errors.New("a and b are both fixed")
	case len(j.At) != 2:
		return fmt.Errorf("at holds %d numbers, want [x, y]", len(j.At))
	case !(j.BreakForce >= 0):
		return errors.New("breakForce must be 0 or more")
	}
	switch j.Kind {
	case jointDistance:
		if len(j.To) != 2 {
			return fmt.Errorf("a distance joint's to holds %d numbers, want [x, y]", len(j.To))
		}
		if j.At[0] == j.To[0] && j.At[1] == j.To[1] {
			return errors.New("a distance joint's anchors are at one point")
		}
	case jointRevolute:
		if len(j.To) != 0 {
			return errors.New("a revolute joint pins at at alone; remove to")
		}
	default:
		return fmt.Errorf("kind %q: want distance or revolute", j.Kind)
	}
	return nil
}

// StarsFor returns the stars a win after launches earns: 3 at par or better, 2 within Stars.Two and 1 otherwise.
func (l *Level) StarsFor(launches int) int {
	switch {
	case launches <= l.Stars.Three:
		return 3
	case launches <= l.Stars.Two:
		return 2
	default:
		return 1
	}
}

// Targets returns how many of l's bodies are targets.
func (l *Level) Targets() int {
	n := 0
	for _, b := range l.Bodies {
		if b.Target {
			n++
		}
	}
	return n
}
