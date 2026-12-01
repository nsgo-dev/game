package texseam

import (
	"bytes"
	"image"
	"image/color"
	"testing"
)

func TestCheckAndFix(t *testing.T) {
	tile := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			v := uint8(((x%7)*31 + (y%7)*17) % 256)
			tile.SetRGBA(x, y, color.RGBA{v, v, v, 255})
		}
	}
	if got := Check(tile); !got.Pass {
		t.Fatalf("periodic tile failed: %+v", got)
	}
	bad := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			if x < 4 {
				bad.SetRGBA(x, y, color.RGBA{0, 0, 0, 255})
			} else {
				bad.SetRGBA(x, y, color.RGBA{255, 255, 255, 255})
			}
		}
	}
	if got := Check(bad); got.Pass {
		t.Fatalf("hard seam passed: %+v", got)
	}
	if got := Check(Fix(bad, FixOptions{Band: 2})); !got.Pass {
		t.Fatalf("fixed tile failed: %+v", got)
	}
}

func TestMergePreservesOutsideCross(t *testing.T) {
	original := image.NewRGBA(image.Rect(0, 0, 8, 8))
	edited := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for y := 0; y < 8; y++ {
		for x := 0; x < 8; x++ {
			original.SetRGBA(x, y, color.RGBA{10, 20, 30, 255})
			edited.SetRGBA(x, y, color.RGBA{200, 210, 220, 255})
		}
	}
	merged := Merge(original, edited, 1)
	if got := merged.RGBAAt(0, 0); got != original.RGBAAt(0, 0) {
		t.Fatalf("corner changed outside feathered cross: %v", got)
	}
	if got := merged.RGBAAt(4, 4); got == original.RGBAAt(4, 4) {
		t.Fatal("center was not merged")
	}
}

func TestDerivedMaps(t *testing.T) {
	height := image.NewGray(image.Rect(0, 0, 3, 3))
	for y := 0; y < 3; y++ {
		for x := 0; x < 3; x++ {
			height.SetGray(x, y, color.Gray{Y: uint8(x * 100)})
		}
	}
	clampMap := Normal(height, 1, Clamp, GreenDown)
	wrapMap := Normal(height, 1, Wrap, GreenDown)
	for _, tc := range []struct {
		name string
		img  *image.NRGBA
		x    int
		want color.NRGBA
	}{
		{"clamp interior", clampMap, 1, color.NRGBA{49, 128, 228, 255}},
		{"clamp left edge", clampMap, 0, color.NRGBA{81, 128, 246, 255}},
		{"wrap interior", wrapMap, 1, color.NRGBA{49, 128, 228, 255}},
		{"wrap left edge", wrapMap, 0, color.NRGBA{174, 128, 246, 255}},
	} {
		if got := tc.img.NRGBAAt(tc.x, 1); got != tc.want {
			t.Errorf("%s: got %v, want %v", tc.name, got, tc.want)
		}
	}
	if again := Normal(height, 1, Wrap, GreenDown); !bytes.Equal(again.Pix, wrapMap.Pix) {
		t.Error("Normal output differs between runs")
	}
	rough := Roughness(height, 1)
	if got := rough.GrayAt(0, 1).Y; got == rough.GrayAt(2, 1).Y {
		t.Fatal("roughness did not invert height")
	}
}

func TestNormalGreenAxis(t *testing.T) {
	// Height rises toward increasing image y, so the surface faces up the image (-y).
	height := image.NewGray(image.Rect(0, 0, 3, 3))
	for y := 0; y < 3; y++ {
		for x := 0; x < 3; x++ {
			height.SetGray(x, y, color.Gray{Y: uint8(y * 100)})
		}
	}
	if got := Normal(height, 1, Clamp, GreenDown).NRGBAAt(1, 1); got.G != 49 || got.R != 128 {
		t.Errorf("GreenDown: got %v, want G=49 (pointing to -y) and R=128", got)
	}
	if got := Normal(height, 1, Clamp, GreenUp).NRGBAAt(1, 1); got.G != 206 || got.R != 128 {
		t.Errorf("GreenUp: got %v, want G=206 (pointing up) and R=128", got)
	}
}

func TestHeightBlurWrapKeepsTileSeamless(t *testing.T) {
	tile := image.NewGray(image.Rect(0, 0, 4, 1))
	for x, v := range []uint8{0, 0, 0, 200} {
		tile.SetGray(x, 0, color.Gray{Y: v})
	}
	wrapped := Height(tile, 1, Wrap)
	// With wrap sampling, pixel 0 averages pixels 3, 0 and 1.
	if got := wrapped.GrayAt(0, 0).Y; got != 66 {
		t.Errorf("wrap blur at left edge: got %d, want 66", got)
	}
	clamped := Height(tile, 1, Clamp)
	if got := clamped.GrayAt(0, 0).Y; got != 0 {
		t.Errorf("clamp blur at left edge: got %d, want 0", got)
	}
}

func TestPowerOfTwoSize(t *testing.T) {
	for _, tc := range []struct {
		n, want int
	}{
		{0, 1},
		{1, 1},
		{2, 2},
		{3, 4},
		{4, 4},
		{5, 8},
		{100, 128},
		{1024, 1024},
		{1025, 2048},
	} {
		if got := PowerOfTwoSize(tc.n); got != tc.want {
			t.Errorf("PowerOfTwoSize(%d) = %d, want %d", tc.n, got, tc.want)
		}
	}
}

func TestScaleKeepsWrapSeamAndIsDeterministic(t *testing.T) {
	tile := image.NewRGBA(image.Rect(0, 0, 4, 4))
	for y := 0; y < 4; y++ {
		for x := 0; x < 4; x++ {
			v := uint8(((x%3)*31 + (y%3)*17) % 256)
			tile.SetRGBA(x, y, color.RGBA{v, v, v, 255})
		}
	}
	if got := Check(tile); !got.Pass {
		t.Fatalf("source tile is not seamless: %+v", got)
	}
	scaled := Scale(tile, 8, 8, Wrap)
	if got := Check(scaled); !got.Pass {
		t.Fatalf("wrap scaling put a seam back: %+v", got)
	}
	if again := Scale(tile, 8, 8, Wrap); !bytes.Equal(again.Pix, scaled.Pix) {
		t.Fatal("Scale output differs between runs")
	}
	ramp := image.NewRGBA(image.Rect(0, 0, 4, 1))
	for x, v := range []uint8{0, 0, 0, 200} {
		ramp.SetRGBA(x, 0, color.RGBA{v, v, v, 255})
	}
	if got := Scale(ramp, 8, 1, Wrap).RGBAAt(5, 0).R; got < 30 || got > 70 {
		t.Fatalf("interpolated value = %d, want the 0 and 200 blend near 50", got)
	}
	if got := Scale(tile, 8, 2, Clamp).Bounds(); got != image.Rect(0, 0, 8, 2) {
		t.Fatalf("clamp scale bounds = %v, want 8x2", got)
	}
}
