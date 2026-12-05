package main

import (
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
	"go.yaml.in/yaml/v3"
)

// TestLaunchScreenMatchesFirstFrame checks that nsgo.yaml's light and dark launch backgrounds are the color behind the app's first frame, Home's page in NSGo's dark theme, which game.yaml's window appearance keeps, so a cold start on iOS or Android 12 or later does not flash a different color.
func TestLaunchScreenMatchesFirstFrame(t *testing.T) {
	if got := Project.Appearance(); got != core.AppearanceDark {
		t.Fatalf("game.yaml's window appearance = %v, want dark, which the launch screen matches", got)
	}
	app := nsgotest.Start(t, Root, nsgotest.Environment(core.Environment{Dark: true}))
	want := core.RGB(firstFrameBackground)
	if got := app.Find("id:home").Style.Background; got != want {
		t.Fatalf("Home's background = %v, want #%06x", got, firstFrameBackground)
	}
	var cfg struct {
		LaunchScreen struct {
			Background string `yaml:"background"`
			Dark       struct {
				Background string `yaml:"background"`
			} `yaml:"dark"`
		} `yaml:"launch_screen"`
	}
	if err := yaml.Unmarshal(nsgoYAML, &cfg); err != nil {
		t.Fatalf("nsgo.yaml: %v", err)
	}
	for _, c := range []struct {
		key        string
		background string
	}{
		{"launch_screen.background", cfg.LaunchScreen.Background},
		{"launch_screen.dark.background", cfg.LaunchScreen.Dark.Background},
	} {
		if c.background == "" {
			t.Errorf("%s is not set", c.key)
			continue
		}
		got, err := core.ParseColor(c.background)
		if err != nil {
			t.Errorf("%s %q: %v", c.key, c.background, err)
			continue
		}
		if got != want {
			t.Errorf("%s = %q, want #%06x from the first frame", c.key, c.background, firstFrameBackground)
		}
	}
}
