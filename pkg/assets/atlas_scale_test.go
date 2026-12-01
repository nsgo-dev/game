package assets_test

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/assets"
	"github.com/nsgo-dev/game/pkg/project"
	"github.com/nsgo-dev/game/pkg/quality"
	"github.com/nsgo-dev/game/pkg/sprite"
	"github.com/nsgo-dev/game/pkg/tooling/assetbuild"
	"github.com/nsgo-dev/game/pkg/tooling/gamedebug"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestAtlasScaleLoadsVariantFallsBackAndMatchesPoints(t *testing.T) {
	// Build a real multi-scale atlas (1x and 0.5x) plus a 1x-only atlas via assetbuild.
	dir := t.TempDir()
	mustWrite := func(rel string, data []byte) {
		t.Helper()
		full := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	mustWrite(project.FileName, []byte(`version: 1
name: ScaledAtlases
id: dev.example.scaled
appVersion: '1'
window: {width: 320, height: 240}
assets:
  atlases:
    - name: actors
      in: art/actors
      out: atlases
      scales: [1, 0.5]
    - name: solo
      in: art/solo
      out: atlases
`))

	makeSpritePNG := func(w, h, margin int, c color.NRGBA) []byte {
		img := image.NewNRGBA(image.Rect(0, 0, w, h))
		for y := margin; y < h-margin; y++ {
			for x := margin; x < w-margin; x++ {
				img.SetNRGBA(x, y, c)
			}
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	mustWrite("art/actors/hero.png", makeSpritePNG(32, 32, 4, color.NRGBA{R: 220, G: 40, B: 60, A: 255}))
	mustWrite("art/actors/hero.png.import.yaml", []byte(`version: 1
image:
  pivot:
    default: [0.5, 1]
  points:
    muzzle: [26, 12]
`))
	mustWrite("art/solo/coin.png", makeSpritePNG(16, 16, 2, color.NRGBA{R: 240, G: 200, B: 40, A: 255}))

	pf, err := project.ReadFS(os.DirFS(dir))
	if err != nil {
		t.Fatalf("project.ReadFS: %v", err)
	}
	builder := &assetbuild.Builder{Root: dir}
	if _, err := builder.Build(context.Background(), pf.Assets); err != nil {
		t.Fatalf("assetbuild.Build: %v", err)
	}

	pngSize := func(rel string) core.Size {
		t.Helper()
		f, err := os.Open(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		cfg, err := png.DecodeConfig(f)
		if err != nil {
			t.Fatal(err)
		}
		return core.Size{Width: core.Points(cfg.Width), Height: core.Points(cfg.Height)}
	}

	sel, err := quality.NewSelector(quality.DefaultConfig(), quality.Device{OS: core.OSAndroid})
	if err != nil {
		t.Fatal(err)
	}
	if sel.Level() != quality.Low || sel.AtlasScale() != 0.5 {
		t.Fatalf("selector started at level=%v atlasScale=%v, want low / 0.5", sel.Level(), sel.AtlasScale())
	}

	mem := gamedebug.NewMemoryTracker()
	var mgr *assets.Manager
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		mgr = assets.NewManager(cx,
			assets.WithFS(os.DirFS(dir)),
			assets.WithAtlasScale(sel.AtlasScale),
			assets.WithMemoryTracker(mem),
		)
		mgr.Group("level1").
			AddAtlas("actors", "asset:atlases/actors.json", core.Src("asset:atlases/actors.png")).
			AddAtlas("solo", "asset:atlases/solo.json", core.Src("asset:atlases/solo.png"))
		return core.View{}
	}, func(a *nsgotest.App) {
		a.ImageSizes = map[string]core.Size{
			"asset:atlases/actors.png":      pngSize("atlases/actors.png"),
			"asset:atlases/actors@0.5x.png": pngSize("atlases/actors@0.5x.png"),
			"asset:atlases/solo.png":        pngSize("atlases/solo.png"),
		}
	})

	// 1. Load on Low quality (atlas_scale 0.5): actors resolves @0.5x, solo falls back to 1x.
	var loadErr error
	app.Post(func() {
		mgr.LoadGroup("level1", func(err error) { loadErr = err })
	})
	app.WaitUntil(time.Second, func() bool { return mgr.Group("level1").Done() })
	if loadErr != nil {
		t.Fatalf("LoadGroup (Low): %v", loadErr)
	}

	var (
		lowActors *sprite.Atlas
		lowSolo   *sprite.Atlas
		lowStats  assets.GroupStats
	)
	app.Post(func() {
		lowActors, _ = mgr.Atlas("actors")
		lowSolo, _ = mgr.Atlas("solo")
		lowStats = mgr.Group("level1").Stats()
	})
	app.Settle()

	if lowActors == nil || lowActors.Image.URI != "asset:atlases/actors@0.5x.png" {
		t.Fatalf("Low actors image URI = %v, want asset:atlases/actors@0.5x.png", lowActors)
	}
	if lowActors.Image.Density() != 0.5 {
		t.Fatalf("Low actors image density = %v, want 0.5", lowActors.Image.Density())
	}
	if lowSolo == nil || lowSolo.Image.URI != "asset:atlases/solo.png" {
		t.Fatalf("Low solo fallback image URI = %v, want asset:atlases/solo.png", lowSolo)
	}
	if lowStats.Assets[0].URI != "asset:atlases/actors@0.5x.json" || lowStats.Assets[0].ImageURI != "asset:atlases/actors@0.5x.png" {
		t.Fatalf("Low actors stats = %+v", lowStats.Assets[0])
	}
	lowTrackedBytes := mem.GroupBytes("level1")

	// 2. Switching quality to High while loaded does NOT hot-swap the loaded atlas.
	if err := sel.SetSetting("high"); err != nil {
		t.Fatal(err)
	}
	var stillLow *sprite.Atlas
	app.Post(func() {
		mgr.LoadGroup("level1", func(err error) {
			if err != nil {
				t.Errorf("idempotent LoadGroup: %v", err)
			}
		})
		stillLow, _ = mgr.Atlas("actors")
	})
	app.Settle()
	if stillLow != lowActors || stillLow.Image.URI != "asset:atlases/actors@0.5x.png" {
		t.Fatalf("changing scale hot-swapped loaded atlas: got %+v", stillLow)
	}

	// 3. Release and reload on High quality loads the 1x atlas.
	app.Post(func() {
		mgr.ReleaseGroup("level1")
		mgr.LoadGroup("level1", func(err error) { loadErr = err })
	})
	app.WaitUntil(time.Second, func() bool { return mgr.Group("level1").Done() })
	if loadErr != nil {
		t.Fatalf("LoadGroup (High): %v", loadErr)
	}

	var highActors *sprite.Atlas
	app.Post(func() {
		highActors, _ = mgr.Atlas("actors")
	})
	app.Settle()

	if highActors == nil || highActors.Image.URI != "asset:atlases/actors.png" {
		t.Fatalf("High actors image URI = %v, want asset:atlases/actors.png", highActors)
	}
	if highActors.PageWidth <= lowActors.PageWidth || highActors.PageHeight <= lowActors.PageHeight {
		t.Fatalf("High page %dx%d should be larger than Low page %dx%d", highActors.PageWidth, highActors.PageHeight, lowActors.PageWidth, lowActors.PageHeight)
	}
	highTrackedBytes := mem.GroupBytes("level1")
	if lowTrackedBytes >= highTrackedBytes {
		t.Fatalf("Low tracked bytes (%d) should be less than High tracked bytes (%d)", lowTrackedBytes, highTrackedBytes)
	}

	// 4. Frames from 0.5x and 1x compare equal in points.
	fLow := lowActors.Frames["hero.png"]
	fHigh := highActors.Frames["hero.png"]
	if fLow.W != fHigh.W || fLow.H != fHigh.H || fLow.Width != fHigh.Width || fLow.Height != fHigh.Height ||
		fLow.OffsetX != fHigh.OffsetX || fLow.OffsetY != fHigh.OffsetY ||
		fLow.PivotX != fHigh.PivotX || fLow.PivotY != fHigh.PivotY ||
		!reflect.DeepEqual(fLow.Points, fHigh.Points) {
		t.Fatalf("hero.png differs in points:\nlow:  %+v\nhigh: %+v", fLow, fHigh)
	}

	// 5. SetAtlasScale overrides callback for next load, and invalid scales load 1x.
	app.Post(func() {
		mgr.SetAtlasScale(0.5)
		mgr.ReleaseGroup("level1")
		mgr.LoadGroup("level1", func(err error) { loadErr = err })
	})
	app.WaitUntil(time.Second, func() bool { return mgr.Group("level1").Done() })
	if loadErr != nil {
		t.Fatalf("LoadGroup (SetAtlasScale 0.5): %v", loadErr)
	}
	var setHalf *sprite.Atlas
	app.Post(func() { setHalf, _ = mgr.Atlas("actors") })
	app.Settle()
	if setHalf == nil || setHalf.Image.URI != "asset:atlases/actors@0.5x.png" {
		t.Fatalf("SetAtlasScale(0.5) loaded %+v, want @0.5x", setHalf)
	}

	// One-off Manager.LoadAtlas also resolves variant and falls back.
	var (
		oneOffActors *sprite.Atlas
		oneOffSolo   *sprite.Atlas
		oneOffDone   int
	)
	app.Post(func() {
		mgr.LoadAtlas("asset:atlases/actors.json", core.Src("asset:atlases/actors.png"), func(a *sprite.Atlas, err error) {
			if err != nil {
				t.Errorf("LoadAtlas actors: %v", err)
			}
			oneOffActors = a
			oneOffDone++
		})
		mgr.LoadAtlas("asset:atlases/solo.json", core.Src("asset:atlases/solo.png"), func(a *sprite.Atlas, err error) {
			if err != nil {
				t.Errorf("LoadAtlas solo: %v", err)
			}
			oneOffSolo = a
			oneOffDone++
		})
	})
	app.WaitUntil(time.Second, func() bool { return oneOffDone == 2 })
	if oneOffActors == nil || oneOffActors.Image.URI != "asset:atlases/actors@0.5x.png" {
		t.Fatalf("LoadAtlas actors = %+v, want @0.5x", oneOffActors)
	}
	if oneOffSolo == nil || oneOffSolo.Image.URI != "asset:atlases/solo.png" {
		t.Fatalf("LoadAtlas solo = %+v, want fallback 1x", oneOffSolo)
	}

	// Non-positive, >= 1, NaN, and Inf scales fall back to full resolution.
	for _, s := range []float32{0, -0.5, 1, 2, float32(math.NaN()), float32(math.Inf(1))} {
		app.Post(func() {
			mgr.SetAtlasScale(s)
			mgr.ReleaseGroup("level1")
			mgr.LoadGroup("level1", func(err error) { loadErr = err })
		})
		app.WaitUntil(time.Second, func() bool { return mgr.Group("level1").Done() })
		if loadErr != nil {
			t.Fatalf("LoadGroup(scale=%v): %v", s, loadErr)
		}
		var a *sprite.Atlas
		app.Post(func() { a, _ = mgr.Atlas("actors") })
		app.Settle()
		if a == nil || a.Image.URI != "asset:atlases/actors.png" {
			t.Fatalf("SetAtlasScale(%v) loaded %+v, want 1x", s, a)
		}
	}

	// Inline-data images are not paired with reduced-scale JSON variants.
	app.Post(func() {
		mgr.SetAtlasScale(0.5)
		mgr.Group("inline").AddAtlas("inlineActors", "asset:atlases/actors.json", core.ImageSource{Data: []byte("inline-1x")})
		mgr.LoadGroup("inline", func(err error) { loadErr = err })
	})
	app.WaitUntil(time.Second, func() bool { return mgr.Group("inline").Done() })
	if loadErr != nil {
		t.Fatalf("LoadGroup(inline): %v", loadErr)
	}
	var inlineAtlas *sprite.Atlas
	app.Post(func() { inlineAtlas, _ = mgr.Atlas("inlineActors") })
	app.Settle()
	if inlineAtlas == nil || inlineAtlas.PageWidth != highActors.PageWidth {
		t.Fatalf("inline image atlas = %+v, want full-scale JSON (PageWidth %d)", inlineAtlas, highActors.PageWidth)
	}
}
