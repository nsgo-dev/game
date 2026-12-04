package scenemodel_test

import (
	"errors"
	"io/fs"
	"os"
	"slices"
	"testing"

	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

func TestBuildErrorsCarryObjectFieldPaths(t *testing.T) {
	assets := scenemodel.NewAssets(os.DirFS(projectDir))
	cases := []struct {
		name   string
		object sceneformat.ObjectDoc
		models scenemodel.ModelResolver
		field  string
	}{
		{"missing model", sceneformat.ObjectDoc{ID: "bad", Model: "models/gone.glb"}, failingModels{}, "model"},
		{"missing node", sceneformat.ObjectDoc{ID: "bad", Model: "models/crate.glb", ModelNode: "Door"}, assets, "modelNode"},
		{"missing mesh", sceneformat.ObjectDoc{ID: "bad", Model: "models/crate.glb", ModelMesh: "DoorMesh"}, assets, "modelMesh"},
		{"missing material", sceneformat.ObjectDoc{ID: "bad", Mesh: "box", Material: "materials/gone.material.yaml"}, assets, "material"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			doc := &sceneformat.SceneDoc{Version: 2, Layers: []sceneformat.LayerDoc{{Name: "l", Objects: []sceneformat.ObjectDoc{{ID: "ok", Mesh: "box"}, tc.object}}}}
			_, err := scenemodel.Build(doc, scene3d.NewNode("root"), tc.models)
			var fe *sceneformat.FieldError
			if !errors.As(err, &fe) {
				t.Fatalf("Build error = %v, want FieldError", err)
			}
			want := []string{"layers", "0", "objects", "1", tc.field}
			if !slices.Equal(fe.Path, want) {
				t.Fatalf("FieldError.Path = %q, want %q", fe.Path, want)
			}
			if tc.name == "missing model" || tc.name == "missing material" {
				if !errors.Is(err, fs.ErrNotExist) {
					t.Fatalf("Build error = %v, want errors.Is(..., fs.ErrNotExist)", err)
				}
			}
		})
	}
}

func TestCSGInheritedMaterialErrorPointsAtDeclaration(t *testing.T) {
	doc, err := sceneformat.Parse([]byte(`version: 4
layers:
  - name: l
    objects:
      - id: root
        material: materials/missing.material.yaml
        csg: {op: union}
        children:
          - id: child
            csg: {shape: box, size: [1, 1, 1]}
`))
	if err != nil {
		t.Fatal(err)
	}
	_, err = scenemodel.Build(doc, scene3d.NewNode("root"), scenemodel.NewAssets(os.DirFS(projectDir)))
	var fe *sceneformat.FieldError
	if !errors.As(err, &fe) {
		t.Fatalf("Build error = %v, want FieldError", err)
	}
	want := []string{"layers", "0", "objects", "0", "material"}
	if !slices.Equal(fe.Path, want) {
		t.Fatalf("FieldError.Path = %q, want %q", fe.Path, want)
	}
}
