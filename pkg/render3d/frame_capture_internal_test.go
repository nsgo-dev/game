//go:build !release

package render3d

import (
	"bytes"
	"encoding/binary"
	"image/color"
	"image/png"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo/gpu"
)

func TestEncodeTargetThumbnailEdgeCases(t *testing.T) {
	t.Run("zero and truncated inputs return nil", func(t *testing.T) {
		if b, w, h := encodeTargetThumbnailPNG(nil, 0, 4, 16, 16, false); b != nil || w != 0 || h != 0 {
			t.Fatalf("0-width returned (%d bytes, %dx%d)", len(b), w, h)
		}
		if b, w, h := encodeTargetThumbnailPNG(make([]byte, 8), 4, 4, 16, 16, false); b != nil || w != 0 || h != 0 {
			t.Fatalf("truncated RGBA8 returned (%d bytes, %dx%d)", len(b), w, h)
		}
		if b, w, h := encodeTargetThumbnailPNGWithFormat(make([]byte, 16), 4, 4, 16, 16, false, gpu.FormatRGBA16Float); b != nil || w != 0 || h != 0 {
			t.Fatalf("truncated RGBA16F returned (%d bytes, %dx%d)", len(b), w, h)
		}
	})

	t.Run("RGBA16F NaN +Inf -Inf and stride padding", func(t *testing.T) {
		const (
			w         = 2
			h         = 2
			rowStride = 24 // 16 bytes pixels + 8 bytes padding per row
		)
		raw := make([]byte, rowStride*h)
		putPixel := func(x, y int, r, g, b, a uint16) {
			off := y*rowStride + x*8
			binary.LittleEndian.PutUint16(raw[off:], r)
			binary.LittleEndian.PutUint16(raw[off+2:], g)
			binary.LittleEndian.PutUint16(raw[off+4:], b)
			binary.LittleEndian.PutUint16(raw[off+6:], a)
		}
		const (
			f16Zero   uint16 = 0x0000
			f16One    uint16 = 0x3c00
			f16PosInf uint16 = 0x7c00
			f16NegInf uint16 = 0xfc00
			f16NaN    uint16 = 0x7e00
		)
		putPixel(0, 0, f16PosInf, f16NaN, f16NegInf, f16One)
		putPixel(1, 0, f16One, f16Zero, f16Zero, f16PosInf)
		putPixel(0, 1, f16Zero, f16PosInf, f16Zero, f16NaN)
		putPixel(1, 1, f16Zero, f16Zero, f16PosInf, f16NegInf)

		pngBytes, tw, th := encodeTargetThumbnailPNGWithFormat(raw, w, h, 16, 16, false, gpu.FormatRGBA16Float)
		if len(pngBytes) == 0 || tw != w || th != h {
			t.Fatalf("encode RGBA16F returned (%d bytes, %dx%d)", len(pngBytes), tw, th)
		}
		img, err := png.Decode(bytes.NewReader(pngBytes))
		if err != nil {
			t.Fatalf("png.Decode: %v", err)
		}
		c00 := color.NRGBAModel.Convert(img.At(0, 0)).(color.NRGBA)
		if c00.R != 255 || c00.G != 0 || c00.B != 0 || c00.A != 255 {
			t.Fatalf("pixel (0,0) = %+v, want R=255 (+Inf) G=0 (NaN) B=0 (-Inf) A=255", c00)
		}
		c01 := color.NRGBAModel.Convert(img.At(0, 1)).(color.NRGBA)
		if c01.R != 0 || c01.G != 255 || c01.B != 0 || c01.A != 0 {
			t.Fatalf("pixel (0,1) stride-padded = %+v, want R=0 G=255 B=0 A=0", c01)
		}
		c11 := color.NRGBAModel.Convert(img.At(1, 1)).(color.NRGBA)
		if c11.B != 255 || c11.A != 0 {
			t.Fatalf("pixel (1,1) stride-padded = %+v, want B=255 A=0", c11)
		}
	})

	t.Run("RGBA8 stride padding equal to 8bpp size is not misdetected as RGBA16F", func(t *testing.T) {
		const (
			w         = 2
			h         = 2
			rowStride = 16 // 8 bytes pixels + 8 bytes padding => len(raw) == 32 == w*h*8
		)
		raw := make([]byte, rowStride*h)
		copy(raw[0:4], []byte{200, 10, 20, 255})
		copy(raw[4:8], []byte{10, 200, 20, 255})
		copy(raw[16:20], []byte{10, 20, 200, 255})
		copy(raw[20:24], []byte{255, 255, 0, 255})

		pngBytes, tw, th := encodeTargetThumbnailPNGWithFormat(raw, w, h, 16, 16, false, gpu.FormatRGBA8Unorm)
		if len(pngBytes) == 0 || tw != w || th != h {
			t.Fatalf("encode RGBA8 padded returned (%d bytes, %dx%d)", len(pngBytes), tw, th)
		}
		img, err := png.Decode(bytes.NewReader(pngBytes))
		if err != nil {
			t.Fatalf("png.Decode: %v", err)
		}
		c01 := color.RGBAModel.Convert(img.At(0, 1)).(color.RGBA)
		if c01 != (color.RGBA{R: 10, G: 20, B: 200, A: 255}) {
			t.Fatalf("pixel (0,1) = %+v, want {10 20 200 255}", c01)
		}
		c11 := color.RGBAModel.Convert(img.At(1, 1)).(color.RGBA)
		if c11 != (color.RGBA{R: 255, G: 255, B: 0, A: 255}) {
			t.Fatalf("pixel (1,1) = %+v, want {255 255 0 255}", c11)
		}
	})

	t.Run("Depth32F NaN +Inf -Inf and stride padding", func(t *testing.T) {
		const (
			w         = 2
			h         = 2
			rowStride = 16 // 8 bytes pixels + 8 bytes padding per row
		)
		raw := make([]byte, rowStride*h)
		putDepth := func(x, y int, d float32) {
			off := y*rowStride + x*4
			binary.LittleEndian.PutUint32(raw[off:], math.Float32bits(d))
		}
		putDepth(0, 0, float32(math.NaN()))
		putDepth(1, 0, float32(math.Inf(1)))
		putDepth(0, 1, float32(math.Inf(-1)))
		putDepth(1, 1, 0.5)

		pngBytes, tw, th := encodeTargetThumbnailPNGWithFormat(raw, w, h, 16, 16, true, gpu.FormatDepth32Float)
		if len(pngBytes) == 0 || tw != w || th != h {
			t.Fatalf("encode Depth32F returned (%d bytes, %dx%d)", len(pngBytes), tw, th)
		}
		img, err := png.Decode(bytes.NewReader(pngBytes))
		if err != nil {
			t.Fatalf("png.Decode: %v", err)
		}
		if c := color.RGBAModel.Convert(img.At(0, 0)).(color.RGBA); c.R != 0 || c.A != 255 {
			t.Fatalf("NaN depth = %+v, want R=0 A=255", c)
		}
		if c := color.RGBAModel.Convert(img.At(1, 0)).(color.RGBA); c.R != 255 || c.A != 255 {
			t.Fatalf("+Inf depth = %+v, want R=255 A=255", c)
		}
		if c := color.RGBAModel.Convert(img.At(0, 1)).(color.RGBA); c.R != 0 || c.A != 255 {
			t.Fatalf("-Inf depth = %+v, want R=0 A=255", c)
		}
		if c := color.RGBAModel.Convert(img.At(1, 1)).(color.RGBA); c.R < 127 || c.R > 128 || c.A != 255 {
			t.Fatalf("0.5 depth = %+v, want R~128 A=255", c)
		}
	})
}

func TestFrameCaptureMaxDrawsBounds(t *testing.T) {
	fc := NewFrameCapture()

	// Negative MaxDraws normalizes to 0 (unlimited).
	fc.Arm(FrameCaptureOptions{MaxDraws: -5, SkipTargetReadback: true})
	if fc.MaxDraws() != 0 {
		t.Fatalf("negative MaxDraws normalized to %d, want 0", fc.MaxDraws())
	}
	fc.BeginFrame(32, 32)
	fc.BeginPass("p", "opaque", CapturedTarget{}, nil, false)
	if !fc.RecordDraw(CapturedDraw{ObjectName: "a", Triangles: 2}) {
		t.Fatal("negative MaxDraws unexpectedly skipped draw")
	}
	fc.EndPass()
	fc.FinishFrame(nil)
	if got := fc.Last(); got == nil || got.ExecutedDraws != 1 || got.MaxDraws != 0 {
		t.Fatalf("after negative MaxDraws: %+v", got)
	}

	// MaxDraws exceeding total draws executes all draws with none skipped.
	fc.Arm(FrameCaptureOptions{MaxDraws: 100, SkipTargetReadback: true})
	fc.BeginFrame(32, 32)
	fc.BeginPass("p", "opaque", CapturedTarget{}, nil, false)
	for range 3 {
		if !fc.RecordDraw(CapturedDraw{ObjectName: "b", Triangles: 1}) {
			t.Fatal("MaxDraws > total draws unexpectedly skipped draw")
		}
	}
	fc.EndPass()
	fc.FinishFrame(nil)
	if got := fc.Last(); got == nil || got.TotalDraws != 3 || got.ExecutedDraws != 3 {
		t.Fatalf("after MaxDraws=100: %+v", got)
	}
}
