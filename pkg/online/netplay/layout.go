package netplay

import (
	"bytes"
	"errors"
	"fmt"
	"slices"

	"go.yaml.in/yaml/v3"
)

// LayoutVersion is the version of the external entity layout schema.
const LayoutVersion = 1

type LayoutSyncMode string

// SyncMode is the short public name used by generated layout metadata.
type SyncMode = LayoutSyncMode

const (
	SyncAlways   LayoutSyncMode = "always"
	SyncOnChange LayoutSyncMode = "on_change"
	SyncSpawn    LayoutSyncMode = "spawn"
	SyncNever    LayoutSyncMode = "never"
)

type LayoutInterpolation string

// InterpolationMode is the short public name used by generated layout metadata.
type InterpolationMode = LayoutInterpolation

const (
	InterpolateNone   LayoutInterpolation = "none"
	InterpolateLinear LayoutInterpolation = "linear"
	InterpolateSlerp  LayoutInterpolation = "slerp"
	InterpolateAngle  LayoutInterpolation = "angle"
	InterpolateStep   LayoutInterpolation = "step"
)

type LayoutQuantization struct {
	Min  *float64 `yaml:"min,omitempty"`
	Max  *float64 `yaml:"max,omitempty"`
	Bits int      `yaml:"bits,omitempty"`
}

type LayoutField struct {
	Name        string              `yaml:"name"`
	Type        string              `yaml:"type"`
	Quant       *LayoutQuantization `yaml:"quant,omitempty"`
	Sync        LayoutSyncMode      `yaml:"sync,omitempty"`
	Interpolate LayoutInterpolation `yaml:"interpolate,omitempty"`
	Every       uint32              `yaml:"every,omitempty"`
}

// FieldLayout is the public name used by generated layout metadata.
type FieldLayout = LayoutField

type EntityLayout struct {
	Kind   uint32        `yaml:"kind"`
	Name   string        `yaml:"name"`
	Fields []LayoutField `yaml:"fields"`
}

type LayoutDocument struct {
	Version int            `yaml:"version"`
	Layouts []EntityLayout `yaml:"layouts"`
}

func (d *LayoutDocument) Validate() error {
	if d == nil || d.Version != LayoutVersion {
		return fmt.Errorf("netplay: layout version must be %d", LayoutVersion)
	}
	kinds := make(map[uint32]struct{}, len(d.Layouts))
	names := make(map[string]struct{}, len(d.Layouts))
	for _, layout := range d.Layouts {
		if layout.Name == "" || layout.Kind == 0 || len(layout.Fields) == 0 {
			return errors.New("netplay: layout requires non-zero kind, name, and fields")
		}
		if _, ok := kinds[layout.Kind]; ok {
			return fmt.Errorf("netplay: duplicate layout kind %d", layout.Kind)
		}
		if _, ok := names[layout.Name]; ok {
			return fmt.Errorf("netplay: duplicate layout name %q", layout.Name)
		}
		kinds[layout.Kind], names[layout.Name] = struct{}{}, struct{}{}
		fields := make(map[string]struct{}, len(layout.Fields))
		for _, field := range layout.Fields {
			if field.Name == "" || field.Type == "" {
				return errors.New("netplay: layout field requires name and type")
			}
			if _, ok := fields[field.Name]; ok {
				return fmt.Errorf("netplay: duplicate field %q in layout %q", field.Name, layout.Name)
			}
			fields[field.Name] = struct{}{}
			if field.Quant != nil && (field.Quant.Bits < 1 || field.Quant.Bits > 32) {
				return fmt.Errorf("netplay: field %q quant bits must be in 1..32", field.Name)
			}
			switch field.Sync {
			case "", SyncAlways, SyncOnChange, SyncSpawn, SyncNever:
			default:
				return fmt.Errorf("netplay: field %q has unknown sync mode %q", field.Name, field.Sync)
			}
			switch field.Interpolate {
			case "", InterpolateNone, InterpolateLinear, InterpolateSlerp, InterpolateAngle, InterpolateStep:
			default:
				return fmt.Errorf("netplay: field %q has unknown interpolation %q", field.Name, field.Interpolate)
			}
		}
	}
	return nil
}

func ParseLayoutYAML(data []byte) (*LayoutDocument, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var doc LayoutDocument
	if err := dec.Decode(&doc); err != nil {
		return nil, err
	}
	if err := doc.Validate(); err != nil {
		return nil, err
	}
	return &doc, nil
}

func EncodeLayoutYAML(doc *LayoutDocument) ([]byte, error) {
	if err := doc.Validate(); err != nil {
		return nil, err
	}
	return yaml.Marshal(doc)
}

func (d *LayoutDocument) Layout(kind uint32) (EntityLayout, bool) {
	if d == nil {
		return EntityLayout{}, false
	}
	i := slices.IndexFunc(d.Layouts, func(layout EntityLayout) bool { return layout.Kind == kind })
	if i < 0 {
		return EntityLayout{}, false
	}
	return d.Layouts[i], true
}
