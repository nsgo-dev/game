package sceneformat_test

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/sceneformat"
)

func TestScreenEffectsRoundTripAndValidation(t *testing.T) {
	raw := []byte("version: 4\nname: fx\nenvironment:\n  screenEffects:\n    - effect: vignette\n      uniforms: {strength: 0.8, radius: 0.3, softness: 0.6, color: '#112233'}\nlayers: []\n")
	doc, err := sceneformat.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := sceneformat.Encode(doc)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), "screenEffects:") {
		t.Fatalf("encoded scene omitted screenEffects: %s", encoded)
	}
	if _, err := sceneformat.Parse([]byte("version: 4\nenvironment:\n  screenEffects: [{effect: scanline}]\nlayers: []\n")); err == nil || !strings.Contains(err.Error(), "screenEffects") {
		t.Fatalf("unknown effect error = %v", err)
	}
	if _, err := sceneformat.Parse([]byte("version: 4\nenvironment:\n  screenEffects: [{effect: vignette, uniforms: {bogus: 1}}]\nlayers: []\n")); err == nil || !strings.Contains(err.Error(), "uniforms") {
		t.Fatalf("unknown uniform error = %v", err)
	}
	if _, err := sceneformat.Parse([]byte("version: 4\nenvironment:\n  screenEffects: [{effect: vignette, uniforms: {strength: .nan}}]\nlayers: []\n")); err == nil || !strings.Contains(err.Error(), "strength") {
		t.Fatalf("non-finite uniform error = %v", err)
	}
	if _, err := sceneformat.Parse([]byte("version: 4\nenvironment:\n  screenEffects: [{effect: vignette, uniforms: {color: 'not-a-color'}}]\nlayers: []\n")); err == nil || !strings.Contains(err.Error(), "color") {
		t.Fatalf("bad color error = %v", err)
	}
	if _, err := sceneformat.Parse([]byte("version: 3\nenvironment:\n  screenEffects: [{effect: vignette}]\nlayers: []\n")); err == nil || !strings.Contains(err.Error(), "version") {
		t.Fatalf("version error = %v", err)
	}
}
