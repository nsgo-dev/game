package gameui_test

import (
	"image"
	"image/color"
	"testing"

	"github.com/nsgo-dev/game/pkg/gametest"
	"github.com/nsgo-dev/game/pkg/gameui"
	"github.com/nsgo-dev/nsgo/core"
)

var styleBoxBackdrop = color.RGBA{R: 240, G: 240, B: 240, A: 255}

func renderStyleBox(t *testing.T, box gameui.StyleBox, w, h int, at core.Bounds) *image.RGBA {
	t.Helper()
	d := &core.Drawing{}
	box.Draw(d, at)
	return gametest.RenderOps(w, h, d, gametest.RenderOptions{Background: styleBoxBackdrop})
}

func assertPixel(t *testing.T, img *image.RGBA, x, y int, want color.RGBA, what string) {
	t.Helper()
	if got := img.RGBAAt(x, y); got != want {
		t.Errorf("%s at (%d, %d) = %v, want %v", what, x, y, got, want)
	}
}

func TestStyleBoxFlatGolden(t *testing.T) {
	box := gameui.StyleBox{
		Kind:        gameui.StyleBoxFlat,
		Fill:        core.RGB(0x2b3a2e),
		BorderColor: core.RGB(0x86a874),
		BorderWidth: core.Edges{Top: 2, Right: 2, Bottom: 6, Left: 2},
		Radius:      gameui.CornerRadii{TopLeft: 10, TopRight: 10, BottomRight: 10},
		Shadow:      gameui.BoxShadow{Color: core.RGB(0x202020), Size: 2, Offset: core.Point{X: 3, Y: 4}},
		Expand:      core.Edges{Left: 4, Right: 4},
	}
	img := renderStyleBox(t, box, 96, 64, core.Bounds{Origin: core.Point{X: 16, Y: 12}, Size: core.Size{Width: 56, Height: 36}})
	assertPixel(t, img, 44, 30, color.RGBA{R: 0x2b, G: 0x3a, B: 0x2e, A: 255}, "fill")
	assertPixel(t, img, 44, 12, color.RGBA{R: 0x86, G: 0xa8, B: 0x74, A: 255}, "top border")
	assertPixel(t, img, 44, 45, color.RGBA{R: 0x86, G: 0xa8, B: 0x74, A: 255}, "wide bottom border")
	assertPixel(t, img, 13, 30, color.RGBA{R: 0x86, G: 0xa8, B: 0x74, A: 255}, "expanded left border")
	assertPixel(t, img, 13, 47, color.RGBA{R: 0x86, G: 0xa8, B: 0x74, A: 255}, "square bottom-left corner")
	assertPixel(t, img, 78, 30, color.RGBA{R: 0x20, G: 0x20, B: 0x20, A: 255}, "shadow right of the box")
	assertPixel(t, img, 44, 52, color.RGBA{R: 0x20, G: 0x20, B: 0x20, A: 255}, "shadow below the box")
	assertPixel(t, img, 44, 58, styleBoxBackdrop, "backdrop past the shadow")
	gametest.AssertGolden(t, "stylebox_flat", img)
}

func TestStyleBoxImageGolden(t *testing.T) {
	// A 9x9 frame: red corners, green edges, blue center, each 3x3.
	src := image.NewRGBA(image.Rect(0, 0, 9, 9))
	for y := range 9 {
		for x := range 9 {
			edgeX, edgeY := x < 3 || x >= 6, y < 3 || y >= 6
			c := color.RGBA{B: 255, A: 255}
			switch {
			case edgeX && edgeY:
				c = color.RGBA{R: 255, A: 255}
			case edgeX || edgeY:
				c = color.RGBA{G: 255, A: 255}
			}
			src.SetRGBA(x, y, c)
		}
	}
	box := gameui.StyleBox{
		Kind:   gameui.StyleBoxImage,
		Image:  gameui.NineSlice{Image: core.ImageSource{Pixels: src}, Src: core.Bounds{Size: core.Size{Width: 9, Height: 9}}, Left: 3, Top: 3, Right: 3, Bottom: 3},
		Expand: core.Edges{Top: 2, Bottom: 2},
	}
	img := renderStyleBox(t, box, 64, 40, core.Bounds{Origin: core.Point{X: 8, Y: 8}, Size: core.Size{Width: 48, Height: 24}})
	assertPixel(t, img, 9, 7, color.RGBA{R: 255, A: 255}, "top-left corner in the expanded area")
	assertPixel(t, img, 30, 7, color.RGBA{G: 255, A: 255}, "stretched top edge")
	assertPixel(t, img, 30, 20, color.RGBA{B: 255, A: 255}, "stretched center")
	assertPixel(t, img, 54, 32, color.RGBA{R: 255, A: 255}, "bottom-right corner in the expanded area")
	assertPixel(t, img, 30, 3, styleBoxBackdrop, "backdrop above the frame")
	gametest.AssertGolden(t, "stylebox_image", img)
}

func TestStyleBoxLineGolden(t *testing.T) {
	line := color.RGBA{R: 0x5d, G: 0x7a, B: 0x52, A: 255}
	horizontal := gameui.StyleBox{Kind: gameui.StyleBoxLine, Color: core.RGB(0x5d7a52), Thickness: 4, Expand: core.Edges{Left: 4, Right: 4}}
	img := renderStyleBox(t, horizontal, 64, 24, core.Bounds{Origin: core.Point{X: 8, Y: 4}, Size: core.Size{Width: 48, Height: 16}})
	assertPixel(t, img, 5, 11, line, "line in the expanded start")
	assertPixel(t, img, 32, 10, line, "line through the middle")
	assertPixel(t, img, 32, 6, styleBoxBackdrop, "above the line")
	gametest.AssertGolden(t, "stylebox_line", img)

	vertical := horizontal
	vertical.Vertical = true
	vertical.Expand = core.Edges{}
	img = renderStyleBox(t, vertical, 24, 64, core.Bounds{Origin: core.Point{X: 4, Y: 8}, Size: core.Size{Width: 16, Height: 48}})
	assertPixel(t, img, 11, 32, line, "vertical line through the middle")
	assertPixel(t, img, 5, 32, styleBoxBackdrop, "left of the vertical line")
	assertPixel(t, img, 11, 4, styleBoxBackdrop, "above the vertical line")
	gametest.AssertGolden(t, "stylebox_line_vertical", img)
}
