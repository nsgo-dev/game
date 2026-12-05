package sceneformat_test

import (
	"errors"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/sceneformat"
)

const smokeDomainScene = `# yaml-language-server: $schema=https://nsgo.games/schemas/scene.v4.json
version: 4
name: campfire
layers:
  - name: world
    objects:
      - id: fire-source
        "y": 0.15
      - id: plume
        "y": 1.5
        smokeDomain:
          resolution: 64
          stepRate: 24
          substeps: 2
          seed: 7
          boundary: open
          buoyancy: 1
          heatBuoyancy: 2
          vorticity: 0.3
          dissipation: 0.2
          cooling: 1.5
          density: 4
          color: '#9a9a9a'
          anisotropy: 0.2
          fire:
            ignition: 0.6
            emissionRamp: ['#000000', '#ff5a10', '#ffd27a']
          sources:
            - object: fire-source
              shape: sphere
              rate: 2
              temperature: 1
              velocity: [0, 0.5, 0]
              start: 0.5
              end: 3
`

func TestSmokeDomainRoundTrip(t *testing.T) {
	doc, err := sceneformat.Parse([]byte(smokeDomainScene))
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	enc, err := sceneformat.Encode(doc)
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if string(enc) != smokeDomainScene {
		t.Fatalf("Encode(Parse(src)) differs from src:\n--- got ---\n%s\n--- want ---\n%s", enc, smokeDomainScene)
	}
	sd := doc.Layers[0].Objects[1].SmokeDomain
	want := sceneformat.SmokeSourceDoc{Object: "fire-source", Shape: sceneformat.SmokeSourceSphere, Rate: 2, Temperature: 1, Velocity: [3]float32{0, 0.5, 0}, Start: 0.5, End: 3}
	if sd == nil || sd.Resolution != 64 || sd.EffectiveBoundary() != sceneformat.SmokeBoundaryOpen || sd.EffectiveSubsteps() != 2 || len(sd.Sources) != 1 || sd.Sources[0] != want || sd.Fire == nil || len(sd.Fire.EmissionRamp) != 3 {
		t.Fatalf("parsed smokeDomain = %+v", sd)
	}
}

func TestSmokeDomainDefaults(t *testing.T) {
	sd := &sceneformat.SmokeDomainDoc{Resolution: 8}
	if sd.EffectiveStepRate() != sceneformat.DefaultSmokeStepRate || sd.EffectiveSubsteps() != 1 || sd.EffectiveBoundary() != sceneformat.SmokeBoundaryClosed || sd.EffectiveColor() != "#ffffff" {
		t.Fatalf("defaults = %v %v %v %v", sd.EffectiveStepRate(), sd.EffectiveSubsteps(), sd.EffectiveBoundary(), sd.EffectiveColor())
	}
}

func TestSmokeDomainParseRejects(t *testing.T) {
	cases := []struct {
		name, old, new, path string
	}{
		{"version 3", "version: 4", "version: 3", "layers.0.objects.1.smokeDomain"},
		{"unknown field", "seed: 7", "seed: 7\n          bogus: 1", ""},
		{"unknown source object", "- object: fire-source", "- object: nope", "layers.0.objects.1.smokeDomain.sources.0.object"},
		{"empty source object", "- object: fire-source", "- object: ''", "layers.0.objects.1.smokeDomain.sources.0.object"},
	}
	for _, tc := range cases {
		src := strings.Replace(smokeDomainScene, tc.old, tc.new, 1)
		_, err := sceneformat.Parse([]byte(src))
		if err == nil {
			t.Errorf("%s: Parse succeeded, want error", tc.name)
			continue
		}
		if tc.path == "" {
			continue
		}
		var fe *sceneformat.FieldError
		if !errors.As(err, &fe) {
			t.Errorf("%s: error %v carries no field path", tc.name, err)
			continue
		}
		if got := strings.Join(fe.Path, "."); got != tc.path {
			t.Errorf("%s: path %q, want %q (%v)", tc.name, got, tc.path, err)
		}
	}
}

func TestSmokeDomainValidationRejects(t *testing.T) {
	nan := float32(math.NaN())
	inf := float32(math.Inf(1))
	valid := func() sceneformat.SmokeDomainDoc {
		return sceneformat.SmokeDomainDoc{Resolution: 16, Sources: []sceneformat.SmokeSourceDoc{{Object: "src"}}, Fire: &sceneformat.SmokeFireDoc{}}
	}
	cases := []struct {
		name  string
		edit  func(*sceneformat.SmokeDomainDoc)
		field string
	}{
		{"resolution 0", func(s *sceneformat.SmokeDomainDoc) { s.Resolution = 0 }, "smokeDomain.resolution"},
		{"resolution 1", func(s *sceneformat.SmokeDomainDoc) { s.Resolution = 1 }, "smokeDomain.resolution"},
		{"resolution over cap", func(s *sceneformat.SmokeDomainDoc) { s.Resolution = sceneformat.MaxSmokeResolution + 1 }, "smokeDomain.resolution"},
		{"negative stepRate", func(s *sceneformat.SmokeDomainDoc) { s.StepRate = -1 }, "smokeDomain.stepRate"},
		{"inf stepRate", func(s *sceneformat.SmokeDomainDoc) { s.StepRate = inf }, "smokeDomain.stepRate"},
		{"negative substeps", func(s *sceneformat.SmokeDomainDoc) { s.Substeps = -1 }, "smokeDomain.substeps"},
		{"bad boundary", func(s *sceneformat.SmokeDomainDoc) { s.Boundary = "wrap" }, "smokeDomain.boundary"},
		{"negative buoyancy", func(s *sceneformat.SmokeDomainDoc) { s.Buoyancy = -1 }, "smokeDomain.buoyancy"},
		{"nan heatBuoyancy", func(s *sceneformat.SmokeDomainDoc) { s.HeatBuoyancy = nan }, "smokeDomain.heatBuoyancy"},
		{"inf vorticity", func(s *sceneformat.SmokeDomainDoc) { s.Vorticity = inf }, "smokeDomain.vorticity"},
		{"negative dissipation", func(s *sceneformat.SmokeDomainDoc) { s.Dissipation = -0.1 }, "smokeDomain.dissipation"},
		{"nan cooling", func(s *sceneformat.SmokeDomainDoc) { s.Cooling = nan }, "smokeDomain.cooling"},
		{"negative density", func(s *sceneformat.SmokeDomainDoc) { s.Density = -1 }, "smokeDomain.density"},
		{"bad color", func(s *sceneformat.SmokeDomainDoc) { s.Color = "not-a-color" }, "smokeDomain.color"},
		{"anisotropy over 1", func(s *sceneformat.SmokeDomainDoc) { s.Anisotropy = 1.5 }, "smokeDomain.anisotropy"},
		{"nan ignition", func(s *sceneformat.SmokeDomainDoc) { s.Fire.Ignition = nan }, "smokeDomain.fire.ignition"},
		{"bad ramp color", func(s *sceneformat.SmokeDomainDoc) { s.Fire.EmissionRamp = []string{"#000", "###"} }, "smokeDomain.fire.emissionRamp.1"},
		{"empty source object", func(s *sceneformat.SmokeDomainDoc) { s.Sources[0].Object = "" }, "smokeDomain.sources.0.object"},
		{"bad source shape", func(s *sceneformat.SmokeDomainDoc) { s.Sources[0].Shape = "cone" }, "smokeDomain.sources.0.shape"},
		{"negative rate", func(s *sceneformat.SmokeDomainDoc) { s.Sources[0].Rate = -1 }, "smokeDomain.sources.0.rate"},
		{"nan temperature", func(s *sceneformat.SmokeDomainDoc) { s.Sources[0].Temperature = nan }, "smokeDomain.sources.0.temperature"},
		{"inf velocity", func(s *sceneformat.SmokeDomainDoc) { s.Sources[0].Velocity[1] = inf }, "smokeDomain.sources.0.velocity.1"},
		{"negative start", func(s *sceneformat.SmokeDomainDoc) { s.Sources[0].Start = -1 }, "smokeDomain.sources.0.start"},
		{"nan end", func(s *sceneformat.SmokeDomainDoc) { s.Sources[0].End = nan }, "smokeDomain.sources.0.end"},
		{"end before start", func(s *sceneformat.SmokeDomainDoc) { s.Sources[0].Start, s.Sources[0].End = 2, 1 }, "smokeDomain.sources.0.end"},
	}
	ok := valid()
	if err := sceneformat.CheckObjectSmokeDomain(&sceneformat.ObjectDoc{ID: "plume", SmokeDomain: &ok}); err != nil {
		t.Fatalf("valid domain: %v", err)
	}
	for _, tc := range cases {
		sd := valid()
		tc.edit(&sd)
		err := sceneformat.CheckObjectSmokeDomain(&sceneformat.ObjectDoc{ID: "plume", SmokeDomain: &sd})
		var fe *sceneformat.FieldError
		if !errors.As(err, &fe) {
			t.Errorf("%s: err = %v, want a field error", tc.name, err)
			continue
		}
		if got := strings.Join(fe.Path, "."); got != tc.field {
			t.Errorf("%s: path %q, want %q", tc.name, got, tc.field)
		}
	}
}

func TestSmokeDomainCloneIsIndependent(t *testing.T) {
	sd := &sceneformat.SmokeDomainDoc{Resolution: 8, Fire: &sceneformat.SmokeFireDoc{EmissionRamp: []string{"#000", "#f00"}}, Sources: []sceneformat.SmokeSourceDoc{{Object: "a"}}}
	cp := sd.Clone()
	cp.Fire.EmissionRamp[0] = "#fff"
	cp.Fire.Ignition = 1
	cp.Sources[0].Object = "b"
	if sd.Fire.EmissionRamp[0] != "#000" || sd.Fire.Ignition != 0 || sd.Sources[0].Object != "a" {
		t.Fatalf("Clone shares state with its source: %+v", sd)
	}
	if (*sceneformat.SmokeDomainDoc)(nil).Clone() != nil {
		t.Fatal("nil Clone is not nil")
	}
}

func TestSmokeDomainObjectOverride(t *testing.T) {
	scenes := newMemScenes(map[string]string{"base.yaml": "version: 4\nlayers:\n  - name: world\n    objects:\n      - id: plume\n        smokeDomain: {resolution: 16}\n"})
	cases := []struct {
		name    string
		ov      sceneformat.ObjectOverride
		wantRes int
		wantFog bool
	}{
		{"smokeDomain only", sceneformat.ObjectOverride{SmokeDomain: &sceneformat.SmokeDomainDoc{Resolution: 32}}, 32, false},
		{"fogVolume only", sceneformat.ObjectOverride{FogVolume: &sceneformat.FogVolumeDoc{Shape: sceneformat.FogVolumeBox}}, 16, true},
	}
	for _, tc := range cases {
		doc := &sceneformat.SceneDoc{Version: 4, Inherits: "base.yaml", Overrides: map[string]sceneformat.ObjectOverride{"plume": tc.ov}}
		out, err := sceneformat.Resolve(doc, scenes)
		if err != nil {
			t.Fatalf("%s: Resolve: %v", tc.name, err)
		}
		o := out.Layers[0].Objects[0]
		if o.SmokeDomain == nil || o.SmokeDomain.Resolution != tc.wantRes || (o.FogVolume != nil) != tc.wantFog {
			t.Errorf("%s: resolved object smokeDomain=%+v fogVolume=%+v", tc.name, o.SmokeDomain, o.FogVolume)
		}
	}
	bad := &sceneformat.SceneDoc{Version: 4, Inherits: "base.yaml", Overrides: map[string]sceneformat.ObjectOverride{"plume": {SmokeDomain: &sceneformat.SmokeDomainDoc{Resolution: 9999}}}}
	err := sceneformat.Validate(bad)
	var fe *sceneformat.FieldError
	if !errors.As(err, &fe) || !slices.Equal(fe.Path, []string{"overrides", "plume", "smokeDomain", "resolution"}) {
		t.Fatalf("Validate(invalid smokeDomain override) = %v, want a field error at overrides.plume.smokeDomain.resolution", err)
	}
}

func TestSmokeDomainMerge(t *testing.T) {
	base, err := sceneformat.Parse([]byte(smokeDomainScene))
	if err != nil {
		t.Fatal(err)
	}
	ours, theirs := base.Clone(), base.Clone()
	ours.Layers[0].Objects[1].SmokeDomain.Vorticity = 0.9
	res, err := sceneformat.Merge(base, ours, theirs)
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}
	if len(res.Conflicts) != 0 || res.Doc.Layers[0].Objects[1].SmokeDomain.Vorticity != 0.9 {
		t.Fatalf("one-sided merge = %+v, conflicts %+v", res.Doc.Layers[0].Objects[1].SmokeDomain, res.Conflicts)
	}
	res.Doc.Layers[0].Objects[1].SmokeDomain.Sources[0].Rate = 99
	if ours.Layers[0].Objects[1].SmokeDomain.Sources[0].Rate == 99 {
		t.Fatal("merged smokeDomain shares its sources with ours")
	}

	theirs.Layers[0].Objects[1].SmokeDomain.Sources[0].Rate = 5
	res, err = sceneformat.Merge(base, ours, theirs)
	if err != nil {
		t.Fatalf("Merge: %v", err)
	}
	if len(res.Conflicts) != 1 || res.Conflicts[0].Field != "smokeDomain" || res.Conflicts[0].Object != "plume" {
		t.Fatalf("two-sided merge conflicts = %+v, want one on plume smokeDomain", res.Conflicts)
	}
}
