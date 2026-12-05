package scenemodel_test

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// halfClearPNG encodes a 16 by 16 texture whose left half (U below 0.5) is fully transparent and whose right half is opaque light gray.
func halfClearPNG(t *testing.T) []byte {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			c := color.NRGBA{R: 230, G: 230, B: 230, A: 255}
			if x < 8 {
				c.A = 0
			}
			img.SetNRGBA(x, y, c)
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// TestMaterialFileAlphaModeRender draws a 10 by 10 plane whose texture is transparent on its left half, seen from above, with each alpha.mode of #3215, and checks whether the left half shows the clear color behind it.
func TestMaterialFileAlphaModeRender(t *testing.T) {
	const scene = `version: 4
layers:
  - name: level
    objects:
      - id: card
        scaleX: 10
        scaleZ: 10
        mesh: plane
        material: materials/card.material.yaml
`
	clear := color.RGBA{R: clearHex >> 16, G: clearHex >> 8 & 0xff, B: clearHex & 0xff, A: 0xff}
	near := func(a, b color.RGBA) bool {
		d := func(x, y uint8) int { return max(int(x), int(y)) - min(int(x), int(y)) }
		return d(a.R, b.R) <= 2 && d(a.G, b.G) <= 2 && d(a.B, b.B) <= 2
	}
	for _, tc := range []struct {
		name, alpha string
		leftClear   bool
	}{
		{"omitted", "", false},
		{"opaque", "alpha: {mode: opaque}\n", false},
		{"cutout", "alpha: {mode: cutout}\n", true},
		{"blend", "alpha: {mode: blend}\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fsys := fstest.MapFS{
				"textures/card.png":            {Data: halfClearPNG(t)},
				"materials/card.material.yaml": {Data: []byte("type: material\nversion: 1\nname: Card\ntexture: textures/card.png\nroughness: 0.9\n" + tc.alpha)},
			}
			cam := topDownCamera(0)
			img := renderUVScene(t, buildUVScene(t, scene, fsys), cam, scenemodel.ShadingLit)
			lx, ly := projectPoint(cam, math3d.Vec3{X: -2.5})
			rx, ry := projectPoint(cam, math3d.Vec3{X: 2.5})
			left, right := img.RGBAAt(lx, ly), img.RGBAAt(rx, ry)
			if near(right, clear) {
				t.Fatalf("opaque right half = %v, want the lit texture, not the clear color", right)
			}
			if got := near(left, clear); got != tc.leftClear {
				t.Fatalf("transparent left half = %v (clear color %v), shows the clear color = %v, want %v", left, clear, got, tc.leftClear)
			}
		})
	}
}
