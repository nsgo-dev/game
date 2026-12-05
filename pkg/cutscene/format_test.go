package cutscene_test

import (
	"bytes"
	"errors"
	"math"
	"os"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/cutscene"
	"github.com/nsgo-dev/game/pkg/loaderr"
)

const intro = `version: 1
source: asset:cutscenes/intro.mp4
group: cutscenes
skippable: true
skipAfter: 1.5s
fit: cover
transparent: true
`

func TestParseReadsEveryField(t *testing.T) {
	c, err := cutscene.Parse([]byte(intro))
	if err != nil {
		t.Fatal(err)
	}
	want := cutscene.Cutscene{Version: 1, Source: "asset:cutscenes/intro.mp4", Group: "cutscenes", Skippable: true,
		SkipAfter: cutscene.Duration(1500 * time.Millisecond), Fit: cutscene.FitCover, Transparent: true}
	if !reflect.DeepEqual(c, want) {
		t.Fatalf("parsed %+v, want %+v", c, want)
	}
}

func TestParseReadsTimelineFixture(t *testing.T) {
	data, err := os.ReadFile("testdata/floor1_intro.cutscene.yaml")
	if err != nil {
		t.Fatal(err)
	}
	c, err := cutscene.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	if c.Version != cutscene.CurrentVersion || c.EffectiveKind() != cutscene.KindTimeline {
		t.Fatalf("version %d kind %q", c.Version, c.EffectiveKind())
	}
	if c.Scene != "scenes/level_01.scene.yaml" || time.Duration(c.Length) != 12*time.Second {
		t.Fatalf("scene %q length %v", c.Scene, time.Duration(c.Length))
	}
	if len(c.Tracks) != 6 {
		t.Fatalf("tracks = %d, want 6", len(c.Tracks))
	}
	out, err := cutscene.Encode(c)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out, data) {
		t.Fatalf("round-trip mismatch:\n%s\nwant:\n%s", out, data)
	}
}

func TestStretchTrackValidation(t *testing.T) {
	const head = "version: 2\nkind: timeline\nlength: 2s\ntracks:\n"
	valid := []byte(head + "  - kind: stretch\n    object: rod\n    axis: y\n    volume: xz\n    restLength: 1\n    clips:\n      - start: 0s\n        duration: 2s\n        target: pin\n        bulge: 1\n        easeIn: 200ms\n        easeOut: 200ms\n")
	if c, err := cutscene.Parse(valid); err != nil || c.Tracks[0].Kind != cutscene.TrackStretch {
		t.Fatalf("stretch parse = %#v, %v", c, err)
	}
	for _, ok := range []string{
		"  - kind: stretch\n    object: rod\n    clips: [{start: 0s, duration: 1s, targetPos: [1, 2, 0]}]\n",
		"  - kind: stretch\n    object: rod\n    axis: -x\n    volume: yz\n    clips: [{start: 0s, duration: 1s, target: pin}]\n",
		"  - kind: stretch\n    object: rod\n    axis: z\n    volume: y\n    clips: [{start: 0s, duration: 1s, target: pin, bulge: 0}]\n",
		"  - kind: stretch\n    object: rod\n    axis: x\n    volume: none\n    clips: [{start: 0s, duration: 1s, target: pin}]\n",
	} {
		if _, err := cutscene.Parse([]byte(head + ok)); err != nil {
			t.Errorf("%q: %v", ok, err)
		}
	}
	for _, tc := range []struct{ name, tracks, field string }{
		{"no object", "  - kind: stretch\n    clips: [{start: 0s, duration: 1s, target: pin}]\n", "tracks[0].object"},
		{"track target", "  - kind: stretch\n    object: rod\n    target: pin\n    clips: [{start: 0s, duration: 1s, target: pin}]\n", "tracks[0].target"},
		{"bad axis", "  - kind: stretch\n    object: rod\n    axis: bad\n    clips: [{start: 0s, duration: 1s, target: pin}]\n", "tracks[0].axis"},
		{"bad volume", "  - kind: stretch\n    object: rod\n    volume: w\n    clips: [{start: 0s, duration: 1s, target: pin}]\n", "tracks[0].volume"},
		{"volume names default axis", "  - kind: stretch\n    object: rod\n    volume: xy\n    clips: [{start: 0s, duration: 1s, target: pin}]\n", "tracks[0].volume"},
		{"volume names axis", "  - kind: stretch\n    object: rod\n    axis: x\n    volume: x\n    clips: [{start: 0s, duration: 1s, target: pin}]\n", "tracks[0].volume"},
		{"volume names negative axis", "  - kind: stretch\n    object: rod\n    axis: -z\n    volume: xz\n    clips: [{start: 0s, duration: 1s, target: pin}]\n", "tracks[0].volume"},
		{"zero restLength", "  - kind: stretch\n    object: rod\n    restLength: 0\n    clips: [{start: 0s, duration: 1s, target: pin}]\n", "tracks[0].restLength"},
		{"negative restLength", "  - kind: stretch\n    object: rod\n    restLength: -1\n    clips: [{start: 0s, duration: 1s, target: pin}]\n", "tracks[0].restLength"},
		{"NaN restLength", "  - kind: stretch\n    object: rod\n    restLength: .nan\n    clips: [{start: 0s, duration: 1s, target: pin}]\n", "tracks[0].restLength"},
		{"infinite restLength", "  - kind: stretch\n    object: rod\n    restLength: .inf\n    clips: [{start: 0s, duration: 1s, target: pin}]\n", "tracks[0].restLength"},
		{"no goal", "  - kind: stretch\n    object: rod\n    clips: [{start: 0s, duration: 1s}]\n", "tracks[0].clips[0]"},
		{"both goals", "  - kind: stretch\n    object: rod\n    clips: [{start: 0s, duration: 1s, target: pin, targetPos: [0, 1, 0]}]\n", "tracks[0].clips[0]"},
		{"NaN targetPos", "  - kind: stretch\n    object: rod\n    clips: [{start: 0s, duration: 1s, targetPos: [.nan, 1, 0]}]\n", "tracks[0].clips[0].targetPos[0]"},
		{"infinite bulge", "  - kind: stretch\n    object: rod\n    clips: [{start: 0s, duration: 1s, target: pin, bulge: .inf}]\n", "tracks[0].clips[0].bulge"},
		{"hold", "  - kind: stretch\n    object: rod\n    clips: [{start: 0s, duration: 1s, target: pin, hold: true}]\n", "tracks[0].clips[0]"},
		{"hold easing", "  - kind: stretch\n    object: rod\n    clips: [{start: 0s, duration: 1s, target: pin, easing: hold}]\n", "tracks[0].clips[0]"},
		{"negative easeIn", "  - kind: stretch\n    object: rod\n    clips: [{start: 0s, duration: 1s, target: pin, easeIn: -5s}]\n", "tracks[0].clips[0].easeIn"},
		{"ease longer than clip", "  - kind: stretch\n    object: rod\n    clips: [{start: 0s, duration: 1s, target: pin, easeOut: 1500ms}]\n", "tracks[0].clips[0].easeOut"},
		{"dialogue line", "  - kind: stretch\n    object: rod\n    clips: [{start: 0s, duration: 1s, target: pin, line: hello}]\n", "tracks[0].clips[0]"},
		{"ik pole", "  - kind: stretch\n    object: rod\n    clips: [{start: 0s, duration: 1s, target: pin, pole: [0, 0, 0]}]\n", "tracks[0].clips[0]"},
		{"camera action", "  - kind: stretch\n    object: rod\n    clips: [{start: 0s, duration: 1s, target: pin, action: move3d}]\n", "tracks[0].clips[0]"},
		{"aim axis", "  - kind: stretch\n    object: rod\n    clips: [{start: 0s, duration: 1s, target: pin, axis: yaw}]\n", "tracks[0].clips[0]"},
		{"custom", "  - kind: stretch\n    object: rod\n    clips: [{start: 0s, duration: 1s, target: pin, custom: {a: 1}}]\n", "tracks[0].clips[0]"},
		{"2D actions", "  - kind: camera\n    clips: [{start: 0s, duration: 1s, action: hold, toX: 1, toY: 2}]\n  - kind: stretch\n    object: rod\n    clips: [{start: 0s, duration: 1s, target: pin}]\n", "tracks[1].kind"},
		{"object on ik", "  - kind: ik\n    upper: a\n    lower: b\n    end: c\n    object: rod\n    clips: [{start: 0s, duration: 1s, target: pin, pole: [0, 0, 0]}]\n", "tracks[0].object"},
		{"volume on activation", "  - kind: activation\n    target: a\n    volume: xz\n    clips: [{start: 0s, duration: 1s}]\n", "tracks[0].volume"},
		{"restLength on aim", "  - kind: aim\n    target: a\n    restLength: 1\n    clips: [{start: 0s, duration: 1s, target: pin}]\n", "tracks[0].restLength"},
		{"bulge on dialogue", "  - kind: dialogue\n    clips: [{start: 0s, duration: 1s, speaker: a, line: hi, bulge: 3}]\n", "tracks[0].clips[0]"},
		{"bulge on ik", "  - kind: ik\n    upper: a\n    lower: b\n    end: c\n    clips: [{start: 0s, duration: 1s, target: pin, pole: [0, 0, 0], bulge: 1}]\n", "tracks[0].clips[0]"},
		{"bulge on aim", "  - kind: aim\n    target: a\n    clips: [{start: 0s, duration: 1s, target: pin, bulge: 1}]\n", "tracks[0].clips[0]"},
		{"bulge on camera", "  - kind: camera\n    clips: [{start: 0s, duration: 1s, action: shot, pos: [0, 0, 5], lookAt: [0, 0, 0], bulge: 1}]\n", "tracks[0].clips[0]"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := cutscene.Parse([]byte(head + tc.tracks))
			if err == nil {
				t.Fatal("accepted invalid stretch")
			}
			var le *loaderr.Error
			if !errors.As(err, &le) || le.Field != tc.field {
				t.Fatalf("err = %v, want field %q", err, tc.field)
			}
		})
	}
}

func TestStretchTrackRoundTripsAndIsBuiltin(t *testing.T) {
	text := "# yaml-language-server: $schema=https://nsgo.games/schemas/cutscene.v2.json\nversion: 2\nkind: timeline\nlength: 2s\ntracks:\n  - id: piston\n    kind: stretch\n    object: rod_pivot\n    axis: -x\n    volume: z\n    restLength: 1.5\n    clips:\n      - id: follow\n        start: 0s\n        duration: 2s\n        target: crank_pin\n        easeIn: 200ms\n        bulge: 2\n"
	c, err := cutscene.Parse([]byte(text))
	if err != nil {
		t.Fatal(err)
	}
	out, err := cutscene.Encode(c)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != text {
		t.Fatalf("encoded\n%s\nwant\n%s", out, text)
	}
	if !cutscene.IsBuiltinTrackKind(cutscene.TrackStretch) {
		t.Fatal("stretch is not a built-in track kind")
	}
	if err := cutscene.ValidateTrackKindSpec(cutscene.TrackKindSpec{Kind: cutscene.TrackStretch}); err == nil {
		t.Fatal("a custom track kind may override stretch")
	}
}

func TestEncodeRoundTripsUnchanged(t *testing.T) {
	for _, text := range []string{
		intro,
		"version: 1\nsource: asset:a.mp4\n",
		"version: 1\nsource: https://example.com/a b.webm\nskipAfter: 250ms\nfit: stretch\n",
		"version: 1\nsource: 'asset:yes'\nfit: contain\n",
		"version: 1\nsource: asset:long.mp4\nskippable: true\nskipAfter: 1h2m3.5s\n",
		"version: 2\nkind: video\nsource: asset:boss.mp4\nskippable: true\n",
	} {
		c, err := cutscene.Parse([]byte(text))
		if err != nil {
			t.Fatalf("%q: %v", text, err)
		}
		out, err := cutscene.Encode(c)
		if err != nil {
			t.Fatalf("%q: %v", text, err)
		}
		back, err := cutscene.Parse(out)
		if err != nil {
			t.Fatalf("%q encoded as %q: %v", text, out, err)
		}
		if !reflect.DeepEqual(back, c) {
			t.Fatalf("%q: read back %+v, want %+v", out, back, c)
		}
		again, err := cutscene.Encode(back)
		if err != nil || !bytes.Equal(again, out) {
			t.Fatalf("encoded %q then %q (%v)", out, again, err)
		}
	}
	// A version 1 file in the canonical form writes back byte for byte without a schema comment.
	c, _ := cutscene.Parse([]byte(intro))
	if out, _ := cutscene.Encode(c); string(out) != intro {
		t.Fatalf("encoded\n%s\nwant\n%s", out, intro)
	}
}

func TestEncodeLeavesOutZeroValues(t *testing.T) {
	out, err := cutscene.Encode(cutscene.Cutscene{Version: cutscene.MinVersion, Source: "asset:a.mp4"})
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "version: 1\nsource: asset:a.mp4\n" {
		t.Fatalf("encoded %q", out)
	}
}

func TestParseRefusesBadFiles(t *testing.T) {
	for name, text := range map[string]string{
		"empty":                  "  \n",
		"unknown key":            "version: 1\nsource: asset:a.mp4\nloop: true\n",
		"no version":             "source: asset:a.mp4\n",
		"future version":         "version: 3\nsource: asset:a.mp4\n",
		"float version":          "version: 1.5\nsource: asset:a.mp4\n",
		"text version":           "version: '1'\nsource: asset:a.mp4\n",
		"no source":              "version: 1\n",
		"blank source":           "version: 1\nsource: '  '\n",
		"unknown fit":            "version: 1\nsource: asset:a.mp4\nfit: zoom\n",
		"negative skip":          "version: 1\nsource: asset:a.mp4\nskipAfter: -1s\n",
		"number skip":            "version: 1\nsource: asset:a.mp4\nskipAfter: 2\n",
		"unitless skip":          "version: 1\nsource: asset:a.mp4\nskipAfter: '2'\n",
		"list skip":              "version: 1\nsource: asset:a.mp4\nskipAfter: [1s]\n",
		"two documents":          "version: 1\nsource: asset:a.mp4\n---\nversion: 1\nsource: asset:b.mp4\n",
		"not a mapping":          "- version: 1\n",
		"bad yaml":               "version: [1\n",
		"v1 with kind":           "version: 1\nkind: video\nsource: asset:a.mp4\n",
		"v1 with timeline":       "version: 1\nlength: 5s\n",
		"v2 bad kind":            "version: 2\nkind: audio\nlength: 5s\n",
		"v2 video with length":   "version: 2\nkind: video\nsource: asset:a.mp4\nlength: 5s\n",
		"v2 timeline no length":  "version: 2\nkind: timeline\n",
		"v2 timeline neg length": "version: 2\nkind: timeline\nlength: -1s\n",
		"v2 timeline with video": "version: 2\nkind: timeline\nlength: 5s\nsource: asset:a.mp4\n",
		"unknown track kind":     "version: 2\nkind: timeline\nlength: 5s\ntracks:\n  - kind: lights\n",
		"actor no target":        "version: 2\nkind: timeline\nlength: 5s\ntracks:\n  - kind: actor\n",
		"camera with target":     "version: 2\nkind: timeline\nlength: 5s\ntracks:\n  - kind: camera\n    target: hero\n",
		"camera bad action":      "version: 2\nkind: timeline\nlength: 5s\ntracks:\n  - kind: camera\n    clips:\n      - start: 0s\n        duration: 1s\n        action: walk\n",
		"camera hold no target":  "version: 2\nkind: timeline\nlength: 5s\ntracks:\n  - kind: camera\n    clips:\n      - start: 0s\n        duration: 1s\n        action: hold\n",
		"camera follow coords":   "version: 2\nkind: timeline\nlength: 5s\ntracks:\n  - kind: camera\n    clips:\n      - start: 0s\n        duration: 1s\n        action: follow\n        target: hero\n        toX: 10\n",
		"actor bad action":       "version: 2\nkind: timeline\nlength: 5s\ntracks:\n  - kind: actor\n    target: hero\n    clips:\n      - start: 0s\n        duration: 1s\n        action: pan\n",
		"actor state no state":   "version: 2\nkind: timeline\nlength: 5s\ntracks:\n  - kind: actor\n    target: hero\n    clips:\n      - start: 0s\n        duration: 1s\n        action: state\n",
		"actor drop no toY":      "version: 2\nkind: timeline\nlength: 5s\ntracks:\n  - kind: actor\n    target: hero\n    clips:\n      - start: 0s\n        duration: 1s\n        action: drop\n        fromY: 0\n",
		"actor patrol bad speed": "version: 2\nkind: timeline\nlength: 5s\ntracks:\n  - kind: actor\n    target: hero\n    clips:\n      - start: 0s\n        duration: 1s\n        action: patrol\n        toX: 100\n        speed: 0\n",
		"dialogue no line":       "version: 2\nkind: timeline\nlength: 5s\ntracks:\n  - kind: dialogue\n    clips:\n      - start: 0s\n        duration: 1s\n",
		"dialogue inline text":   "version: 2\nkind: timeline\nlength: 5s\ntracks:\n  - kind: dialogue\n    clips:\n      - start: 0s\n        duration: 1s\n        line: intro.01\n        text: Hello\n",
		"sound no source":        "version: 2\nkind: timeline\nlength: 5s\ntracks:\n  - kind: sound\n    clips:\n      - start: 0s\n        duration: 500ms\n",
		"sound bad volume":       "version: 2\nkind: timeline\nlength: 5s\ntracks:\n  - kind: sound\n    clips:\n      - start: 0s\n        duration: 500ms\n        source: audio/hit.wav\n        volume: 1.5\n",
		"music fade too long":    "version: 2\nkind: timeline\nlength: 5s\ntracks:\n  - kind: music\n    clips:\n      - start: 0s\n        duration: 2s\n        source: audio/bgm.ogg\n        fadeIn: 3s\n",
		"clip past length":       "version: 2\nkind: timeline\nlength: 5s\ntracks:\n  - kind: dialogue\n    clips:\n      - start: 4s\n        duration: 2s\n        line: a.b\n",
		"overlapping clips":      "version: 2\nkind: timeline\nlength: 5s\ntracks:\n  - kind: dialogue\n    clips:\n      - start: 0s\n        duration: 2s\n        line: a.1\n      - start: 1s\n        duration: 2s\n        line: a.2\n",
		"bad easing":             "version: 2\nkind: timeline\nlength: 5s\ntracks:\n  - kind: actor\n    target: hero\n    clips:\n      - start: 0s\n        duration: 1s\n        easing: bounce\n        action: walk\n        toX: 100\n",
		"duplicate clip id":      "version: 2\nkind: timeline\nlength: 5s\ntracks:\n  - kind: dialogue\n    clips:\n      - id: c1\n        start: 0s\n        duration: 1s\n        line: a.1\n      - id: c1\n        start: 1s\n        duration: 1s\n        line: a.2\n",
		"duplicate track id":     "version: 2\nkind: timeline\nlength: 5s\ntracks:\n  - id: t1\n    kind: dialogue\n  - id: t1\n    kind: sound\n",
	} {
		if c, err := cutscene.Parse([]byte(text)); err == nil {
			t.Errorf("%s: parsed %+v, want an error", name, c)
		} else if !strings.Contains(err.Error(), "fix: ") {
			t.Errorf("%s: error %q lacks fix guidance", name, err)
		}
	}
}

func TestEncodeRefusesWhatParseWould(t *testing.T) {
	for _, c := range []cutscene.Cutscene{
		{Source: "asset:a.mp4"},
		{Version: 1},
		{Version: 1, Source: "asset:a.mp4", Fit: "zoom"},
		{Version: 1, Source: "asset:a.mp4", SkipAfter: -1},
		{Version: 2, Kind: cutscene.KindTimeline},
	} {
		if out, err := cutscene.Encode(c); err == nil {
			t.Errorf("%+v encoded as %q, want an error", c, out)
		}
	}
}

func TestValidateRejectsDuplicateActorTargetAndFadeOverflow(t *testing.T) {
	dupYAML := `version: 2
kind: timeline
length: 4s
tracks:
  - kind: actor
    target: knight
    clips:
      - start: 0s
        duration: 1s
        action: state
        state: idle
  - kind: actor
    target: knight
    clips:
      - start: 1s
        duration: 1s
        action: state
        state: run
`
	if _, err := cutscene.Parse([]byte(dupYAML)); err == nil {
		t.Fatal("Parse accepted duplicate actor track target")
	}

	huge := cutscene.Duration(time.Duration(math.MaxInt64 - 10))
	overflowCutscene := cutscene.Cutscene{
		Version: cutscene.CurrentVersion,
		Kind:    cutscene.KindTimeline,
		Length:  cutscene.Duration(5 * time.Second),
		Tracks: []cutscene.Track{
			{
				Kind: cutscene.TrackMusic,
				Clips: []cutscene.Clip{
					{
						Start:    0,
						Duration: cutscene.Duration(5 * time.Second),
						Source:   "audio/theme.ogg",
						FadeIn:   huge,
						FadeOut:  huge,
					},
				},
			},
		},
	}
	if err := cutscene.Validate(overflowCutscene); err == nil {
		t.Fatal("Validate accepted overflowing fadeIn + fadeOut")
	}
}

func FuzzParse(f *testing.F) {
	f.Add([]byte(intro))
	f.Add([]byte("version: 1\nsource: asset:a.mp4\n"))
	f.Add([]byte("version: 1\nsource: asset:a.mp4\nskipAfter: 9999999999h\n"))
	f.Add([]byte("version: 1\nsource: &a asset:a.mp4\ngroup: *a\n"))
	f.Add([]byte("version: 1\nsource: !!binary aGVsbG8=\n"))
	f.Add([]byte("{version: 1, source: x, fit: cover}"))
	if data, err := os.ReadFile("testdata/floor1_intro.cutscene.yaml"); err == nil {
		f.Add(data)
	}
	f.Add([]byte(""))
	f.Fuzz(func(t *testing.T, data []byte) {
		c, err := cutscene.Parse(data)
		if err != nil {
			return
		}
		// Whatever Parse accepts writes out, and reads back as the same cutscene, written the same way.
		out, err := cutscene.Encode(c)
		if err != nil {
			t.Fatalf("parsed %+v from %q but could not encode it: %v", c, data, err)
		}
		back, err := cutscene.Parse(out)
		if err != nil {
			t.Fatalf("encoded %+v as %q, which does not parse: %v", c, out, err)
		}
		if !reflect.DeepEqual(back, c) {
			t.Fatalf("encoded %+v as %q, read back as %+v", c, out, back)
		}
		again, err := cutscene.Encode(back)
		if err != nil || !bytes.Equal(again, out) {
			t.Fatalf("encoded %q then %q (%v)", out, again, err)
		}
	})
}

func BenchmarkParse(b *testing.B) {
	data := []byte(intro)
	b.ReportAllocs()
	for b.Loop() {
		if _, err := cutscene.Parse(data); err != nil {
			b.Fatal(err)
		}
	}
}
