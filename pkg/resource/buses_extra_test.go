package resource_test

import (
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/resource"
	"github.com/nsgo-dev/game/pkg/sound"
)

const busesHeader = "type: busLayout\nversion: 1\n"

func TestBusEffectAcceptsEveryNewEffect(t *testing.T) {
	for name, effect := range map[string]string{
		"bandPass":    "bandPass: {hz: 1000, q: 2}",
		"notch":       "notch: {hz: 1000, q: 3}",
		"peakingEq":   "peakingEq: {hz: 1200, gainDb: -4, q: 1}",
		"lowShelf":    "lowShelf: {hz: 400, gainDb: 6}",
		"highShelf":   "highShelf: {hz: 6000, gainDb: -3}",
		"eq":          "eq: {bands: [{hz: 200, gainDb: 3}, {hz: 4000, gainDb: -2, q: 0.9}]}",
		"compressor":  "compressor: {thresholdDb: -18, ratio: 3, attackMs: 5, releaseMs: 120}",
		"limiter":     "limiter: {ceilingDb: -0.5}",
		"distortion":  "distortion: {shape: tanh, driveDb: 12, mix: 0.8}",
		"chorus":      "chorus: {rateHz: 0.6, depthMs: 4, mix: 0.5}",
		"phaser":      "phaser: {rateHz: 0.4, mix: 1, feedback: 0.2}",
		"pitchShift":  "pitchShift: {semitones: 5}",
		"panner":      "panner: {pan: -0.5}",
		"stereoWidth": "stereoWidth: {width: 1.6}",
	} {
		doc := busesHeader + "buses:\n  - name: sfx\n    effects:\n      - {" + effect + "}\n"
		res, err := resource.Parse([]byte(doc))
		if err != nil {
			t.Errorf("%s: Parse refused a valid effect: %v\n%s", name, err, doc)
			continue
		}
		layout, ok := res.(*resource.BusLayout)
		if !ok {
			t.Errorf("%s: Parse returned %T", name, res)
			continue
		}
		if got := layout.Buses[0].Effects[0].Effect(); got == nil {
			t.Errorf("%s: Effect() returned nil", name)
		}
	}
}

func TestBusEffectsBuildTheSoundEffect(t *testing.T) {
	res, err := resource.Parse([]byte(busesHeader + "buses:\n  - name: master\n    effects:\n      - {distortion: {shape: clip, driveDb: 18, mix: 1}}\n      - {pitchShift: {semitones: 12}}\n"))
	if err != nil {
		t.Fatal(err)
	}
	layout, ok := res.(*resource.BusLayout)
	if !ok || len(layout.Buses) != 1 {
		t.Fatalf("Parse returned %T", res)
	}
	var chain sound.EffectChain
	for _, e := range layout.Buses[0].Effects {
		if fx := e.Effect(); fx != nil {
			chain = append(chain, fx)
		}
	}
	samples := make([]float64, 2*24000)
	for i := range samples {
		samples[i] = math.Sin(2 * math.Pi * 440 * float64(i%12000) / 48000.0)
	}
	chain.ProcessSamples(samples, 48000, 1)
	for _, v := range samples {
		if math.Abs(v) > 1.000001 {
			t.Fatalf("the chain left a peak of %v, want a bounded distortion output", v)
		}
	}
}

func TestBusEffectRefusesBadNewEffects(t *testing.T) {
	for name, effect := range map[string]string{
		"two effects":       "lowPass: {cutoffHz: 800}, gain: {factor: 1}",
		"bad shape":         "distortion: {shape: soft, driveDb: 3, mix: 1}",
		"ratio below one":   "compressor: {thresholdDb: -10, ratio: 1, attackMs: 0, releaseMs: 0}",
		"negative pan":      "panner: {pan: -2}",
		"rate at zero":      "chorus: {rateHz: 0, depthMs: 2, mix: 1}",
		"feedback too high": "phaser: {rateHz: 1, mix: 1, feedback: 1}",
		"semitones too far": "pitchShift: {semitones: 100}",
		"empty eq":          "eq: {bands: []}",
		"width too wide":    "stereoWidth: {width: 9}",
		"notch without hz":  "notch: {q: 2}",
	} {
		doc := busesHeader + "buses:\n  - name: sfx\n    effects:\n      - {" + effect + "}\n"
		_, err := resource.Parse([]byte(doc))
		if err == nil {
			t.Errorf("%s: Parse accepted\n%s", name, doc)
			continue
		}
		if !strings.Contains(err.Error(), "resource: bus") {
			t.Errorf("%s: error %v does not name the bus and effect", name, err)
		}
	}
}
