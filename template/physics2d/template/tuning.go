package main

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"math"
	"regexp"

	"go.yaml.in/yaml/v3"
)

// TuningVersion is the version of the physics.yaml format this game reads and writes.
const TuningVersion = 1

// physicsYAML is the world's tuning and the materials the levels build with.
//
//go:embed physics.yaml
var physicsYAML []byte

// Physics is the game's parsed physics.yaml.
var Physics = MustParseTuning(physicsYAML)

// Tuning is physics.yaml: the world, the slingshot, the projectile and the materials blocks and targets are made of. Distances are world units, the pixels of a 1600 by 900 stage the view scales to fit; speeds are units per second.
type Tuning struct {
	// Version is the format version, TuningVersion.
	Version int `yaml:"version"`
	// World holds the stage's size, its gravity and the fixed simulation step.
	World WorldTuning `yaml:"world"`
	// Slingshot holds where the pouch is and how far and how hard it launches.
	Slingshot SlingshotTuning `yaml:"slingshot"`
	// Projectile is the ball the slingshot launches.
	Projectile ProjectileTuning `yaml:"projectile"`
	// Materials are what blocks and targets are made of, named by levels.yaml.
	Materials []Material `yaml:"materials"`
}

// WorldTuning is the stage and its simulation.
type WorldTuning struct {
	// Width and Height are the stage's size; the view letterboxes it.
	Width  int `yaml:"width"`
	Height int `yaml:"height"`
	// GroundY is the top of the ground, which runs the stage's width.
	GroundY int `yaml:"groundY"`
	// Gravity is the downward acceleration of every body and of the trajectory preview.
	Gravity float64 `yaml:"gravity"`
	// StepRate is the fixed simulation steps per second: RigidWorld.Step always advances 1/StepRate of a second, never the frame's time, so a level plays the same on every device.
	StepRate int `yaml:"stepRate"`
	// Substeps is the solver substeps of each step.
	Substeps int `yaml:"substeps"`
	// SettleSteps is the most steps the world may take to come to rest after a load or a launch; once it rests, or after this many steps, the next launch is allowed.
	SettleSteps int `yaml:"settleSteps"`
}

// SlingshotTuning is the slingshot.
type SlingshotTuning struct {
	// X and Y are the pouch's center at rest, where the projectile starts.
	X int `yaml:"x"`
	Y int `yaml:"y"`
	// MaxPull is how far the pouch stretches; a pull this long launches at full power.
	MaxPull float64 `yaml:"maxPull"`
	// LaunchSpeed is the projectile's speed at full power.
	LaunchSpeed float64 `yaml:"launchSpeed"`
	// GrabRadius is how near the pouch a drag must start to take it.
	GrabRadius float64 `yaml:"grabRadius"`
}

// ProjectileTuning is the launched ball.
type ProjectileTuning struct {
	// Radius is the ball's radius.
	Radius int `yaml:"radius"`
	// Density, Friction and Restitution are as a Material's.
	Density     float64 `yaml:"density"`
	Friction    float64 `yaml:"friction"`
	Restitution float64 `yaml:"restitution"`
}

// Material is what a block or target is made of.
type Material struct {
	// Name is how levels.yaml names it: lower-case letters, digits and -.
	Name string `yaml:"name"`
	// Density is mass per thousand square units of area.
	Density float64 `yaml:"density"`
	// Friction and Restitution are the physics.RigidBody fields of the same names.
	Friction    float64 `yaml:"friction"`
	Restitution float64 `yaml:"restitution"`
	// BreakSpeed is the impact speed, ContactEvent.ApproachSpeed, that breaks a piece of it; 0 never breaks.
	BreakSpeed float64 `yaml:"breakSpeed"`
	// Points is the score for breaking a piece, or for clearing a target made of it.
	Points int `yaml:"points"`
}

var namePattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// ParseTuning decodes and validates physics.yaml, refusing unknown fields and any version but TuningVersion.
func ParseTuning(data []byte) (*Tuning, error) {
	var t Tuning
	if err := decodeStrict(data, &t); err != nil {
		return nil, fmt.Errorf("physics: %w", err)
	}
	if err := t.Validate(); err != nil {
		return nil, err
	}
	return &t, nil
}

// MustParseTuning is ParseTuning for the file the game embeds, which its tests check, so it panics on an error.
func MustParseTuning(data []byte) *Tuning {
	t, err := ParseTuning(data)
	if err != nil {
		panic(err)
	}
	return t
}

// EncodeTuning writes t in the canonical form physics.yaml is kept in. ParseTuning of the result gives t back.
func EncodeTuning(t *Tuning) ([]byte, error) {
	if err := t.Validate(); err != nil {
		return nil, err
	}
	return encodeYAML(t)
}

// Validate reports the first problem with t: a wrong version, a size, step or speed that is not positive, a slingshot off the stage, or a material with a bad name, a duplicate name or a value out of range.
func (t *Tuning) Validate() error {
	if t.Version != TuningVersion {
		return fmt.Errorf("physics: version %d, want %d", t.Version, TuningVersion)
	}
	w := t.World
	switch {
	case w.Width <= 0 || w.Height <= 0:
		return fmt.Errorf("physics: world size %dx%d must be positive", w.Width, w.Height)
	case w.GroundY <= 0 || w.GroundY >= w.Height:
		return fmt.Errorf("physics: world.groundY %d must be inside the stage's height %d", w.GroundY, w.Height)
	case !positive(w.Gravity):
		return fmt.Errorf("physics: world.gravity %v must be positive", w.Gravity)
	case w.StepRate < 10 || w.StepRate > 480:
		return fmt.Errorf("physics: world.stepRate %d must be from 10 to 480", w.StepRate)
	case w.Substeps < 1 || w.Substeps > 16:
		return fmt.Errorf("physics: world.substeps %d must be from 1 to 16", w.Substeps)
	case w.SettleSteps < 1:
		return fmt.Errorf("physics: world.settleSteps %d must be positive", w.SettleSteps)
	}
	s := t.Slingshot
	switch {
	case s.X <= 0 || s.X >= w.Width || s.Y <= 0 || s.Y >= w.GroundY:
		return fmt.Errorf("physics: slingshot (%d, %d) must be on the stage, above the ground", s.X, s.Y)
	case !positive(s.MaxPull) || !positive(s.LaunchSpeed) || !positive(s.GrabRadius):
		return errors.New("physics: slingshot.maxPull, launchSpeed and grabRadius must be positive")
	}
	p := t.Projectile
	if p.Radius <= 0 || !positive(p.Density) || !unit(p.Friction) || !unit(p.Restitution) {
		return errors.New("physics: projectile needs a positive radius and density, and friction and restitution from 0 to 1")
	}
	if len(t.Materials) == 0 {
		return errors.New("physics: no materials")
	}
	seen := map[string]bool{}
	for i, m := range t.Materials {
		switch {
		case !namePattern.MatchString(m.Name):
			return fmt.Errorf("physics: material %d: name %q: use lower-case letters, digits and -, starting with a letter", i+1, m.Name)
		case seen[m.Name]:
			return fmt.Errorf("physics: material %q is defined twice", m.Name)
		case !positive(m.Density):
			return fmt.Errorf("physics: material %q: density must be positive", m.Name)
		case !unit(m.Friction) || !unit(m.Restitution):
			return fmt.Errorf("physics: material %q: friction and restitution must be from 0 to 1", m.Name)
		case !(m.BreakSpeed >= 0) || math.IsInf(m.BreakSpeed, 0):
			return fmt.Errorf("physics: material %q: breakSpeed must be 0 or more", m.Name)
		case m.Points < 0:
			return fmt.Errorf("physics: material %q: points must be 0 or more", m.Name)
		}
		seen[m.Name] = true
	}
	return nil
}

// Material returns the material named name, or nil.
func (t *Tuning) Material(name string) *Material {
	for i := range t.Materials {
		if t.Materials[i].Name == name {
			return &t.Materials[i]
		}
	}
	return nil
}

func positive(v float64) bool { return v > 0 && !math.IsInf(v, 0) }

func unit(v float64) bool { return v >= 0 && v <= 1 }

// decodeStrict decodes the single YAML document in data into v, refusing unknown fields.
func decodeStrict(data []byte, v any) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(v); err != nil {
		if errors.Is(err, io.EOF) {
			return errors.New("the file is empty")
		}
		return err
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("the file holds more than one document")
	}
	return nil
}

// encodeYAML writes v with fields in declaration order and two-space indents.
func encodeYAML(v any) ([]byte, error) {
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}
