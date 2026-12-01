package cutscene

import "github.com/nsgo-dev/game/internal/yamlmerge"

func init() {
	yamlmerge.Register(yamlmerge.Format{
		Name:     "cutscene",
		Priority: 20,
		Patterns: []string{"*.cutscene.yaml", "*.cutscene.yml"},
		Lists: []yamlmerge.ListKeySpec{
			{Path: "tracks", Fields: []string{"id"}, AltFields: [][]string{{"name"}}, Label: "track"},
			{Path: "tracks.*.clips", Fields: []string{"id"}, Label: "clip"},
		},
		Canonicalize: func(data []byte) ([]byte, error) {
			c, err := Parse(data)
			if err != nil {
				return nil, err
			}
			return Encode(c)
		},
	})
}
