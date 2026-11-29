package sceneformat

import (
	"fmt"
	"math"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
)

// ParameterType is the declared type of a reusable scene parameter.
type ParameterType string

const (
	// ParameterFloat is a finite number.
	ParameterFloat ParameterType = "float"
	// ParameterInt is a whole number.
	ParameterInt ParameterType = "int"
	// ParameterBool is true or false.
	ParameterBool ParameterType = "bool"
	// ParameterString is a non-empty string.
	ParameterString ParameterType = "string"
	// ParameterColor is a CSS color string parsed with core.ParseColor.
	ParameterColor ParameterType = "color"
	// ParameterVec2 is a sequence of two numbers.
	ParameterVec2 ParameterType = "vec2"
	// ParameterVec3 is a sequence of three numbers.
	ParameterVec3 ParameterType = "vec3"
	// ParameterAsset is a slash-separated path from the project root to an asset file.
	ParameterAsset ParameterType = "asset"
)

// SceneParameter declares a value exposed by a reusable scene (SceneDoc.Parameters).
type SceneParameter struct {
	// Name identifies the parameter; unique within the scene and not blank.
	Name string `yaml:"name" schema:"required,minLength=1"`
	// Type is the parameter's type, one of the Parameter constants.
	Type ParameterType `yaml:"type" schema:"required,enum=float|int|bool|string|color|vec2|vec3|asset"`
	// Default is the value an instance gets when it supplies none; it must have Type.
	Default any `yaml:"default" schema:"required"`
	// Description tells an author what the parameter changes.
	Description string `yaml:"description,omitempty"`
	// Bind lists the fields the parameter supplies; at least one.
	Bind []ParameterBinding `yaml:"bind" schema:"required,minItems=1"`
}

// ParameterBinding identifies a field supplied by a scene parameter.
type ParameterBinding struct {
	// Object is the ID of an object in the same scene.
	Object string `yaml:"object" schema:"required,minLength=1"`
	// Component optionally names the object's component that holds Field.
	Component string `yaml:"component,omitempty"`
	// Property optionally names the object's property that holds Field.
	Property string `yaml:"property,omitempty"`
	// Field is the name of the field the parameter supplies.
	Field string `yaml:"field" schema:"required,minLength=1"`
}

func validateSceneParameters(doc *SceneDoc) error {
	seen := make(map[string]struct{}, len(doc.Parameters))
	objects := make(map[string]struct{})
	for i := range doc.Layers {
		WalkObjects(doc.Layers[i].Objects, func(o, _ *ObjectDoc) bool { objects[o.ID] = struct{}{}; return true })
	}
	for i := range doc.Parameters {
		p := &doc.Parameters[i]
		base := []string{"parameters", fmt.Sprint(i)}
		if strings.TrimSpace(p.Name) == "" {
			return fieldErr(at(base, "name"), "sceneformat: parameter name is required")
		}
		if _, ok := seen[p.Name]; ok {
			return fieldErr(at(base, "name"), "sceneformat: duplicate parameter name %q", p.Name)
		}
		seen[p.Name] = struct{}{}
		if !p.Type.valid() {
			return fieldErr(at(base, "type"), "sceneformat: invalid parameter type %q", p.Type)
		}
		if err := validateParameterValue(p.Type, p.Default); err != nil {
			return fieldErr(at(base, "default"), "sceneformat: parameter %q: %w", p.Name, err)
		}
		if len(p.Bind) == 0 {
			return fieldErr(at(base, "bind"), "sceneformat: parameter %q must bind at least one field", p.Name)
		}
		for j, b := range p.Bind {
			if strings.TrimSpace(b.Object) == "" || strings.TrimSpace(b.Field) == "" {
				return fieldErr(at(base, "bind", fmt.Sprint(j)), "sceneformat: parameter %q binding needs object and field", p.Name)
			}
			if _, ok := objects[b.Object]; !ok {
				return fieldErr(at(base, "bind", fmt.Sprint(j), "object"), "sceneformat: parameter %q binds missing object %q", p.Name, b.Object)
			}
		}
	}
	return nil
}

func (t ParameterType) valid() bool {
	switch t {
	case ParameterFloat, ParameterInt, ParameterBool, ParameterString, ParameterColor, ParameterVec2, ParameterVec3, ParameterAsset:
		return true
	default:
		return false
	}
}

func validateParameterValue(t ParameterType, value any) error {
	switch t {
	case ParameterFloat:
		if n, ok := number(value); ok && math.IsNaN(n) == false && math.IsInf(n, 0) == false {
			return nil
		}
	case ParameterInt:
		switch n := value.(type) {
		case int, int32, int64:
			return nil
		case uint, uint32, uint64:
			return nil
		case float32:
			if float32(int64(n)) == n {
				return nil
			}
		case float64:
			if float64(int64(n)) == n {
				return nil
			}
		}
	case ParameterBool:
		if _, ok := value.(bool); ok {
			return nil
		}
	case ParameterString:
		if s, ok := value.(string); ok && strings.TrimSpace(s) != "" {
			return nil
		}
	case ParameterColor:
		if s, ok := value.(string); ok {
			if _, err := core.ParseColor(s); err != nil {
				return fmt.Errorf("default %q is not a color: %w", s, err)
			}
			return nil
		}
	case ParameterAsset:
		if s, ok := value.(string); ok {
			if !validFilePath(s) {
				return fmt.Errorf("default %q must be a slash-separated path relative to the project root", s)
			}
			return nil
		}
	case ParameterVec2:
		if validVector(value, 2) {
			return nil
		}
	case ParameterVec3:
		if validVector(value, 3) {
			return nil
		}
	}
	return fmt.Errorf("default has the wrong type for %s", t)
}

func number(value any) (float64, bool) {
	switch n := value.(type) {
	case int:
		return float64(n), true
	case int32:
		return float64(n), true
	case int64:
		return float64(n), true
	case uint:
		return float64(n), true
	case uint32:
		return float64(n), true
	case uint64:
		return float64(n), true
	case float32:
		return float64(n), true
	case float64:
		return n, true
	default:
		return 0, false
	}
}

func validVector(value any, size int) bool {
	items, ok := value.([]any)
	if !ok || len(items) != size {
		return false
	}
	for _, item := range items {
		if _, ok := number(item); !ok {
			return false
		}
	}
	return true
}
