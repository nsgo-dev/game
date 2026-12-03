package steamworks

import (
	"slices"
	"testing"
)

type textResult struct {
	text      string
	submitted bool
}

func TestShowTextInputDeliversOneResult(t *testing.T) {
	r := newTestRoot(t)
	drv := NewFakeDriver()
	c := openFake(t, r.root, drv)

	var got []textResult
	if !c.ShowTextInput("Hero name", "Ada", 0, false, false, func(text string, submitted bool) {
		got = append(got, textResult{text, submitted})
	}) {
		t.Fatal("ShowTextInput returned false with the keyboard available")
	}
	want := []FakeGamepadTextInput{{Description: "Hero name", Existing: "Ada", MaxChars: defaultTextInputMax}}
	if reqs := drv.GamepadTextInputs(); !slices.Equal(reqs, want) {
		t.Fatalf("requests = %+v, want %+v", reqs, want)
	}
	if c.ShowTextInput("Second", "", 8, true, true, func(string, bool) { t.Error("second keyboard result delivered") }) {
		t.Fatal("ShowTextInput opened a second keyboard while the first was open")
	}

	drv.EmitGamepadTextInput(true, "Ada Lovelace", 480)
	r.frame()
	if !slices.Equal(got, []textResult{{"Ada Lovelace", true}}) {
		t.Fatalf("results = %+v", got)
	}

	// A later dismissal belongs to no request and must not reach done again.
	drv.EmitGamepadTextInput(false, "", 480)
	r.frame()
	if len(got) != 1 {
		t.Fatalf("done ran %d times, want once", len(got))
	}

	if !c.ShowTextInput("Password", "", 12, true, true, func(text string, submitted bool) {
		got = append(got, textResult{text, submitted})
	}) {
		t.Fatal("ShowTextInput refused after the first keyboard closed")
	}
	if reqs := drv.GamepadTextInputs(); len(reqs) != 2 || reqs[1] != (FakeGamepadTextInput{Description: "Password", MaxChars: 12, MultiLine: true, Password: true}) {
		t.Fatalf("requests = %+v", reqs)
	}
	drv.EmitGamepadTextInput(false, "", 480)
	r.frame()
	if !slices.Equal(got, []textResult{{"Ada Lovelace", true}, {"", false}}) {
		t.Fatalf("results after cancel = %+v", got)
	}
}

func TestShowTextInputUnavailable(t *testing.T) {
	r := newTestRoot(t)
	drv := NewFakeDriver()
	drv.GamepadKeyboardUnavailable = true
	c := openFake(t, r.root, drv)

	if c.ShowTextInput("Name", "", 0, false, false, func(string, bool) { t.Error("done ran for a keyboard that never opened") }) {
		t.Fatal("ShowTextInput returned true without a keyboard")
	}
	drv.EmitGamepadTextInput(true, "stray", 480)
	r.frame()

	drv.GamepadKeyboardUnavailable = false
	opened := false
	if !c.ShowTextInput("Name", "", 0, false, false, func(string, bool) { opened = true }) {
		t.Fatal("a failed ShowTextInput left the keyboard marked open")
	}
	drv.EmitGamepadTextInput(true, "ok", 480)
	r.frame()
	if !opened {
		t.Fatal("done did not run after the keyboard became available")
	}

	var nilClient *Client
	if nilClient.ShowTextInput("Name", "", 0, false, false, func(string, bool) {}) {
		t.Fatal("nil client opened a keyboard")
	}
	if c.ShowTextInput("Name", "", 0, false, false, nil) {
		t.Fatal("ShowTextInput opened a keyboard without done")
	}
}
