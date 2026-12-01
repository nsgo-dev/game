package gametest_test

import (
	"image"
	"image/color"
	"testing"

	"github.com/nsgo-dev/game/pkg/gametest"
	"github.com/nsgo-dev/nsgo/core"
)

func TestRenderOpsDrawVerticesTexturedAndTinted(t *testing.T) {
	tex := image.NewRGBA(image.Rect(0, 0, 2, 2))
	tex.SetRGBA(0, 0, color.RGBA{R: 255, G: 0, B: 0, A: 255})
	tex.SetRGBA(1, 0, color.RGBA{R: 0, G: 255, B: 0, A: 255})
	tex.SetRGBA(0, 1, color.RGBA{R: 0, G: 0, B: 255, A: 255})
	tex.SetRGBA(1, 1, color.RGBA{R: 255, G: 255, B: 255, A: 255})
	src := core.ImageSource{Pixels: tex}

	d := core.NewDrawing(nil)
	d.SetImageSmoothing(false).Translate(2, 2).DrawVertices(src, []core.CanvasVertex{
		{Position: core.Point{X: 0, Y: 0}, TexCoord: core.Point{X: 0, Y: 0}},
		{Position: core.Point{X: 4, Y: 0}, TexCoord: core.Point{X: 2, Y: 0}},
		{Position: core.Point{X: 4, Y: 4}, TexCoord: core.Point{X: 2, Y: 2}},
		{Position: core.Point{X: 0, Y: 0}, TexCoord: core.Point{X: 0, Y: 0}},
		{Position: core.Point{X: 4, Y: 4}, TexCoord: core.Point{X: 2, Y: 2}},
		{Position: core.Point{X: 0, Y: 4}, TexCoord: core.Point{X: 0, Y: 2}},
	})
	img := gametest.RenderOps(8, 8, d)
	if got := img.RGBAAt(2, 2); got != (color.RGBA{R: 255, G: 0, B: 0, A: 255}) {
		t.Fatalf("top-left pixel = %v, want red", got)
	}
	if got := img.RGBAAt(5, 2); got != (color.RGBA{R: 0, G: 255, B: 0, A: 255}) {
		t.Fatalf("top-right pixel = %v, want green", got)
	}
	if got := img.RGBAAt(2, 5); got != (color.RGBA{R: 0, G: 0, B: 255, A: 255}) {
		t.Fatalf("bottom-left pixel = %v, want blue", got)
	}
	if got := img.RGBAAt(5, 5); got != (color.RGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("bottom-right pixel = %v, want white", got)
	}
	if got := img.RGBAAt(0, 0); got.A != 0 {
		t.Fatalf("outside pixel = %v, want transparent", got)
	}
}
