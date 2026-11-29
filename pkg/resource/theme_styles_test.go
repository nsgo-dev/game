package resource_test

import (
	"testing"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/resource"
)

func TestThemeStylesRoundTrip(t *testing.T) {
	th, err := resource.ParseAs[*resource.Theme]([]byte("type: theme\nversion: 1\nstyleBoxes:\n  button: {kind: flat, fill: '#223344', border: {width: 2, color: '#5d7a52'}, radius: 6}\n  dialog: {kind: image, image: ui/dialog.png}\ntypes:\n  button:\n    normal: {box: button, textColor: '#fff'}\n    pressed: {box: button, offset: {y: 1}}\n    font: {family: Forest Sans, size: 18}\nvariations:\n  danger: {base: button, normal: {box: danger}}\n  title: {base: label, font: {size: 32, weight: bold}}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if th.StyleBoxes["button"].Kind != "flat" || th.StyleBoxes["button"].Border.Width != 2 || th.Variations["danger"].Base != "button" || th.Variations["title"].Font.Size != 32 {
		t.Fatal("styles not decoded")
	}
	out, err := resource.Encode(th)
	if err != nil {
		t.Fatal(err)
	}
	again, err := resource.Parse(out)
	if err != nil {
		t.Fatalf("Parse(Encode) = %v\n%s", err, out)
	}
	out2, err := resource.Encode(again)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != string(out2) {
		t.Fatalf("encoding is not stable:\n%s\n---\n%s", out, out2)
	}
}

func TestThemeStylesRefuseInvalidStyles(t *testing.T) {
	const head = "type: theme\nversion: 1\n"
	for _, tc := range []struct{ name, body, field string }{
		{"UnknownKind", "styleBoxes:\n  b: {kind: gradient}\n", "styleBoxes.b.kind"},
		{"BadFill", "styleBoxes:\n  b: {kind: flat, fill: notacolor}\n", "styleBoxes.b.fill"},
		{"BadBorderColor", "styleBoxes:\n  b: {kind: line, border: {width: 1, color: notacolor}}\n", "styleBoxes.b.border.color"},
		{"NegativeRadius", "styleBoxes:\n  b: {kind: flat, radius: -1}\n", "styleBoxes.b.radius"},
		{"ImageWithoutPath", "styleBoxes:\n  b: {kind: image}\n", "styleBoxes.b.image"},
		{"FlatWithImage", "styleBoxes:\n  b: {kind: flat, image: ui/a.png}\n", "styleBoxes.b.image"},
		{"TypeFontWeight", "types:\n  button: {font: {weight: heavy}}\n", "types.button.font.weight"},
		{"VariationWithoutBase", "variations:\n  danger: {normal: {box: danger}}\n", "variations.danger.base"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := resource.Parse([]byte(head + tc.body))
			e, ok := loaderr.As(err)
			if !ok || e.Field != tc.field {
				t.Fatalf("Parse err = %v, want a *loaderr.Error at %s", err, tc.field)
			}
		})
	}
}
