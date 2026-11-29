package text

import "testing"

func TestSDFOptionsDrawEffectsOutline(t *testing.T) {
	st := SDFOptions{Effects: TextEffects{Outline: 0.1, OutlineColor: 0xff0000ff}}.style()
	if st.outline != 0.1 || st.outlineColor != 0xff0000ff {
		t.Fatalf("Effects outline not drawn: %+v", st)
	}
	st = SDFOptions{Outline: 0.2, OutlineColor: 0x00ff00ff, Effects: TextEffects{Outline: 0.1, OutlineColor: 0xff0000ff}}.style()
	if st.outline != 0.2 || st.outlineColor != 0x00ff00ff {
		t.Fatalf("SDFOptions.Outline should win over Effects: %+v", st)
	}
	st = SDFOptions{Effects: TextEffects{Outline: 0.1}}.style()
	if st.outline != 0 || st.outlineColor != 0 {
		t.Fatalf("an outline without a color must draw nothing: %+v", st)
	}
}
