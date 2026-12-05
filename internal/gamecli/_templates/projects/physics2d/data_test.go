package main

import (
	"bytes"
	"strings"
	"testing"
)

// TestDataFilesAreCanonical checks that physics.yaml and levels.yaml are in the form EncodeTuning and EncodeLevels write, so loading and saving them changes nothing and a review sees only real edits.
func TestDataFilesAreCanonical(t *testing.T) {
	out, err := EncodeTuning(Physics)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out, physicsYAML) {
		t.Errorf("physics.yaml is not canonical; EncodeTuning writes:\n%s", out)
	}
	out, err = EncodeLevels(Levels, Physics)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out, levelsYAML) {
		t.Errorf("levels.yaml is not canonical; EncodeLevels writes:\n%s", out)
	}
}

// TestLevelsComeInTwoPacks checks the level select's layout: two packs of six levels, and at least one level whose bodies hang from joints that break.
func TestLevelsComeInTwoPacks(t *testing.T) {
	if len(Levels.Packs) != 2 {
		t.Fatalf("%d packs, want 2", len(Levels.Packs))
	}
	for _, p := range Levels.Packs {
		if n := len(Levels.PackLevels(p.ID)); n != levelColumns {
			t.Errorf("pack %s holds %d levels, want %d", p.ID, n, levelColumns)
		}
	}
	breakable := 0
	for _, l := range Levels.Levels {
		for _, j := range l.Joints {
			if j.BreakForce > 0 {
				breakable++
			}
		}
	}
	if breakable == 0 {
		t.Error("no level has a joint that breaks")
	}
}

func TestParseTuningRefusesBadFiles(t *testing.T) {
	valid := string(physicsYAML)
	if _, err := ParseTuning([]byte(valid)); err != nil {
		t.Fatalf("physics.yaml was refused: %v", err)
	}
	for _, tc := range []struct{ name, src, want string }{
		{"empty", "", "empty"},
		{"version", strings.Replace(valid, "version: 1", "version: 2", 1), "version 2"},
		{"unknown field", strings.Replace(valid, "  gravity: 900\n", "  gravity: 900\n  wind: 3\n", 1), "wind"},
		{"ground off the stage", strings.Replace(valid, "groundY: 820", "groundY: 900", 1), "groundY"},
		{"no gravity", strings.Replace(valid, "gravity: 900", "gravity: 0", 1), "gravity"},
		{"step rate", strings.Replace(valid, "stepRate: 60", "stepRate: 5", 1), "stepRate"},
		{"substeps", strings.Replace(valid, "substeps: 4", "substeps: 0", 1), "substeps"},
		{"slingshot under the ground", strings.Replace(valid, `"y": 660`, `"y": 850`, 1), "slingshot"},
		{"projectile", strings.Replace(valid, "radius: 20", "radius: 0", 1), "projectile"},
		{"material name", strings.Replace(valid, "name: wood", "name: Wood", 1), `name "Wood"`},
		{"material twice", strings.Replace(valid, "name: glass", "name: wood", 1), "defined twice"},
		{"friction", strings.Replace(valid, "friction: 0.3", "friction: 1.3", 1), "friction"},
		{"break speed", strings.Replace(valid, "breakSpeed: 520", "breakSpeed: -1", 1), "breakSpeed"},
		{"two documents", valid + "---\nversion: 1\n", "more than one"},
	} {
		if _, err := ParseTuning([]byte(tc.src)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want one mentioning %q", tc.name, err, tc.want)
		}
	}
}

func TestParseLevelsRefusesBadFiles(t *testing.T) {
	valid := `version: 1
packs:
  - id: p
    name: P
levels:
  - id: a
    name: A
    pack: p
    launches: 3
    stars:
      three: 1
      two: 2
    bodies:
      - id: hook
        shape: box
        at: [1000, 300]
        size: [20, 20]
        material: wood
        fixed: true
      - id: tray
        shape: box
        at: [1000, 500]
        size: [100, 20]
        material: wood
      - shape: ball
        at: [1000, 468]
        size: [44, 44]
        material: target
        target: true
    joints:
      - kind: distance
        a: hook
        b: tray
        at: [1000, 310]
        to: [1000, 490]
        breakForce: 4000
`
	if _, err := ParseLevels([]byte(valid), Physics); err != nil {
		t.Fatalf("the valid file was refused: %v", err)
	}
	for _, tc := range []struct{ name, src, want string }{
		{"empty", "", "empty"},
		{"version", strings.Replace(valid, "version: 1", "version: 2", 1), "version 2"},
		{"unknown field", strings.Replace(valid, "    launches: 3\n", "    launches: 3\n    timer: 9\n", 1), "timer"},
		{"no packs", strings.Replace(valid, "packs:\n  - id: p\n    name: P\n", "packs: []\n", 1), "no packs"},
		{"unknown pack", strings.Replace(valid, "    pack: p\n", "    pack: q\n", 1), `pack "q"`},
		{"bad id", strings.Replace(valid, "id: a", "id: A", 1), `id "A"`},
		{"stars out of order", strings.Replace(valid, "two: 2", "two: 4", 1), "stars.two (4)"},
		{"no targets", strings.Replace(valid, "        target: true\n", "", 1), "no targets"},
		{"fixed target", strings.Replace(valid, "        target: true\n", "        target: true\n        fixed: true\n", 1), "cannot be fixed"},
		{"box target", strings.Replace(valid, "      - shape: ball\n", "      - shape: box\n", 1), "must be a ball"},
		{"unknown shape", strings.Replace(valid, "shape: ball", "shape: star", 1), `shape "star"`},
		{"ball not round", strings.Replace(valid, "size: [44, 44]", "size: [44, 40]", 1), "diameter"},
		{"off the stage", strings.Replace(valid, "at: [1000, 468]", "at: [1000, 860]", 1), "off the stage"},
		{"unknown material", strings.Replace(valid, "material: target", "material: ice", 1), `material "ice"`},
		{"body id twice", strings.Replace(valid, "id: tray", "id: hook", 1), "used twice"},
		{"joint names no body", strings.Replace(valid, "b: tray", "b: deck", 1), `"deck" names no body`},
		{"joint without to", strings.Replace(valid, "        to: [1000, 490]\n", "", 1), "to holds 0"},
		{"unknown joint", strings.Replace(valid, "kind: distance", "kind: weld", 1), `kind "weld"`},
		{"two documents", valid + "---\nversion: 1\n", "more than one"},
	} {
		if _, err := ParseLevels([]byte(tc.src), Physics); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want one mentioning %q", tc.name, err, tc.want)
		}
	}
}

func TestStarsFor(t *testing.T) {
	l := Level{Launches: 4, Stars: Stars{Three: 1, Two: 2}}
	for launches, want := range map[int]int{1: 3, 2: 2, 3: 1, 4: 1} {
		if got := l.StarsFor(launches); got != want {
			t.Errorf("StarsFor(%d) = %d, want %d", launches, got, want)
		}
	}
}
