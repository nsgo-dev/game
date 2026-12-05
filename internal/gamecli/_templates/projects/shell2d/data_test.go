package main

import (
	"bytes"
	"strings"
	"testing"
)

// TestDataFilesAreCanonical checks that the data files are in the form encodeCanonical writes, so an edit and a tool's rewrite of them diff the same, and prints that form when one is not.
func TestDataFilesAreCanonical(t *testing.T) {
	for _, c := range []struct {
		name string
		data []byte
		v    any
	}{
		{"data/tuning.yaml", tuningYAML, gameTuning},
		{"data/credits.yaml", creditsYAML, gameCredits},
	} {
		got, err := encodeCanonical(c.v)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if !bytes.Equal(got, c.data) {
			t.Errorf("%s is not canonical; write it as:\n%s", c.name, got)
		}
	}
}

// TestDataFilesRefuseWhatTheGameCannotPlay checks that an unknown field, another version and an unplayable value are refused with the file's name.
func TestDataFilesRefuseWhatTheGameCannotPlay(t *testing.T) {
	for _, c := range []struct {
		name, from, to, want string
	}{
		{"unknown field", "  radius: 14\n", "  radius: 14\n  shield: 3\n", "shield"},
		{"version", "version: 1\n", "version: 2\n", "version 2"},
		{"star chance", "starChance: 0.45", "starChance: 1.5", "starChance"},
		{"ship outside", "  line: 500\n", "  line: 900\n", "ship: line"},
	} {
		t.Run(c.name, func(t *testing.T) {
			data := strings.Replace(string(tuningYAML), c.from, c.to, 1)
			if data == string(tuningYAML) {
				t.Fatalf("%q is not in data/tuning.yaml", c.from)
			}
			_, err := parseTuning([]byte(data))
			if err == nil || !strings.Contains(err.Error(), "data/tuning.yaml") || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("parseTuning = %v, want an error about %s in data/tuning.yaml", err, c.want)
			}
		})
	}
	if _, err := parseCredits([]byte("version: 1\ngroups:\n  - title:\n      zh: 空\n    entries: []\n")); err == nil || !strings.Contains(err.Error(), "data/credits.yaml") {
		t.Fatalf("parseCredits accepted a group without an English title: %v", err)
	}
}
