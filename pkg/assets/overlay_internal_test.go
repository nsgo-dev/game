package assets

import (
	"context"
	"errors"
	"io/fs"
	"testing"

	"github.com/nsgo-dev/game/pkg/loaderr"
)

func TestParseWebOverlayJSON(t *testing.T) {
	raw := []byte(`{"version":1,"example":"caverun","files":{"vars.yaml":"version: 1\nvars: []\n"}}`)
	ov, err := parseWebOverlayJSON("caverun", raw)
	if err != nil {
		t.Fatalf("parseWebOverlayJSON: %v", err)
	}
	data, ok := ReadOverlayFile(ov, "vars.yaml", nil)
	if !ok || string(data) != "version: 1\nvars: []\n" {
		t.Fatalf("ReadOverlayFile = (%q, %v)", data, ok)
	}

	// Wrong version refused.
	if _, err := parseWebOverlayJSON("caverun", []byte(`{"version":2,"example":"caverun","files":{"vars.yaml":"x"}}`)); err == nil {
		t.Fatal("expected error for unsupported version")
	}
	// Example mismatch or missing example refused when app is specified.
	if _, err := parseWebOverlayJSON("slidegem", raw); err == nil {
		t.Fatal("expected error for example mismatch")
	}
	if _, err := parseWebOverlayJSON("caverun", []byte(`{"version":1,"files":{"vars.yaml":"x"}}`)); err == nil {
		t.Fatal("expected error for missing example")
	}
	// Path traversal refused.
	if _, err := parseWebOverlayJSON("caverun", []byte(`{"version":1,"example":"caverun","files":{"../escape":"x"}}`)); err == nil {
		t.Fatal("expected error for traversal path")
	}
	// Empty files map returns nil, nil.
	if ov, err := parseWebOverlayJSON("caverun", []byte(`{"version":1,"example":"caverun","files":{}}`)); err != nil || ov != nil {
		t.Fatalf("empty files = (%v, %v), want (nil, nil)", ov, err)
	}
}

func TestIsValidOverlayToken(t *testing.T) {
	for _, good := range []string{"ov-1-1", "abc_DEF_09"} {
		if !isValidOverlayToken(good) {
			t.Errorf("expected token %q to be valid", good)
		}
	}
	for _, bad := range []string{"", "../x", "a b", "a/b", "a?b=1"} {
		if isValidOverlayToken(bad) {
			t.Errorf("expected token %q to be invalid", bad)
		}
	}
}

func TestBuildWebOverlayStatusCapturesLoadErr(t *testing.T) {
	le := &loaderr.Error{
		File:     "vars.yaml",
		Line:     4,
		Column:   12,
		Field:    "vars[0].default",
		Problem:  "exceeds max 9",
		Expected: "<= 9",
		Fix:      "set default to at most 9",
	}
	status := buildWebOverlayStatus("caverun", "ov-1", []string{"vars.yaml", "game.yaml"}, le)
	if status.Type != webOverlayStatusType || status.Version != webOverlayProtocolVersion || status.Example != "caverun" {
		t.Fatalf("unexpected status header: %+v", status)
	}
	if len(status.Applied) != 2 || status.Applied[0] != "game.yaml" || status.Applied[1] != "vars.yaml" {
		t.Fatalf("expected sorted applied files, got %v", status.Applied)
	}
	if status.Error == nil || status.Error.File != "vars.yaml" || status.Error.Line != 4 || status.Error.Fix != "set default to at most 9" {
		t.Fatalf("unexpected status error: %+v", status.Error)
	}
}

func TestReadOverlayURICanceledAndMissing(t *testing.T) {
	ov, err := NewOverlayFS(map[string][]byte{
		"resources/level1.tmj": []byte("overlay-level"),
	})
	if err != nil {
		t.Fatalf("NewOverlayFS: %v", err)
	}
	if _, err := ov.Open("nope.yaml"); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("ov.Open(nope) err = %v, want fs.ErrNotExist", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := readOverlayURI(ov, ctx, "asset:level1.tmj"); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled readOverlayURI err = %v, want context.Canceled", err)
	}
}
