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

func TestFurOverrideAndMerge(t *testing.T) {
	base := &SceneDoc{Version: 4, Inherits: "base.yaml", Layers: []LayerDoc{{Name: "l", Objects: []ObjectDoc{{ID: "ball", Scene: "base.yaml", Fur: &FurDoc{Version: 2, Count: 2, Length: .1, Segments: 2}}}}}, Overrides: map[string]ObjectOverride{"ball": {Fur: &FurDoc{Version: 2, Count: 2, Length: .1, Segments: 2}}}}
	ours := base.Clone()
	theirs := base.Clone()
	ours.Overrides["ball"] = ObjectOverride{Fur: &FurDoc{Version: 2, Count: 4, Length: .2, Segments: 2}}
	theirs.Overrides["ball"] = ObjectOverride{Fur: &FurDoc{Version: 2, Count: 2, Length: .1, Segments: 2}, X: Float32(3)}
	res, err := Merge(base, ours, theirs)
	if err != nil {
		t.Fatal(err)
	}
	if res.HasConflicts() {
		t.Fatalf("unexpected conflicts: %+v", res.Conflicts)
	}
	got := res.Doc.Overrides["ball"].Fur
	if got == nil || got.Count != 4 || got.Length != .2 {
		t.Fatalf("merged fur = %+v", got)
	}
	if res.Doc.Overrides["ball"].X == nil || *res.Doc.Overrides["ball"].X != 3 {
		t.Fatalf("merged x = %+v", res.Doc.Overrides["ball"].X)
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
			doc := base(tt.fur)
			if err := Validate(&doc); err == nil {
				t.Fatal("expected fur validation error")
			}
		})
	}
}
