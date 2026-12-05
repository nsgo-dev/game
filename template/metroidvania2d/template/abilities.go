package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// abilitiesVersion is the version of data/abilities.yaml this game reads and writes.
const abilitiesVersion = 1

// abilityIDPattern is what an ability's id may be: lower-case letters, digits and _, starting with a letter, as gates name it in their requires property.
var abilityIDPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// abilitiesDoc is data/abilities.yaml: each ability the player can find, the scene object that grants it, and the moves it enables.
type abilitiesDoc struct {
	// Version is the file's version, abilitiesVersion.
	Version int `yaml:"version"`
	// Abilities are the abilities, in the order the pause screen lists them.
	Abilities []abilityDoc `yaml:"abilities"`
}

// abilityDoc is one ability of data/abilities.yaml.
type abilityDoc struct {
	// ID names the ability: gates name it in their requires property and saves list it.
	ID string `yaml:"id"`
	// Name is the ability's display name in English; strings/ holds it in every language under ability.<id>.
	Name string `yaml:"name"`
	// Pickup is the id of the scene object of kind ability that grants it.
	Pickup string `yaml:"pickup"`
	// Enables holds the moves holding the ability turns on.
	Enables moves `yaml:"enables"`
}

// moves are the movement abilities the template adds on top of platformer.Controller, which has neither: air jumps and a dash. The zero value enables nothing. Holding several abilities adds their air jumps and takes the largest of every other field.
type moves struct {
	// AirJumps is how many jumps the player has in the air before landing or touching a wall again.
	AirJumps int `yaml:"air_jumps,omitempty"`
	// AirJumpSpeed is the upward speed of an air jump, in points per second.
	AirJumpSpeed float32 `yaml:"air_jump_speed,omitempty"`
	// DashSpeed is the horizontal speed of a dash, in points per second; a dash ignores gravity, breaks cracked walls and crosses gaps.
	DashSpeed float32 `yaml:"dash_speed,omitempty"`
	// DashTime is how long a dash lasts.
	DashTime duration `yaml:"dash_time,omitempty"`
	// DashCooldown is how long after a dash starts before the next one may.
	DashCooldown duration `yaml:"dash_cooldown,omitempty"`
}

// duration is a time.Duration written as Go writes one, such as 180ms.
type duration time.Duration

// MarshalYAML writes d as Go's duration text.
func (d duration) MarshalYAML() (any, error) { return time.Duration(d).String(), nil }

// UnmarshalYAML reads Go's duration text, such as 180ms.
func (d *duration) UnmarshalYAML(n *yaml.Node) error {
	var s string
	if err := n.Decode(&s); err != nil {
		return err
	}
	v, err := time.ParseDuration(s)
	if err != nil {
		return fmt.Errorf("line %d: %w", n.Line, err)
	}
	*d = duration(v)
	return nil
}

// add returns m with o's moves added: air jumps add up and every other field takes the larger value.
func (m moves) add(o moves) moves {
	return moves{
		AirJumps:     m.AirJumps + o.AirJumps,
		AirJumpSpeed: max(m.AirJumpSpeed, o.AirJumpSpeed),
		DashSpeed:    max(m.DashSpeed, o.DashSpeed),
		DashTime:     max(m.DashTime, o.DashTime),
		DashCooldown: max(m.DashCooldown, o.DashCooldown),
	}
}

// validate reports a move that is negative, an air jump without a speed or a dash without a speed and a time.
func (m moves) validate() error {
	switch {
	case m.AirJumps < 0 || m.AirJumps > 9:
		return fmt.Errorf("air_jumps %d is outside 0 to 9", m.AirJumps)
	case m.AirJumpSpeed < 0 || m.DashSpeed < 0 || m.DashTime < 0 || m.DashCooldown < 0:
		return errors.New("moves cannot be negative")
	case m.AirJumps > 0 && m.AirJumpSpeed == 0:
		return errors.New("air_jumps needs an air_jump_speed")
	case (m.DashSpeed > 0) != (m.DashTime > 0):
		return errors.New("a dash needs both dash_speed and dash_time")
	case m == (moves{}):
		return errors.New("enables no move")
	}
	return nil
}

// parseAbilities reads data/abilities.yaml, refusing unknown fields, a version other than abilitiesVersion and the problems validate reports.
func parseAbilities(data []byte) (*abilitiesDoc, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var doc abilitiesDoc
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, errors.New("more than one YAML document")
	}
	if err := doc.validate(); err != nil {
		return nil, err
	}
	return &doc, nil
}

// encodeAbilities writes doc as parseAbilities reads it, in a fixed order with two-space indents, so a file that is already canonical is written byte for byte.
func encodeAbilities(doc *abilitiesDoc) ([]byte, error) {
	if err := doc.validate(); err != nil {
		return nil, err
	}
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

// validate reports the first way doc breaks the format's rules.
func (doc *abilitiesDoc) validate() error {
	if doc.Version != abilitiesVersion {
		return fmt.Errorf("version %d, want %d", doc.Version, abilitiesVersion)
	}
	if len(doc.Abilities) == 0 {
		return errors.New("no abilities")
	}
	ids, pickups := map[string]bool{}, map[string]bool{}
	for i, a := range doc.Abilities {
		switch {
		case !abilityIDPattern.MatchString(a.ID):
			return fmt.Errorf("abilities[%d]: id %q is not lower-case letters, digits and _ starting with a letter", i, a.ID)
		case ids[a.ID]:
			return fmt.Errorf("abilities[%d]: id %q is listed twice", i, a.ID)
		case strings.TrimSpace(a.Name) == "":
			return fmt.Errorf("ability %s: no name", a.ID)
		case strings.TrimSpace(a.Pickup) == "":
			return fmt.Errorf("ability %s: no pickup", a.ID)
		case pickups[a.Pickup]:
			return fmt.Errorf("ability %s: pickup %q grants another ability too", a.ID, a.Pickup)
		}
		if err := a.Enables.validate(); err != nil {
			return fmt.Errorf("ability %s: %w", a.ID, err)
		}
		ids[a.ID], pickups[a.Pickup] = true, true
	}
	return nil
}

// ability returns the ability called id, or nil.
func (doc *abilitiesDoc) ability(id string) *abilityDoc {
	for i := range doc.Abilities {
		if doc.Abilities[i].ID == id {
			return &doc.Abilities[i]
		}
	}
	return nil
}

// byPickup returns the ability the scene object pickup grants, or nil.
func (doc *abilitiesDoc) byPickup(pickup string) *abilityDoc {
	for i := range doc.Abilities {
		if doc.Abilities[i].Pickup == pickup {
			return &doc.Abilities[i]
		}
	}
	return nil
}
