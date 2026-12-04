package resource_test

import (
	"image"
	"image/color"
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gametest"
	"github.com/nsgo-dev/game/pkg/gameui"
	"github.com/nsgo-dev/game/pkg/resource"
	"github.com/nsgo-dev/nsgo/core"
)

var pauseText = map[string]string{
	"pause.title":    "Paused",
	"pause.resume":   "Resume",
	"pause.restart":  "Restart",
	"pause.settings": "Settings",
	"pause.quit":     "Quit",
}

// renderPause builds testdata/pause/pause.screen.yaml drawing with the theme file at themePath and rasterizes it at the screen's design size.
func renderPause(t *testing.T, fsys fs.FS, themePath string) (*gameui.BuiltScreen, *image.RGBA) {
	t.Helper()
	doc, err := gameui.LoadScreenFS(fsys, "pause.screen.yaml")
	if err != nil {
		t.Fatalf("LoadScreenFS: %v", err)
	}
	doc.Theme = themePath
	built, err := gameui.BuildScreen(doc, gameui.ScreenBuildOptions{
		Text:   func(key string) string { return pauseText[key] },
		Themes: resource.ScreenThemes(resource.NewLibrary(fsys), nil, nil),
	})
	if err != nil {
		t.Fatalf("BuildScreen(%s): %v", themePath, err)
	}
	d := &core.Drawing{}
	built.Root.Draw(d, core.Bounds{Size: core.Size{Width: 640, Height: 360}})
	return built, gametest.RenderOps(640, 360, d, gametest.RenderOptions{Background: color.RGBA{R: 0x3a, G: 0x4a, B: 0x5a, A: 255}})
}

// pixelAt returns the pixel at the center of widget w, nudged by dx points, in the 1:1 render of a 640x360 screen.
func pixelAt(img *image.RGBA, w gameui.Widget, dx int) color.RGBA {
	b := w.Bounds()
	return img.RGBAAt(int(b.Origin.X)+dx, int(b.Origin.Y+b.Size.Height/2))
}

func TestScreenThemesPauseInTwoThemes(t *testing.T) {
	fsys := os.DirFS("testdata/pause")

	forest, forestImg := renderPause(t, fsys, "themes/forest.theme.yaml")
	if got, want := pixelAt(forestImg, forest.Nodes["resume"], 4), (color.RGBA{R: 0x2b, G: 0x3a, B: 0x2e, A: 255}); got != want {
		t.Errorf("forest resume fill = %v, want the button type's box %v", got, want)
	}
	if got, want := pixelAt(forestImg, forest.Nodes["quit"], 4), (color.RGBA{R: 0x6e, G: 0x2a, B: 0x24, A: 255}); got != want {
		t.Errorf("forest quit fill = %v, want the danger_button variation's box %v", got, want)
	}
	gametest.AssertGolden(t, "pause_forest", forestImg)

	ember, emberImg := renderPause(t, fsys, "themes/ember.theme.yaml")
	if got, want := pixelAt(emberImg, ember.Nodes["quit"], 4), (color.RGBA{R: 0xf1, G: 0xc4, B: 0x0f, A: 255}); got != want {
		t.Errorf("ember quit fill = %v, want the danger_button variation's box %v", got, want)
	}
	// Ember's button box has no fill, so the panel shows through it.
	if got, want := pixelAt(emberImg, ember.Nodes["resume"], 4), (color.RGBA{R: 0x17, G: 0x1a, B: 0x21, A: 255}); got != want {
		t.Errorf("ember resume fill = %v, want the panel %v behind an unfilled box", got, want)
	}
	gametest.AssertGolden(t, "pause_ember", emberImg)

	for _, path := range []string{"themes/forest.theme.yaml", "themes/ember.theme.yaml"} {
		doc, err := gameui.LoadScreenFS(fsys, "pause.screen.yaml")
		if err != nil {
			t.Fatalf("LoadScreenFS: %v", err)
		}
		data, err := fs.ReadFile(fsys, path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		th, err := resource.ParseAs[*resource.Theme](data)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		base := gameui.DefaultTheme()
		base.Font.Size = core.Points(gameui.DefaultScreenFontSize)
		applied := th.Apply(base)
		for _, is := range gameui.CheckScreen(doc, gameui.ScreenCheckOptions{Theme: &applied}) {
			if is.Code == gameui.IssueLowContrast || is.Code == gameui.IssueUnknownVariation {
				t.Errorf("%s: %s", path, is.Message)
			}
		}
	}
}

func TestScreenThemesErrors(t *testing.T) {
	fsys := os.DirFS("testdata")
	load := resource.ScreenThemes(resource.NewLibrary(fsys), nil, nil)
	if _, err := load("stone.material.yaml"); err == nil || !strings.Contains(err.Error(), "want theme") {
		t.Fatalf("loading a material as a theme: err = %v, want a kind mismatch", err)
	}
	if _, err := load("missing.theme.yaml"); err == nil {
		t.Fatal("loading a missing theme succeeded")
	}
	base := gameui.DefaultTheme()
	base.Accent = core.RGB(0x123456)
	th, err := resource.ScreenThemes(resource.NewLibrary(fsys), &base, nil)("menu.theme.yaml")
	if err != nil {
		t.Fatalf("load menu.theme.yaml: %v", err)
	}
	if th.Accent != core.RGB(0xf97316) || th.Font.Family != "Inter" || th.Track != base.Track {
		t.Fatalf("theme = %+v, want menu.theme.yaml over base", th)
	}
}
