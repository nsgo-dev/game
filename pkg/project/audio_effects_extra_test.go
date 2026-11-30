package project_test

import (
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/project"
	"github.com/nsgo-dev/game/pkg/sound"
)

func effectFile(effect project.Effect) *project.File {
	return &project.File{
		Version:    project.CurrentVersion,
		Name:       "Demo",
		ID:         "dev.nsgo.demo",
		AppVersion: "0.1.0",
		Window:     project.Window{Width: 640, Height: 360},
		Audio:      &project.Audio{Buses: []project.Bus{{Name: "sfx", Effects: []project.Effect{effect}}}},
	}
}

func TestProjectAcceptsEveryNewAudioEffect(t *testing.T) {
	for name, effect := range map[string]project.Effect{
		"bandPass":    {BandPass: &project.BandFilter{Hz: 1000, Q: 2}},
		"notch":       {Notch: &project.BandFilter{Hz: 1000, Q: 3}},
		"peakingEq":   {PeakingEQ: &project.GainFilter{Hz: 1200, GainDB: -4, Q: 1}},
		"lowShelf":    {LowShelf: &project.GainFilter{Hz: 400, GainDB: 6}},
		"highShelf":   {HighShelf: &project.GainFilter{Hz: 6000, GainDB: -3}},
		"eq":          {EQ: &project.EQ{Bands: []project.EQBand{{Hz: 200, GainDB: 3}, {Hz: 4000, GainDB: -2, Q: 0.9}}}},
		"compressor":  {Compressor: &project.Compressor{ThresholdDB: -18, Ratio: 3, AttackMs: 5, ReleaseMs: 120}},
		"limiter":     {Limiter: &project.Limiter{CeilingDB: -0.5}},
		"distortion":  {Distortion: &project.Distortion{Shape: "tanh", DriveDB: 12, Mix: 0.8}},
		"chorus":      {Chorus: &project.Chorus{RateHz: 0.6, DepthMs: 4, Mix: 0.5}},
		"phaser":      {Phaser: &project.Phaser{RateHz: 0.4, Mix: 1, Feedback: 0.2}},
		"pitchShift":  {PitchShift: &project.PitchShift{Semitones: 5}},
		"panner":      {Panner: &project.Panner{Pan: -0.5}},
		"stereoWidth": {StereoWidth: &project.StereoWidth{Width: 1.6}},
	} {
		if err := project.Validate(effectFile(effect)); err != nil {
			t.Errorf("%s: Validate refused a valid effect: %v", name, err)
			continue
		}
		if got := effect.BusEffect(); got == nil {
			t.Errorf("%s: BusEffect() returned nil", name)
		}
	}
}

func TestProjectRefusesBadNewAudioEffects(t *testing.T) {
	for name, tc := range map[string]struct {
		effect project.Effect
		field  string
	}{
		"ratio at one":      {project.Effect{Compressor: &project.Compressor{ThresholdDB: -10, Ratio: 1}}, "compressor.ratio"},
		"unknown shape":     {project.Effect{Distortion: &project.Distortion{Shape: "soft", Mix: 1}}, "distortion.shape"},
		"pan past one":      {project.Effect{Panner: &project.Panner{Pan: 2}}, "panner.pan"},
		"width past four":   {project.Effect{StereoWidth: &project.StereoWidth{Width: 9}}, "stereoWidth.width"},
		"empty eq":          {project.Effect{EQ: &project.EQ{}}, "eq.bands"},
		"semitones too far": {project.Effect{PitchShift: &project.PitchShift{Semitones: 100}}, "pitchShift.semitones"},
		"chorus at zero":    {project.Effect{Chorus: &project.Chorus{RateHz: 0, Mix: 1}}, "chorus"},
		"notch without hz":  {project.Effect{Notch: &project.BandFilter{Q: 2}}, "notch"},
	} {
		err := project.Validate(effectFile(tc.effect))
		if err == nil {
			t.Errorf("%s: Validate accepted it", name)
			continue
		}
		if !strings.Contains(err.Error(), tc.field) {
			t.Errorf("%s: error %v does not name %s", name, err, tc.field)
		}
	}
}

func TestNewAudioEffectsRunInABusChain(t *testing.T) {
	f := effectFile(project.Effect{})
	f.Audio.Buses[0].Effects = []project.Effect{
		{Distortion: &project.Distortion{Shape: "clip", DriveDB: 18, Mix: 1}},
		{PitchShift: &project.PitchShift{Semitones: 12}},
		{Limiter: &project.Limiter{CeilingDB: -3}},
	}
	if err := project.Validate(f); err != nil {
		t.Fatal(err)
	}
	var chain sound.EffectChain
	for _, e := range f.Audio.Buses[0].Effects {
		chain = append(chain, e.BusEffect())
	}
	samples := make([]float64, 24000)
	for i := range samples {
		samples[i] = math.Sin(2 * math.Pi * 440 * float64(i) / 48000.0)
	}
	chain.ProcessSamples(samples, 48000, 1)
	for _, v := range samples {
		if math.Abs(v) > 1.000001 {
			t.Fatalf("the chain left %v, want a bounded output", v)
		}
	}
}

func TestCloneKeepsNewAudioEffects(t *testing.T) {
	f := effectFile(project.Effect{Chorus: &project.Chorus{RateHz: 0.5, Mix: 1}})
	f.Audio.Buses[0].Effects = append(f.Audio.Buses[0].Effects, project.Effect{Panner: &project.Panner{Pan: -1}})
	clone := f.Clone()
	if len(clone.Audio.Buses[0].Effects) != 2 || clone.Audio.Buses[0].Effects[0].Chorus == nil || clone.Audio.Buses[0].Effects[1].Panner == nil {
		t.Fatalf("clone kept %+v", clone.Audio.Buses[0].Effects)
	}
	if clone.Audio.Buses[0].Effects[0].Chorus == f.Audio.Buses[0].Effects[0].Chorus {
		t.Fatal("clone shared the chorus pointer")
	}
}
