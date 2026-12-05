package scenemodel_test

import (
	"bytes"
	"image"
	"image/color"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/sceneformat"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// exportDemoYAML is the repro scene of #3273.
const exportDemoYAML = `version: 2
name: ExportDemo
layers:
  - name: level
    objects:
      - id: floor
        scaleX: 6
        scaleZ: 6
        mesh: plane
      - id: arm
        x: -1
        "y": 0.5
        rotY: 0.4
        mesh: box
        children:
          - id: hand
            "y": 1
            mesh: sphere
`

func buildYAML(t *testing.T, src string, models scenemodel.ModelResolver) *scenemodel.Built {
	t.Helper()
	doc, err := sceneformat.Parse([]byte(src))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	built, err := scenemodel.Build(doc, scene3d.NewScene().Root(), models)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	return built
}

func exportGLB(t *testing.T, b *scenemodel.Built, opts scenemodel.ExportOptions) ([]byte, scenemodel.ExportReport) {
	t.Helper()
	var buf bytes.Buffer
	report, err := scenemodel.ExportGLB(b, &buf, opts)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	return buf.Bytes(), report
}

func loadGLB(t *testing.T, data []byte) *gltf.Document {
	t.Helper()
	doc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	return doc
}

func nodeNamed(t *testing.T, doc *gltf.Document, name string) (int, gltf.Node) {
	t.Helper()
	for i, n := range doc.Nodes {
		if n.Name == name {
			return i, n
		}
	}
	t.Fatalf("no node %q in %d nodes", name, len(doc.Nodes))
	return 0, gltf.Node{}
}

func checkLocal(t *testing.T, got gltf.Node, want math3d.Transform) {
	t.Helper()
	if !got.Translation.ApproxEqual(want.Pos, 1e-6) || !got.Scale.ApproxEqual(want.Scale, 1e-6) ||
		!math3d.ApproxEqual(got.Rotation.X, want.Rot.X, 1e-6) || !math3d.ApproxEqual(got.Rotation.Y, want.Rot.Y, 1e-6) ||
		!math3d.ApproxEqual(got.Rotation.Z, want.Rot.Z, 1e-6) || !math3d.ApproxEqual(got.Rotation.W, want.Rot.W, 1e-6) {
		t.Fatalf("node %q TRS = (%v, %v, %v), want %+v", got.Name, got.Translation, got.Rotation, got.Scale, want)
	}
}

func TestExportGLBRoundTripsHierarchyTransformsAndMeshes(t *testing.T) {
	built := buildYAML(t, exportDemoYAML, nil)
	data, report := exportGLB(t, built, scenemodel.ExportOptions{})
	if len(report.Omitted) != 0 {
		t.Fatalf("Omitted = %q, want none", report.Omitted)
	}
	doc := loadGLB(t, data)

	if len(doc.Scenes) != 1 || doc.Scene != 0 {
		t.Fatalf("scenes = %d, scene = %d, want one default scene", len(doc.Scenes), doc.Scene)
	}
	level, _ := nodeNamed(t, doc, "level")
	if !slices.Equal(doc.Scenes[0].Roots, []int{level}) {
		t.Fatalf("scene roots = %v, want [level %d]", doc.Scenes[0].Roots, level)
	}
	floor, _ := nodeNamed(t, doc, "floor")
	arm, armNode := nodeNamed(t, doc, "arm")
	hand, handNode := nodeNamed(t, doc, "hand")
	if !slices.Equal(doc.Nodes[level].Children, []int{floor, arm}) {
		t.Fatalf("level children = %v, want [floor arm] in document order", doc.Nodes[level].Children)
	}
	if !slices.Equal(armNode.Children, []int{hand}) || handNode.Parent != arm {
		t.Fatalf("hand is not a child of arm: arm children %v, hand parent %d", armNode.Children, handNode.Parent)
	}
	for _, id := range []string{"floor", "arm", "hand"} {
		_, n := nodeNamed(t, doc, id)
		checkLocal(t, n, built.Objects[id].Local)
	}

	meshIDs := map[uint32]bool{}
	for _, d := range built.Drawables {
		for _, p := range d.Parts {
			meshIDs[p.MeshID] = true
		}
	}
	if len(doc.Meshes) != len(meshIDs) || len(doc.Meshes) != 3 {
		t.Fatalf("meshes = %d, want one per distinct MeshID (%d)", len(doc.Meshes), len(meshIDs))
	}
	for _, d := range built.Drawables {
		_, n := nodeNamed(t, doc, d.Node.Name)
		if n.Mesh < 0 {
			t.Fatalf("node %q has no mesh", d.Node.Name)
		}
		got := doc.Meshes[n.Mesh].Primitives[0]
		want := d.Parts[0].Mesh
		if len(got.Positions) != len(want.Positions) || !slices.Equal(got.Indices, want.Indices) || len(got.Normals) != len(want.Normals) || len(got.TexCoords0) != len(want.UVs) {
			t.Fatalf("node %q primitive does not match its part's mesh", d.Node.Name)
		}
		for i := range want.Positions {
			if got.Positions[i] != want.Positions[i] {
				t.Fatalf("node %q position %d = %v, want %v", d.Node.Name, i, got.Positions[i], want.Positions[i])
			}
		}
		m := doc.Materials[got.Material]
		wantMat := d.Parts[0].Material
		if m.BaseColorFactor != wantMat.BaseColor || m.MetallicFactor != wantMat.Metallic || m.RoughnessFactor != wantMat.Roughness {
			t.Fatalf("node %q material = %+v, want %+v", d.Node.Name, m, wantMat)
		}
	}
}

func TestExportGLBIsDeterministic(t *testing.T) {
	glb := crateGLB(t)
	fsys := csgTestAssetsFS()
	fsys["models/crate.glb"] = &fstest.MapFile{Data: glb}
	fsys["levels/warehouse.gridmap.yaml"] = &fstest.MapFile{Data: []byte("version: 1\ncellSize: [2, 2, 2]\nmeshLibrary: models/crate.glb\ncells:\n  - at: [0, 0, 0]\n    tile: Crate\n  - at: [1, 0, 0]\n    tile: Crate\n  - at: [0, 1, 0]\n    tile: Lid\n")}
	const src = csgRoomSceneYAML + `      - id: crate
        model: models/crate.glb
        x: 3
      - id: grid
        gridMap: levels/warehouse.gridmap.yaml
        posZ: 5
      - id: ball
        mesh: sphere
`
	export := func() []byte {
		scenemodel.ClearCSGCache()
		data, _ := exportGLB(t, buildYAML(t, src, scenemodel.NewAssets(fsys)), scenemodel.ExportOptions{})
		return data
	}
	first := export()
	if second := export(); !bytes.Equal(first, second) {
		t.Fatal("exporting two builds of the same scene gave different bytes")
	}
	built := buildYAML(t, src, scenemodel.NewAssets(fsys))
	again, _ := exportGLB(t, built, scenemodel.ExportOptions{})
	if againTwice, _ := exportGLB(t, built, scenemodel.ExportOptions{}); !bytes.Equal(again, againTwice) {
		t.Fatal("exporting the same Built twice gave different bytes")
	}

	doc := loadGLB(t, first)
	if len(doc.Images) != 1 || len(doc.Textures) != 1 {
		t.Fatalf("images = %d, textures = %d, want the crate texture once", len(doc.Images), len(doc.Textures))
	}
	// The three grid cells draw two tile meshes, so the grid's three instance nodes share two glTF meshes.
	_, grid := nodeNamed(t, doc, "grid")
	gridMeshes := map[int]bool{}
	for _, c := range grid.Children {
		gridMeshes[doc.Nodes[c].Mesh] = true
	}
	if len(grid.Children) != 3 || len(gridMeshes) != 2 {
		t.Fatalf("grid children = %d sharing %d meshes, want 3 sharing 2", len(grid.Children), len(gridMeshes))
	}
}

func TestExportGLBPlacedAsModelDrawsTheSameGeometry(t *testing.T) {
	fsys := fstest.MapFS{"models/crate.glb": {Data: crateGLB(t)}}
	src := exportDemoYAML + `      - id: crate
        model: models/crate.glb
        posZ: 2
        rotX: 0.3
`
	built := buildYAML(t, src, scenemodel.NewAssets(fsys))
	data, _ := exportGLB(t, built, scenemodel.ExportOptions{})
	fsys["models/export.glb"] = &fstest.MapFile{Data: data}
	placed := buildYAML(t, "version: 2\nlayers:\n  - name: copy\n    objects:\n      - id: copy\n        model: models/export.glb\n", scenemodel.NewAssets(fsys))

	world := func(b *scenemodel.Built) [][]math3d.Vec3 {
		var out [][]math3d.Vec3
		for _, d := range b.Drawables {
			m := d.Node.WorldMatrix()
			for _, p := range d.Parts {
				var ps []math3d.Vec3
				for _, v := range p.Mesh.Positions {
					ps = append(ps, m.TransformPoint(v))
				}
				out = append(out, ps)
			}
		}
		return out
	}
	want, got := world(built), world(placed)
	if len(got) != len(want) {
		t.Fatalf("placed export draws %d parts, want %d", len(got), len(want))
	}
	for i := range want {
		if len(got[i]) != len(want[i]) {
			t.Fatalf("part %d has %d vertices, want %d", i, len(got[i]), len(want[i]))
		}
		for j := range want[i] {
			if !got[i][j].ApproxEqual(want[i][j], 1e-4) {
				t.Fatalf("part %d vertex %d at %v, want %v", i, j, got[i][j], want[i][j])
			}
		}
	}
	var wantTex, gotTex *scenemodel.Texture
	for _, d := range built.Drawables {
		if tex := d.Parts[0].Material.BaseColorTexture; tex != nil {
			wantTex = tex
		}
	}
	for _, d := range placed.Drawables {
		if tex := d.Parts[0].Material.BaseColorTexture; tex != nil {
			gotTex = tex
		}
	}
	if wantTex == nil || gotTex == nil {
		t.Fatalf("base color texture lost: original %v, placed %v", wantTex != nil, gotTex != nil)
	}
	if gotTex.Sampler.MinFilter != wantTex.Sampler.MinFilter || gotTex.Sampler.MagFilter != wantTex.Sampler.MagFilter || gotTex.Sampler.MipmapFilter != wantTex.Sampler.MipmapFilter || gotTex.Sampler.AddressU != wantTex.Sampler.AddressU || gotTex.Sampler.AddressV != wantTex.Sampler.AddressV || gotTex.Mipmaps != wantTex.Mipmaps {
		t.Fatalf("placed sampler = %+v (mips %v), want %+v (mips %v)", gotTex.Sampler, gotTex.Mipmaps, wantTex.Sampler, wantTex.Mipmaps)
	}
	bounds := wantTex.Image.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			if color.NRGBAModel.Convert(gotTex.Image.At(x, y)) != color.NRGBAModel.Convert(wantTex.Image.At(x, y)) {
				t.Fatalf("texel (%d, %d) differs after the round trip", x, y)
			}
		}
	}
}

func TestExportGLBWritesThePosedTransform(t *testing.T) {
	built := buildYAML(t, exportDemoYAML, nil)
	posed := math3d.Transform{Pos: math3d.Vec3{X: 4, Y: 2, Z: -3}, Rot: math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, 1.2), Scale: math3d.Vec3{X: 1, Y: 2, Z: 1}}
	built.Objects["arm"].SetLocal(posed)
	data, _ := exportGLB(t, built, scenemodel.ExportOptions{})
	_, arm := nodeNamed(t, loadGLB(t, data), "arm")
	checkLocal(t, arm, posed)
}

func TestExportGLBSkipsHiddenSubtreesUnlessIncluded(t *testing.T) {
	built := buildYAML(t, exportDemoYAML, nil)
	built.Objects["arm"].SetVisible(false)
	data, _ := exportGLB(t, built, scenemodel.ExportOptions{})
	doc := loadGLB(t, data)
	var names []string
	for _, n := range doc.Nodes {
		names = append(names, n.Name)
	}
	if !slices.Equal(names, []string{"level", "floor"}) {
		t.Fatalf("nodes = %q, want the hidden arm and its visible child hand skipped", names)
	}
	if len(doc.Meshes) != 1 {
		t.Fatalf("meshes = %d, want only the floor's", len(doc.Meshes))
	}

	built.Objects["arm"].SetVisible(true)
	built.Objects["floor"].SetEnabled(false)
	data, _ = exportGLB(t, built, scenemodel.ExportOptions{})
	names = names[:0]
	for _, n := range loadGLB(t, data).Nodes {
		names = append(names, n.Name)
	}
	if !slices.Equal(names, []string{"level", "arm", "hand"}) {
		t.Fatalf("nodes = %q, want the disabled floor skipped", names)
	}

	built.Objects["arm"].SetVisible(false)
	data, _ = exportGLB(t, built, scenemodel.ExportOptions{IncludeHidden: true})
	if n := len(loadGLB(t, data).Nodes); n != 4 {
		t.Fatalf("IncludeHidden wrote %d nodes, want all 4", n)
	}
}

func TestExportGLBWithNothingVisibleIsAValidEmptyFile(t *testing.T) {
	built := buildYAML(t, exportDemoYAML, nil)
	built.Layers["level"].SetVisible(false)
	data, _ := exportGLB(t, built, scenemodel.ExportOptions{})
	doc := loadGLB(t, data)
	if len(doc.Nodes) != 0 || len(doc.Scenes) != 0 || len(doc.Buffers) != 0 {
		t.Fatalf("nodes = %d, scenes = %d, buffers = %d, want an asset-only file", len(doc.Nodes), len(doc.Scenes), len(doc.Buffers))
	}
	if len(data)%4 != 0 {
		t.Fatalf("GLB length %d is not 4-byte aligned", len(data))
	}
}

func TestExportGLBMaterialsAndReport(t *testing.T) {
	quad := render3d.Mesh{
		Positions: []math3d.Vec3{{}, {X: 1}, {Y: 1}},
		Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
		UVs:       []math3d.Vec2{{}, {X: 1}, {Y: 1}},
		Tangents:  []math3d.Vec4{{X: 1, W: 1}, {X: 1, W: 1}, {X: 1, W: 1}},
		Indices:   []uint32{0, 1, 2},
	}
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	img.Set(1, 1, color.NRGBA{R: 255, A: 255})
	base := &scenemodel.Texture{Name: "textures/base.png", Image: img, Sampler: render3d.SamplerLinearRepeat(), Mipmaps: true}
	layer := scene3d.NewNode("main")
	node := scene3d.NewNode("glow")
	if err := layer.AddChild(node); err != nil {
		t.Fatal(err)
	}
	built := &scenemodel.Built{
		Nodes3D: sceneformat.Nodes3D{Layers: map[string]*scene3d.Node{"main": layer}, Objects: map[string]*scene3d.Node{"glow": node}},
		Drawables: []*scenemodel.Drawable{{Node: node, Object: "glow", Parts: []scenemodel.Part{{
			Mesh: quad,
			Material: scenemodel.Material{
				BaseColor:        math3d.Vec4{X: 1, Y: 0.5, Z: 0.25, W: 0.8},
				Metallic:         0.3,
				Roughness:        0.6,
				Emissive:         math3d.Vec3{X: 4, Y: 2},
				BaseColorTexture: base,
				NormalTexture:    &scenemodel.Texture{Name: "textures/normal.png", Image: img},
				AlphaMode:        render3d.AlphaMask,
				AlphaCutoff:      0.25,
				DoubleSided:      true,
				UVTransform:      render3d.UVTransform{Scale: [2]float32{2, 3}, Offset: [2]float32{0.5, 0}},
			},
		}}}},
	}
	data, report := exportGLB(t, built, scenemodel.ExportOptions{})
	if want := []string{`material 0: normal texture "textures/normal.png"`}; !slices.Equal(report.Omitted, want) {
		t.Fatalf("Omitted = %q, want %q", report.Omitted, want)
	}
	doc := loadGLB(t, data)
	if !slices.Equal(doc.ExtensionsUsed, []string{"KHR_materials_emissive_strength", "KHR_texture_transform"}) {
		t.Fatalf("extensionsUsed = %q", doc.ExtensionsUsed)
	}
	m := doc.Materials[0]
	if m.BaseColorFactor != built.Drawables[0].Parts[0].Material.BaseColor || m.MetallicFactor != 0.3 || m.RoughnessFactor != 0.6 || m.AlphaMode != gltf.AlphaMask || m.AlphaCutoff != 0.25 || !m.DoubleSided {
		t.Fatalf("material = %+v", m)
	}
	if strength, err := m.EmissiveStrength(); err != nil || m.EmissiveFactor != (math3d.Vec3{X: 1, Y: 0.5}) || strength != 4 {
		t.Fatalf("emissive = %v strength %v (%v), want (1, 0.5, 0) strength 4", m.EmissiveFactor, strength, err)
	}
	if m.BaseColorTexture == nil || m.BaseColorTexture.Transform == nil || m.BaseColorTexture.Transform.Scale != [2]float32{2, 3} || m.NormalTexture != nil {
		t.Fatalf("textures: base %v normal %v, want only the base color texture", m.BaseColorTexture, m.NormalTexture)
	}
	prim := doc.Meshes[0].Primitives[0]
	if len(prim.Tangents) != 3 || prim.Tangents[0] != (math3d.Vec4{X: 1, W: 1}) {
		t.Fatalf("tangents = %v", prim.Tangents)
	}
}

func TestExportGLBNilBuilt(t *testing.T) {
	if _, err := scenemodel.ExportGLB(nil, &bytes.Buffer{}, scenemodel.ExportOptions{}); err == nil {
		t.Fatal("ExportGLB(nil) returned no error")
	}
}
