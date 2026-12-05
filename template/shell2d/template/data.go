package main

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io"

	"go.yaml.in/yaml/v3"
)

// The game's data files, in data/: the arcade game's tuning and the credits page. The default key and controller bindings are game.yaml's input map.
var (
	//go:embed data/tuning.yaml
	tuningYAML []byte
	//go:embed data/credits.yaml
	creditsYAML []byte
)

// dataVersion is the version both data files declare; a file of another version is refused rather than read wrongly.
const dataVersion = 1

// tuning is data/tuning.yaml: the arena, the ship and how the falling stars and comets come.
type tuning struct {
	Version int `yaml:"version"`
	// Arena is the playfield's size in game points; game.yaml's display has the same size, so the canvas scales it to fit.
	Arena struct {
		Width  float64 `yaml:"width"`
		Height float64 `yaml:"height"`
	} `yaml:"arena"`
	// Ship is the line the ship flies along (its center's distance from the arena's top), how fast it moves in points a second and its radius for catching and colliding.
	Ship struct {
		Line   float64 `yaml:"line"`
		Speed  float64 `yaml:"speed"`
		Radius float64 `yaml:"radius"`
	} `yaml:"ship"`
	// Spawn is how often something falls, in seconds, shortening by intervalRamp a second of play down to minInterval, the chance it is a star rather than a comet, its falling speed in points a second, rising by fallRamp a second of play, and its radius.
	Spawn struct {
		Interval     float64 `yaml:"interval"`
		MinInterval  float64 `yaml:"minInterval"`
		IntervalRamp float64 `yaml:"intervalRamp"`
		StarChance   float64 `yaml:"starChance"`
		FallSpeed    float64 `yaml:"fallSpeed"`
		FallRamp     float64 `yaml:"fallRamp"`
		Radius       float64 `yaml:"radius"`
	} `yaml:"spawn"`
	// Score is what a caught star is worth.
	Score struct {
		Star int `yaml:"star"`
	} `yaml:"score"`
}

// check refuses tuning the game cannot play.
func (t *tuning) check() error {
	switch {
	case t.Version != dataVersion:
		return fmt.Errorf("version %d, want %d", t.Version, dataVersion)
	case t.Arena.Width <= 0 || t.Arena.Height <= 0:
		return errors.New("arena: width and height must be above 0")
	case t.Ship.Line <= 0 || t.Ship.Line >= t.Arena.Height:
		return errors.New("ship: line must lie inside the arena")
	case t.Ship.Speed <= 0 || t.Ship.Radius <= 0:
		return errors.New("ship: speed and radius must be above 0")
	case t.Spawn.Interval <= 0 || t.Spawn.MinInterval <= 0 || t.Spawn.MinInterval > t.Spawn.Interval:
		return errors.New("spawn: interval and minInterval must be above 0, minInterval no more than interval")
	case t.Spawn.IntervalRamp < 0 || t.Spawn.FallRamp < 0:
		return errors.New("spawn: intervalRamp and fallRamp must not be below 0")
	case t.Spawn.StarChance < 0 || t.Spawn.StarChance > 1:
		return errors.New("spawn: starChance must be from 0 to 1")
	case t.Spawn.FallSpeed <= 0 || t.Spawn.Radius <= 0:
		return errors.New("spawn: fallSpeed and radius must be above 0")
	case t.Score.Star <= 0:
		return errors.New("score: star must be above 0")
	}
	return nil
}

// localized is text keyed by locale, en required, as the credits write their titles and roles.
type localized map[string]string

// in returns the text for locale, its language's when the locale has a region or script, or English.
func (l localized) in(locale string) string {
	if s, ok := l[locale]; ok {
		return s
	}
	for i := len(locale) - 1; i > 0; i-- {
		if locale[i] == '-' {
			if s, ok := l[locale[:i]]; ok {
				return s
			}
		}
	}
	return l["en"]
}

// credits is data/credits.yaml: the credits page's groups, each with a title and the people or projects in it.
type credits struct {
	Version int           `yaml:"version"`
	Groups  []creditGroup `yaml:"groups"`
}

type creditGroup struct {
	Title   localized     `yaml:"title"`
	Entries []creditEntry `yaml:"entries"`
}

type creditEntry struct {
	Name string    `yaml:"name"`
	Role localized `yaml:"role"`
}

// check refuses credits with a missing English title or role, or a group without entries.
func (c *credits) check() error {
	if c.Version != dataVersion {
		return fmt.Errorf("version %d, want %d", c.Version, dataVersion)
	}
	for i, g := range c.Groups {
		if g.Title["en"] == "" {
			return fmt.Errorf("groups[%d]: title has no en", i)
		}
		if len(g.Entries) == 0 {
			return fmt.Errorf("groups[%d]: no entries", i)
		}
		for j, e := range g.Entries {
			if e.Name == "" || e.Role["en"] == "" {
				return fmt.Errorf("groups[%d].entries[%d]: name and role.en are required", i, j)
			}
		}
	}
	return nil
}

// decodeStrict decodes one YAML document into v, refusing unknown fields and trailing documents.
func decodeStrict(data []byte, v any) error {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(v); err != nil {
		return err
	}
	var extra yaml.Node
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("more than one document")
	}
	return nil
}

// encodeCanonical writes v as the data files are kept: block style, two-space indentation, fields in declaration order.
func encodeCanonical(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(2)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func parseTuning(data []byte) (*tuning, error) {
	var t tuning
	if err := decodeStrict(data, &t); err != nil {
		return nil, fmt.Errorf("data/tuning.yaml: %w", err)
	}
	if err := t.check(); err != nil {
		return nil, fmt.Errorf("data/tuning.yaml: %w", err)
	}
	return &t, nil
}

func parseCredits(data []byte) (*credits, error) {
	var c credits
	if err := decodeStrict(data, &c); err != nil {
		return nil, fmt.Errorf("data/credits.yaml: %w", err)
	}
	if err := c.check(); err != nil {
		return nil, fmt.Errorf("data/credits.yaml: %w", err)
	}
	return &c, nil
}

// gameTuning and gameCredits are the data files, read once at startup; a broken file stops the game with the file and the field.
var (
	gameTuning  = must(parseTuning(tuningYAML))
	gameCredits = must(parseCredits(creditsYAML))
)

func must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}
