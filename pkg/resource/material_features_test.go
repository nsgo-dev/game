package resource_test

import (
	"errors"
	"testing"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/resource"
)

// featureHeader is the schema comment Encode writes first.
const featureHeader = "# yaml-language-server: $schema=https://nsgo.games/schemas/resource.v1.json\n"

func TestMaterialFeaturesRoundTrip(t *testing.T) {
	for _, tc := range []struct{ name, yaml string }{
		{"rim", featureHeader + "type: material\nversion: 1\nname: Velvet\nbaseColor: '#7a1f3d'\nroughness: 0.7\nrim:\n  amount: 0.8\n  tint: 0.3\n"},
		{"backlight", featureHeader + "type: material\nversion: 1\nname: Leaf\nbaseColor: '#3f8f2f'\nroughness: 0.6\ndoubleSided: true\nbacklight:\n  color: '#b8ff66'\n"},
		{"backlight strength zero", featureHeader + "type: material\nversion: 1\nbacklight:\n  color: '#ff9966'\n  strength: 0\n"},
		{"anisotropy", featureHeader + "type: material\nversion: 1\nname: Brushed\nmetallic: 1\nroughness: 0.35\nanisotropy:\n  strength: -0.8\n  rotation: 1.5707964\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, err := resource.ParseAs[*resource.Material]([]byte(tc.yaml))
			if err != nil {
				t.Fatal(err)
			}
			out, err := resource.Encode(m)
			if err != nil {
				t.Fatal(err)
			}
			if string(out) != tc.yaml {
				t.Fatalf("round trip changed the file:\n got: %q\nwant: %q", out, tc.yaml)
			}
		})
	}
}

func TestMaterialFeaturesRefusedWithShader(t *testing.T) {
	for _, tc := range []struct{ extra, field string }{
		{"rim:\n  amount: 0.5\n", "rim"},
		{"backlight:\n  color: '#ffffff'\n", "backlight"},
		{"backlight:\n  strength: 0\n", "backlight"},
		{"anisotropy:\n  rotation: 1\n", "anisotropy"},
	} {
		t.Run(tc.field, func(t *testing.T) {
			_, err := resource.Parse([]byte("type: material\nversion: 1\nshader: shaders/hit.wgsl\n" + tc.extra))
			var le *loaderr.Error
			if !errors.As(err, &le) || le.Field != tc.field {
				t.Fatalf("Parse error = %v, want a *loaderr.Error for field %s", err, tc.field)
			}
		})
	}
}

func TestMaterialFeaturesRefuseOutOfRange(t *testing.T) {
	for _, tc := range []struct{ name, extra, field string }{
		{"rim amount above 1", "rim:\n  amount: 1.5\n", "rim.amount"},
		{"negative rim amount", "rim:\n  amount: -0.1\n", "rim.amount"},
		{"NaN rim amount", "rim:\n  amount: .nan\n", "rim.amount"},
		{"rim tint above 1", "rim:\n  tint: 2\n", "rim.tint"},
		{"negative rim tint", "rim:\n  tint: -1\n", "rim.tint"},
		{"invalid backlight color", "backlight:\n  color: notacolor\n", "backlight.color"},
		{"negative backlight strength", "backlight:\n  strength: -1\n", "backlight.strength"},
		{"infinite backlight strength", "backlight:\n  strength: .inf\n", "backlight.strength"},
		{"anisotropy strength above 1", "anisotropy:\n  strength: 1.1\n", "anisotropy.strength"},
		{"anisotropy strength below -1", "anisotropy:\n  strength: -1.1\n", "anisotropy.strength"},
		{"NaN anisotropy strength", "anisotropy:\n  strength: .nan\n", "anisotropy.strength"},
		{"NaN anisotropy rotation", "anisotropy:\n  rotation: .nan\n", "anisotropy.rotation"},
		{"infinite anisotropy rotation", "anisotropy:\n  rotation: -.inf\n", "anisotropy.rotation"},
		{"unknown rim field", "rim:\n  power: 2\n", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := resource.Parse([]byte("type: material\nversion: 1\n" + tc.extra))
			if err == nil {
				t.Fatal("Parse accepted an invalid feature setting")
			}
			if tc.field == "" {
				return
			}
			var le *loaderr.Error
			if !errors.As(err, &le) || le.Field != tc.field {
				t.Fatalf("Parse error = %v, want a *loaderr.Error for field %s", err, tc.field)
			}
		})
	}
}
