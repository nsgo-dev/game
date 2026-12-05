package sceneformat

import (
	"gopkg.in/yaml.v3"
	"testing"
)

func TestFurRoundTrip(t *testing.T) {
	d := SceneDoc{Version: 4, Layers: []LayerDoc{{Name: "l", Objects: []ObjectDoc{{ID: "ball", Mesh: "sphere", Fur: &FurDoc{Version: 2, Count: 10, Length: .1, Segments: 4}}}}}}
	b, e := yaml.Marshal(d)
	if e != nil {
		t.Fatal(e)
	}
	var got SceneDoc
	if e = yaml.Unmarshal(b, &got); e != nil {
		t.Fatal(e)
	}
	if got.Layers[0].Objects[0].Fur.Count != 10 {
		t.Fatal("fur lost")
	}
}

func TestFurValidation(t *testing.T) {
	base := func(f FurDoc) SceneDoc {
		return SceneDoc{Version: 4, Layers: []LayerDoc{{Name: "l", Objects: []ObjectDoc{{ID: "fur", Fur: &f}}}}}
	}
	tests := []struct {
		name string
		fur  FurDoc
	}{
		{"bad root color", FurDoc{Version: 2, Count: 1, Length: 1, Segments: 1, RootColor: "wat"}},
		{"bad tip color", FurDoc{Version: 2, Count: 1, Length: 1, Segments: 1, TipColor: "#12"}},
		{"bad jitter", FurDoc{Version: 2, Count: 1, Length: 1, Segments: 1, NormalJitter: 2}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := Validate(&base(tt.fur)); err == nil {
				t.Fatal("expected fur validation error")
			}
		})
	}
}
