package quality_test

import (
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/quality"
	"github.com/nsgo-dev/nsgo/core"
)

func TestSelectorReducesCanvasScaleBeforeChangingPreset(t *testing.T) {
	cfg := quality.DefaultConfig()
	cfg.Presets.Medium.Sampling = "nearest"
	cfg.Devices = []quality.DeviceRule{{Model: "test", Level: quality.High}}
	cfg.Adapt = quality.Adapt{WindowFrames: 10, UpgradeWindows: 1, ResolutionSteps: &quality.ResolutionSteps{1, 0.9, 0.85, 0.7, 0.4}}
	sel, err := quality.NewSelector(cfg, quality.Device{Model: "test"})
	if err != nil {
		t.Fatal(err)
	}
	(*cfg.Adapt.ResolutionSteps)[1] = 0.99
	var levels []quality.Level
	var scales []float32
	var samplings []core.ImageSampling
	sel.OnChange = func(level quality.Level, _ quality.Preset) { levels = append(levels, level) }
	sel.OnCanvasChange = func(scale float32, sampling core.ImageSampling) {
		scales = append(scales, scale)
		samplings = append(samplings, sampling)
	}
	for i, want := range []float32{0.9, 0.85, 0.75, 0.7, 0.5, 0.4} {
		var changedLevel bool
		for range 40 {
			changedLevel = sel.Observe(time.Second/20) || changedLevel
		}
		if changedLevel != (i == 2 || i == 4) {
			t.Fatalf("Observe reported a level change = %v at scale %v", changedLevel, want)
		}
		if got := sel.CanvasScale(); got != want {
			t.Fatalf("CanvasScale = %v, want %v", got, want)
		}
	}
	if !slices.Equal(levels, []quality.Level{quality.Medium, quality.Low}) {
		t.Fatalf("level transitions = %v", levels)
	}
	if !slices.Equal(scales, []float32{0.9, 0.85, 0.75, 0.7, 0.5, 0.4}) {
		t.Fatalf("canvas notifications = %v", scales)
	}
	if !slices.Equal(samplings, []core.ImageSampling{core.ImageSamplingSmooth, core.ImageSamplingSmooth, core.ImageSamplingNearest, core.ImageSamplingNearest, core.ImageSamplingSmooth, core.ImageSamplingSmooth}) {
		t.Fatalf("sampling notifications = %v", samplings)
	}
	if got := sel.Preset().ResolutionScale; got != 0.5 {
		t.Fatalf("preset scale = %v, want original low scale", got)
	}

	if err := sel.SetSetting("low"); err != nil {
		t.Fatal(err)
	}
	for range 100 {
		sel.Observe(time.Second / 20)
	}
	if got := sel.CanvasScale(); got != 0.5 {
		t.Fatalf("fixed Low canvas scale = %v, want 0.5", got)
	}
	if err := sel.SetSetting(quality.SettingAuto); err != nil {
		t.Fatal(err)
	}
	if got := sel.CanvasScale(); got != 1 {
		t.Fatalf("reset Auto canvas scale = %v, want 1", got)
	}
}
