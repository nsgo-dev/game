package resource_test

import (
	"errors"
	"testing"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/resource"
)

func TestMaterialMapsRoundTripAndValidation(t *testing.T) {
	data := []byte(`type: material
version: 1
baseColor: '#ffffff'
normalMap:
  texture: textures/wall_normal.png
  scale: 0.7
ormMap: textures/wall_orm.png
emissiveMap:
  texture: textures/runes.png
  strength: 2
alpha:
  mode: cutout
  cutoff: 0.5
cull: back
depth:
  write: auto
  test: true
uv:
  scale: [4, 4]
  offset: [0, 0]
  triplanar: true
filter: linearMipmap
repeat: true
vertexColors: true
shading: pbr
toon:
  bands: 3
  rim: 0.4
`)
	r, err := resource.ParseAs[*resource.Material](data)
	if err != nil {
		t.Fatal(err)
	}
	if r.NormalMap == nil || r.NormalMap.Texture != "textures/wall_normal.png" || r.Alpha.Mode != "cutout" || !r.UV.Triplanar {
		t.Fatalf("fields not decoded: %#v", r)
	}
	encoded, err := resource.Encode(r)
	if err != nil {
		t.Fatal(err)
	}
	r2, err := resource.ParseAs[*resource.Material](encoded)
	if err != nil {
		t.Fatal(err)
	}
	if string(encoded) == "" || r2.EmissiveMap == nil || r2.Toon.Bands != 3 {
		t.Fatalf("round trip lost fields: %s", encoded)
	}
}

func TestMaterialMapsRejectUnknownAndBadPaths(t *testing.T) {
	if _, err := resource.Parse([]byte("type: material\nversion: 1\nnormalMap:\n  texture: ../bad.png\n")); err == nil {
		t.Fatal("expected invalid texture path")
	}
	if _, err := resource.Parse([]byte("type: material\nversion: 1\nshading: wire\n")); err == nil {
		t.Fatal("expected invalid shading")
	}
	if _, err := resource.Parse([]byte("type: material\nversion: 1\nunknown: true\n")); err == nil {
		t.Fatal("expected unknown field")
	}
}

func TestMaterialMapsRefuseNonFiniteControls(t *testing.T) {
	for _, tc := range []struct{ name, extra, field string }{
		{"NaN normal scale", "normalMap:\n  texture: textures/n.png\n  scale: .nan\n", "normalMap.scale"},
		{"negative emission strength", "emissiveMap:\n  texture: textures/e.png\n  strength: -1\n", "emissiveMap.strength"},
		{"NaN toon bands", "toon:\n  bands: .nan\n", "toon.bands"},
		{"toon rim above 1", "toon:\n  rim: 2\n", "toon.rim"},
		{"infinite uv offset", "uv:\n  offset: [0, .inf]\n", "uv.offset[1]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := resource.Parse([]byte("type: material\nversion: 1\n" + tc.extra))
			var le *loaderr.Error
			if !errors.As(err, &le) || le.Field != tc.field {
				t.Fatalf("Parse error = %v, want a *loaderr.Error for field %s", err, tc.field)
			}
		})
	}
}

// TestMaterialMapsRefuseORMWithSeparateMaps checks that ormMap cannot be combined with metallicMap or roughnessMap, since it already holds both, while the separate maps together are accepted.
func TestMaterialMapsRefuseORMWithSeparateMaps(t *testing.T) {
	for _, field := range []string{"metallicMap", "roughnessMap"} {
		_, err := resource.Parse([]byte("type: material\nversion: 1\normMap: textures/orm.png\n" + field + ": textures/m.png\n"))
		var le *loaderr.Error
		if !errors.As(err, &le) || le.Field != field {
			t.Errorf("ormMap with %s: Parse error = %v, want a *loaderr.Error for field %s", field, err, field)
		}
	}
	if _, err := resource.Parse([]byte("type: material\nversion: 1\nmetallicMap: textures/m.png\nroughnessMap: textures/r.png\n")); err != nil {
		t.Errorf("metallicMap with roughnessMap: %v", err)
	}
}
