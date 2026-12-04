package assetbuild_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/nsgo-dev/game/pkg/text"
	"github.com/nsgo-dev/game/pkg/tooling/assetbuild"
)

// testdata/arabic/NotoSansArabic-subset.ttf is Noto Sans Arabic Regular (SIL Open Font License, OFL.txt beside it) cut down with fontTools to the space, alef, beh, seen, lam, meem and fatha, keeping its OpenType layout, and to beh's presentation forms: beh's forms bake from the cmap, and the other letters', which the subset leaves out of the cmap, from the font's substitutions.
//
//	pyftsubset NotoSansArabic-Regular.ttf --unicodes=U+0020,U+0627,U+0628,U+0633,U+0644,U+0645,U+064E,U+FE8F-FE92 --layout-features='*' --no-hinting --name-IDs='*'
func TestFontBakesArabicPresentationForms(t *testing.T) {
	ttf, err := os.ReadFile("testdata/arabic/NotoSansArabic-subset.ttf")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	writeFile(t, filepath.Join(root, "fonts/arabic.ttf"), ttf)
	writeFile(t, filepath.Join(root, "game.yaml"), []byte(fontCharsProjectHead+`assets:
  fonts:
    - in: fonts/arabic.ttf
      out: assets/fonts/dialogue.fnt
      size: 32
      chars: " بسلامَ"
`))
	r := build(t, root, assetbuild.Builder{})
	if w := r.Targets[0].Warnings; len(w) != 0 {
		t.Fatalf("warnings = %v", w)
	}
	f := loadFont(t, root, "assets/fonts/dialogue.fnt")
	forms := text.ArabicPresentationForms(" بسلامَ")
	if len(forms) != 20 {
		t.Fatalf("%d presentation forms, want 20 (beh, seen, lam, meem: 4 each; alef: 2; lam-alef: 2)", len(forms))
	}
	for _, form := range forms {
		g, ok := f.Glyphs[form.Rune]
		if !ok {
			t.Errorf("no glyph for %U (%+v)", form.Rune, form)
			continue
		}
		if g.XAdvance <= 0 || g.Frame.W <= 0 || g.Frame.H <= 0 {
			t.Errorf("glyph for %U = %+v, want ink and an advance", form.Rune, g)
		}
	}
	// Joined forms are not the isolated letter: seen's initial form drops its final bowl, and the lam-alef ligature is one glyph narrower than lam and alef apart.
	if iso, ini := f.Glyphs[0xFEB1], f.Glyphs[0xFEB3]; ini.XAdvance >= iso.XAdvance {
		t.Errorf("seen: initial advance %v, isolated %v; want the initial narrower", ini.XAdvance, iso.XAdvance)
	}
	if lig, lam, alef := f.Glyphs[0xFEFB], f.Glyphs['ل'], f.Glyphs['ا']; lig.XAdvance >= lam.XAdvance+alef.XAdvance {
		t.Errorf("lam-alef advance %v, lam %v + alef %v; want the ligature narrower", lig.XAdvance, lam.XAdvance, alef.XAdvance)
	}
	var got []rune
	for _, p := range f.Layout("سلام", 0, 0, text.Options{}) {
		got = append(got, p.Rune)
	}
	if want := []rune{0xFEE1, 0xFEFC, 0xFEB3}; !reflect.DeepEqual(got, want) {
		t.Fatalf("Layout(سلام) = %U, want %U", got, want)
	}

	// The forms come from the characters, so a second build changes nothing.
	again := build(t, root, assetbuild.Builder{})
	wantStatuses(t, again, map[string]assetbuild.Status{"font assets/fonts/dialogue.fnt": assetbuild.UpToDate})
}
