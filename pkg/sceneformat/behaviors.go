package sceneformat

import (
	"bytes"
	"fmt"
	"io"

	"go.yaml.in/yaml/v3"
)

// BehaviorConfig is the shared, versioned configuration for input-driven scene behaviors (#1752).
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
	case PlatformComponentName, EightDirectionComponentName, TileMovementComponentName,
		CarComponentName, DragDropComponentName, TurretComponentName,
		LineOfSightComponentName, PathAgentComponentName:
	default:
		return fmt.Errorf("sceneformat: unknown behavior %q", c.Kind)
	}
	for _, v := range []float32{c.MaxSpeed, c.Acceleration, c.Deceleration, c.TileSize, c.Range, c.RotateSpeed, c.FireRate} {
		if !finiteFloat32(v) {
			return fmt.Errorf("sceneformat: behavior %q has a non-finite numeric setting", c.Kind)
		}
		if v < 0 {
			return fmt.Errorf("sceneformat: behavior %q has a negative numeric setting", c.Kind)
		}
	}
	if c.Kind == EightDirectionComponentName && c.Directions != 4 && c.Directions != 8 {
		return fmt.Errorf("sceneformat: eight_direction directions must be 4 or 8")
	}
	if c.Kind == TileMovementComponentName && c.TileSize <= 0 {
		return fmt.Errorf("sceneformat: tile_movement tileSize must be positive")
	}
	return nil
}

// InputBehaviorComponent returns the schema (fields, events, and handlers) for one of the eight built-in input-driven controller components.
func InputBehaviorComponent(name string) (ComponentType, bool) {
	switch name {
	case PlatformComponentName:
		return PlatformComponent(), true
	case EightDirectionComponentName:
		return EightDirectionComponent(), true
	case TileMovementComponentName:
		return TileMovementComponent(), true
	case CarComponentName:
		return CarComponent(), true
	case DragDropComponentName:
		return DragDropComponent(), true
	case TurretComponentName:
		return TurretComponent(), true
	case LineOfSightComponentName:
		return LineOfSightComponent(), true
	case PathAgentComponentName:
		return PathAgentComponent(), true
	default:
		return ComponentType{}, false
	}
}

// InputBehaviorComponentNames lists the input-driven controller components InputBehaviorComponent knows, in registration order.
func InputBehaviorComponentNames() []string {
	return []string{
		PlatformComponentName,
		EightDirectionComponentName,
		TileMovementComponentName,
		CarComponentName,
		DragDropComponentName,
		TurretComponentName,
		LineOfSightComponentName,
		PathAgentComponentName,
	}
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
