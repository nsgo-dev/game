package gameui_test

import (
	"github.com/nsgo-dev/game/pkg/gameui"
	"testing"
)

func TestNormalizeTextInput(t *testing.T) {
	got := gameui.NormalizeTextInput("a\n界b", gameui.TextInputOptions{MaxLength: 3, PrintableOnly: true})
	if got != "a界b" {
		t.Fatalf("got %q", got)
	}
}

func TestNormalizeTextInputRemovesAllControlCharactersAndInvalidUTF8(t *testing.T) {
	got := gameui.NormalizeTextInput("a\u0085b\x7fc\td\xffe", gameui.TextInputOptions{PrintableOnly: true})
	if got != "abcd�e" {
		t.Fatalf("got %q", got)
	}
	if got := gameui.NormalizeTextInput("a\tb", gameui.TextInputOptions{}); got != "a\tb" {
		t.Fatalf("without PrintableOnly got %q", got)
	}
}
