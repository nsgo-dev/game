package scenemodel_test

import (
	"fmt"
	"image"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/resource"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

func TestMaterialFromFileMapsCullAndDepth(t *testing.T) {
	off, on := false, true
	for _, tc := range []struct {
		name        string
		rm          resource.Material
		doubleSided bool
		cullFront   bool
		write       scenemodel.DepthWriteMode
		noTest      bool
	}{
		{"defaults", resource.Material{}, false, false, scenemodel.DepthWriteAuto, false},
		{"cull back", resource.Material{Cull: "back"}, false, false, scenemodel.DepthWriteAuto, false},
		{"cull front lights the back faces", resource.Material{Cull: "front"}, true, true, scenemodel.DepthWriteAuto, false},
		{"cull none", resource.Material{Cull: "none"}, true, false, scenemodel.DepthWriteAuto, false},
		{"doubleSided", resource.Material{DoubleSided: true}, true, false, scenemodel.DepthWriteAuto, false},
		{"write auto", resource.Material{Depth: resource.DepthSettings{Write: "auto"}}, false, false, scenemodel.DepthWriteAuto, false},
		{"write on", resource.Material{Depth: resource.DepthSettings{Write: "on"}}, false, false, scenemodel.DepthWriteOn, false},
		{"write off", resource.Material{Depth: resource.DepthSettings{Write: "off"}}, false, false, scenemodel.DepthWriteOff, false},
		{"test on", resource.Material{Depth: resource.DepthSettings{Test: &on}}, false, false, scenemodel.DepthWriteAuto, false},
		{"test off", resource.Material{Depth: resource.DepthSettings{Test: &off}}, false, false, scenemodel.DepthWriteAuto, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := scenemodel.MaterialFromFile(&tc.rm)
			if m.DoubleSided != tc.doubleSided || m.CullFront != tc.cullFront || m.DepthWrite != tc.write || m.NoDepthTest != tc.noTest {
				t.Errorf("MaterialFromFile = DoubleSided %v CullFront %v DepthWrite %d NoDepthTest %v, want %v %v %d %v", m.DoubleSided, m.CullFront, m.DepthWrite, m.NoDepthTest, tc.doubleSided, tc.cullFront, tc.write, tc.noTest)
			}
		})
	}
}

func TestDrawPipelineEncodesCullAndDepth(t *testing.T) {
	opaque := scenemodel.Material{AlphaMode: render3d.AlphaOpaque}
	blended := scenemodel.Material{AlphaMode: render3d.AlphaBlend}
	with := func(m scenemodel.Material, f func(*scenemodel.Material)) scenemodel.Material {
		f(&m)
		return m
	}
	for _, tc := range []struct {
		name string
		m    scenemodel.Material
		want uint32
	}{
		{"zero value", scenemodel.Material{}, 0},
		{"opaque", opaque, 0},
		{"double-sided", with(opaque, func(m *scenemodel.Material) { m.DoubleSided = true }), 1},
		{"blended", blended, 2},
		{"cull front", with(opaque, func(m *scenemodel.Material) { m.CullFront, m.DoubleSided = true, true }), 9},
		{"opaque write on is the default", with(opaque, func(m *scenemodel.Material) { m.DepthWrite = scenemodel.DepthWriteOn }), 0},
		{"opaque write off", with(opaque, func(m *scenemodel.Material) { m.DepthWrite = scenemodel.DepthWriteOff }), 16},
		{"blended write off is the default", with(blended, func(m *scenemodel.Material) { m.DepthWrite = scenemodel.DepthWriteOff }), 2},
		{"blended write on", with(blended, func(m *scenemodel.Material) { m.DepthWrite = scenemodel.DepthWriteOn }), 18},
		{"no depth test", with(opaque, func(m *scenemodel.Material) { m.NoDepthTest = true }), 32},
		{"everything", with(blended, func(m *scenemodel.Material) {
			m.DoubleSided, m.CullFront, m.DepthWrite, m.NoDepthTest = true, true, scenemodel.DepthWriteOn, true
		}), 59},
	} {
		if got := scenemodel.DrawPipeline(tc.m); got != tc.want {
			t.Errorf("%s: DrawPipeline = %d, want %d", tc.name, got, tc.want)
		}
	}
}

// cullDepthAssets holds materials/<name>.material.yaml for each name and its YAML body.
func cullDepthAssets(materials map[string]string) fstest.MapFS {
	fsys := fstest.MapFS{}
	for name, body := range materials {
		fsys["materials/"+name+".material.yaml"] = &fstest.MapFile{Data: []byte("type: material\nversion: 1\nname: " + name + "\n" + body)}
	}
	return fsys
}

// TestMaterialCullFrontDrawsTheInsideLit stands the camera inside a box and checks that cull: front shows its far walls exactly as cull: none does, lit from the inside, while the default back-face culling shows none of them.
func TestMaterialCullFrontDrawsTheInsideLit(t *testing.T) {
	render := func(cull string) *image.RGBA {
		fsys := cullDepthAssets(map[string]string{"room": "baseColor: \"#c08040\"\n" + cull})
		built := buildUVScene(t, `version: 4
layers:
  - name: level
    objects:
      - id: room
        scaleX: 10
        scaleY: 10
        scaleZ: 10
        mesh: box
        material: materials/room.material.yaml
`, fsys)
		cam := scene3d.NewPerspectiveCamera(math3d.Vec3{}, math3d.DegToRad(60), float32(renderWidth)/renderHeight, 0.1, 40)
		cam.LookAt(math3d.Vec3{Z: -1}, math3d.Vec3Up())
		return renderUVScene(t, built, cam, scenemodel.ShadingLit)
	}
	back, front, none := render(""), render("cull: front\n"), render("cull: none\n")
	cx, cy := renderWidth/2, renderHeight/2
	clear := back.RGBAAt(0, 0)
	if c := back.RGBAAt(cx, cy); c != clear {
		t.Errorf("default culling from inside shows %v at the center, want the clear color %v", c, clear)
	}
	if c := front.RGBAAt(cx, cy); c == clear || c.R < 16 {
		t.Errorf("cull: front from inside shows %v at the center, want the lit far wall", c)
	}
	for y := 0; y < renderHeight; y += 8 {
		for x := 0; x < renderWidth; x += 8 {
			if f, n := front.RGBAAt(x, y), none.RGBAAt(x, y); f != n {
				t.Fatalf("pixel (%d, %d) is %v with cull: front and %v with cull: none, want the same lit inside", x, y, f, n)
			}
		}
	}
}

// TestMaterialDepthTestOffDrawsThroughWalls puts a green marker behind a gray wall and checks it shows through only when its material turns depth testing off, whether it is opaque or blended.
func TestMaterialDepthTestOffDrawsThroughWalls(t *testing.T) {
	render := func(marker string) *image.RGBA {
		fsys := cullDepthAssets(map[string]string{
			"wall":   "baseColor: \"#808080\"\nunlit: true\n",
			"marker": "baseColor: \"#00ff00\"\nunlit: true\n" + marker,
		})
		built := buildUVScene(t, `version: 4
layers:
  - name: level
    objects:
      - id: wall
        scaleX: 6
        scaleY: 6
        scaleZ: 0.5
        mesh: box
        material: materials/wall.material.yaml
      - id: marker
        posZ: -3
        mesh: box
        material: materials/marker.material.yaml
`, fsys)
		cam := scene3d.NewPerspectiveCamera(math3d.Vec3{Z: 6}, math3d.DegToRad(45), float32(renderWidth)/renderHeight, 0.1, 40)
		cam.LookAt(math3d.Vec3{}, math3d.Vec3Up())
		return renderUVScene(t, built, cam, scenemodel.ShadingUnlit)
	}
	cx, cy := renderWidth/2, renderHeight/2
	for _, tc := range []struct {
		marker string
		shows  bool
	}{
		{"", false},
		{"depth: {test: true}\n", false},
		{"depth: {test: false}\n", true},
		{"depth: {test: false, write: off}\n", true},
		{"opacity: 0.8\ndepth: {test: false}\n", true},
	} {
		t.Run(fmt.Sprintf("%q", tc.marker), func(t *testing.T) {
			c := render(tc.marker).RGBAAt(cx, cy)
			green := c.G > 150 && c.R < 80 && c.B < 80
			if green != tc.shows {
				t.Errorf("center pixel %v, want the marker shown %v", c, tc.shows)
			}
		})
	}
}
