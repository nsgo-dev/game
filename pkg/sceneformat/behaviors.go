package sceneformat

import (
	"bytes"
	"fmt"
	"io"

	"go.yaml.in/yaml/v3"
)

// BehaviorConfig is the shared, versioned configuration for input-driven scene behaviors (#1752). It only describes and validates settings; no runtime component steps these behaviors yet.
type BehaviorConfig struct {
	Version      int      `yaml:"version"`
	Kind         string   `yaml:"kind"`
	Axis         string   `yaml:"axis,omitempty"`
	MaxSpeed     float32  `yaml:"maxSpeed,omitempty"`
	Acceleration float32  `yaml:"acceleration,omitempty"`
	Deceleration float32  `yaml:"deceleration,omitempty"`
	Directions   int      `yaml:"directions,omitempty"`
	TileSize     float32  `yaml:"tileSize,omitempty"`
	Range        float32  `yaml:"range,omitempty"`
	RotateSpeed  float32  `yaml:"rotateSpeed,omitempty"`
	FireRate     float32  `yaml:"fireRate,omitempty"`
	Targets      []string `yaml:"targets,omitempty"`
}

// ParseBehaviorConfig decodes one behavior config from YAML, refusing unknown fields and trailing documents, and validates it.
func ParseBehaviorConfig(data []byte) (BehaviorConfig, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var c BehaviorConfig
	if err := dec.Decode(&c); err != nil {
		return BehaviorConfig{}, fmt.Errorf("sceneformat: decode behavior: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		if err == nil {
			return BehaviorConfig{}, fmt.Errorf("sceneformat: behavior: unexpected trailing YAML document")
		}
		return BehaviorConfig{}, fmt.Errorf("sceneformat: decode behavior: %w", err)
	}
	if err := c.Validate(); err != nil {
		return BehaviorConfig{}, err
	}
	return c, nil
}

// Validate checks a behavior config independently of a scene registry.
func (c BehaviorConfig) Validate() error {
	if c.Version != 1 {
		return fmt.Errorf("sceneformat: behavior %q has unsupported version %d", c.Kind, c.Version)
	}
	switch c.Kind {
	case "platform", "eight_direction", "tile_movement", "car", "drag_drop", "turret", "line_of_sight", "path_agent":
	default:
		return fmt.Errorf("sceneformat: unknown behavior %q", c.Kind)
	}
	if c.MaxSpeed < 0 || c.Acceleration < 0 || c.Deceleration < 0 || c.TileSize < 0 || c.Range < 0 || c.RotateSpeed < 0 || c.FireRate < 0 {
		return fmt.Errorf("sceneformat: behavior %q has a negative numeric setting", c.Kind)
	}
	if c.Kind == "eight_direction" && c.Directions != 4 && c.Directions != 8 {
		return fmt.Errorf("sceneformat: eight_direction directions must be 4 or 8")
	}
	if c.Kind == "tile_movement" && c.TileSize <= 0 {
		return fmt.Errorf("sceneformat: tile_movement tileSize must be positive")
	}
	return nil
}

// InputBehaviorComponent returns the schema for an input-driven controller component.
func InputBehaviorComponent(name string) (ComponentType, bool) {
	fields := map[string][]Field{
		"platform":        {{Name: "version", Kind: FieldInt, Default: 1}, {Name: "left", Kind: FieldString}, {Name: "right", Kind: FieldString}, {Name: "jump", Kind: FieldString}},
		"eight_direction": {{Name: "version", Kind: FieldInt, Default: 1}, {Name: "maxSpeed", Kind: FieldFloat, Default: 120}, {Name: "acceleration", Kind: FieldFloat, Default: 800}, {Name: "deceleration", Kind: FieldFloat, Default: 1000}, {Name: "directions", Kind: FieldInt, Default: 8}, {Name: "setAngle", Kind: FieldBool, Default: false}, {Name: "axis", Kind: FieldString}},
		"tile_movement":   {{Name: "version", Kind: FieldInt, Default: 1}, {Name: "tileSize", Kind: FieldFloat, Default: 16}, {Name: "speed", Kind: FieldFloat, Default: 8}, {Name: "axis", Kind: FieldString}, {Name: "tilemapLayer", Kind: FieldString}},
		"car":             {{Name: "version", Kind: FieldInt, Default: 1}, {Name: "maxSpeed", Kind: FieldFloat, Default: 200}, {Name: "acceleration", Kind: FieldFloat, Default: 300}, {Name: "steerSpeed", Kind: FieldFloat, Default: 180}, {Name: "drift", Kind: FieldFloat, Default: .2}, {Name: "axis", Kind: FieldString}},
		"drag_drop":       {{Name: "version", Kind: FieldInt, Default: 1}, {Name: "axes", Kind: FieldString, Default: "both", Enum: []string{"x", "y", "both"}}},
		"turret":          {{Name: "version", Kind: FieldInt, Default: 1}, {Name: "range", Kind: FieldFloat, Default: 160}, {Name: "rotateSpeed", Kind: FieldFloat, Default: 180}, {Name: "fireRate", Kind: FieldFloat, Default: 2}, {Name: "targets", Kind: FieldStringList}},
		"line_of_sight":   {{Name: "version", Kind: FieldInt, Default: 1}, {Name: "range", Kind: FieldFloat, Default: 200}, {Name: "coneOfView", Kind: FieldFloat, Default: 90}, {Name: "obstacles", Kind: FieldString}},
		"path_agent":      {{Name: "version", Kind: FieldInt, Default: 1}, {Name: "maxSpeed", Kind: FieldFloat, Default: 80}, {Name: "rotateObject", Kind: FieldBool, Default: true}},
	}
	f, ok := fields[name]
	if !ok {
		return ComponentType{}, false
	}
	return ComponentType{Name: name, Doc: "Input-driven controller behavior", Fields: f}, true
}

// InputBehaviorComponentNames lists the input-driven controller components InputBehaviorComponent knows, in registration order.
func InputBehaviorComponentNames() []string {
	return []string{"platform", "eight_direction", "tile_movement", "car", "drag_drop", "turret", "line_of_sight", "path_agent"}
}

// RegisterInputBehaviorComponents registers the schema of every input-driven controller component on reg. It is separate from RegisterBehaviorComponents, which registers the motion behaviors.
func RegisterInputBehaviorComponents(reg *ComponentRegistry) error {
	for _, n := range InputBehaviorComponentNames() {
		t, _ := InputBehaviorComponent(n)
		if err := reg.Register(t); err != nil {
			return err
		}
	}
	return nil
}
