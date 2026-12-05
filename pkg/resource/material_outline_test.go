package resource_test

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/resource"
)

const outlineMaterialYAML = `# yaml-language-server: $schema=https://nsgo.games/schemas/resource.v1.json
type: material
version: 1
name: Ink
baseColor: '#e8c070'
roughness: 0.6
outline:
  color: '#101018'
  width: 2
  space: screen
`

func TestMaterialOutlineParsesAndRoundTrips(t *testing.T) {
	m, err := resource.ParseAs[*resource.Material]([]byte(outlineMaterialYAML))
	if err != nil {
		t.Fatalf("ParseAs: %v", err)
	}
	want := resource.OutlineSettings{Color: "#101018", Width: 2, Space: "screen"}
	if m.Outline == nil || *m.Outline != want {
		t.Fatalf("Outline = %+v, want %+v", m.Outline, want)
	}
	out, err := resource.Encode(m)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if string(out) != outlineMaterialYAML {
		t.Fatalf("round trip changed the file\n--- got ---\n%s--- want ---\n%s", out, outlineMaterialYAML)
	}
}

func TestMaterialOutlineRejectsInvalidValues(t *testing.T) {
	const head = "type: material\nversion: 1\n"
	tests := []struct{ name, body, want string }{
		{"missing color", "outline:\n  width: 1\n", "outline.color"},
		{"bad color", "outline:\n  color: nope\n  width: 1\n", "outline.color"},
		{"missing width", "outline:\n  color: '#000'\n", "outline.width"},
		{"zero width", "outline:\n  color: '#000'\n  width: 0\n", "outline.width"},
		{"negative width", "outline:\n  color: '#000'\n  width: -1\n", "outline.width"},
		{"nan width", "outline:\n  color: '#000'\n  width: .nan\n", "outline.width"},
		{"infinite width", "outline:\n  color: '#000'\n  width: .inf\n", "outline.width"},
		{"bad space", "outline:\n  color: '#000'\n  width: 1\n  space: foo\n", "outline.space"},
		{"unknown key", "outline:\n  color: '#000'\n  width: 1\n  extra: 1\n", "extra"},
		{"with shader", "shader: shaders/hit.wgsl\noutline:\n  color: '#000'\n  width: 1\n", "outline"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := resource.Parse([]byte(head + tt.body))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("Parse error = %v, want one mentioning %q", err, tt.want)
			}
		})
	}
}
