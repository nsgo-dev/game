package project

import "github.com/nsgo-dev/game/internal/yamlmerge"

func init() {
	yamlmerge.Register(yamlmerge.Format{
		Name:     "project",
		Priority: 25,
		Patterns: []string{"game.yaml"},
		MapItemPaths: []string{
			"runtime.memory.limitMB",
		},
		Lists: []yamlmerge.ListKeySpec{
			{Path: "autoload.scenes", Fields: []string{"name"}, Label: "autoload scene"},
			{Path: "autoload.resources", Fields: []string{"name"}, Label: "autoload resource"},
			{Path: "input.actions", Fields: []string{"name"}, Label: "action"},
			{Path: "input.axes", Fields: []string{"name"}, Label: "axis"},
			{Path: "input.motionAxes", Fields: []string{"name"}, Label: "motion axis"},
			{Path: "input.gamepadAxes", Fields: []string{"name"}, Label: "gamepad axis"},
			{Path: "audio.buses", Fields: []string{"name"}, Label: "audio bus"},
			{Path: "audio.concurrency", Fields: []string{"name"}, Label: "concurrency group"},
			{Path: "audio.duck", Fields: []string{"source", "target"}, Label: "audio duck"},
			{Path: "export.presets", Fields: []string{"name"}, Label: "export preset"},
			{Path: "navigation.agents", Fields: []string{"name"}, Label: "nav agent"},
			{Path: "packs", Fields: []string{"name"}, Label: "pack"},
		},
		Canonicalize: func(data []byte) ([]byte, error) {
			f, err := Parse(data)
			if err != nil {
				return nil, err
			}
			return Encode(f)
		},
	})
}
