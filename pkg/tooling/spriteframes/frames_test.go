package spriteframes

import (
	"image"
	"image/color"
	"testing"
)

func TestChromaAndAnchor(t *testing.T) {
	a := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			a.SetNRGBA(x, y, color.NRGBA{R: 255, G: 0, B: 255, A: 255})
		}
	}
	a.SetNRGBA(1, 1, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
	out := ChromaKey([]*image.NRGBA{a}, KeyOptions{Color: color.NRGBA{R: 255, G: 0, B: 255}, Tolerance: 2})
	if out[0].NRGBAAt(0, 0).A != 0 {
		t.Fatal("key not removed")
	}
	anch := Anchor(out, AnchorBottomCenter)
	if anch[0].Bounds().Dx() != 4 {
		t.Fatal("anchor size")
	}
}
