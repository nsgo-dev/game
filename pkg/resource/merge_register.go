package resource

import "github.com/nsgo-dev/game/internal/yamlmerge"

func init() {
	yamlmerge.Register(yamlmerge.Format{
		Name:     "resource",
		Priority: 25,
		Patterns: []string{
			"*.material.yaml", "*.material.yml",
			"*.curve.yaml", "*.curve.yml",
			"*.gradient.yaml", "*.gradient.yml",
			"*.animation.yaml", "*.animation.yml",
			"*.theme.yaml", "*.theme.yml",
			"*.buslayout.yaml", "*.buslayout.yml",
			"*.physics.yaml", "*.physics.yml",
			"*.animgraph.yaml", "*.animgraph.yml",
			"*.sound.yaml", "*.sound.yml",
			"*.music.yaml", "*.music.yml",
		},
		MatchContent: func(root map[string]any) bool {
			t, ok := root["type"].(string)
			return ok && t != ""
		},
		MapItemPaths: []string{"colors", "properties", "uniforms"},
		Lists: []yamlmerge.ListKeySpec{
			{Path: "keys", Fields: []string{"time"}, Label: "key"},
			{Path: "stops", Fields: []string{"pos"}, AltFields: [][]string{{"time"}}, Label: "stop"},
			{Path: "tracks", Fields: []string{"property"}, Label: "track"},
			{Path: "tracks.*.frames", Fields: []string{"time"}, Label: "frame"},
			{Path: "events", Fields: []string{"time", "name"}, Label: "event"},
			{Path: "buses", Fields: []string{"name"}, Label: "bus"},
			{Path: "parameters", Fields: []string{"name"}, Label: "parameter"},
			{Path: "states", Fields: []string{"name"}, Label: "state"},
		},
		Canonicalize: func(data []byte) ([]byte, error) {
			r, err := Parse(data)
			if err != nil {
				return nil, err
			}
			return Encode(r)
		},
	})
}
