package gameui

import "github.com/nsgo-dev/game/internal/yamlmerge"

func init() {
	yamlmerge.Register(yamlmerge.Format{
		Name:         "screen",
		Priority:     20,
		Patterns:     []string{"*.screen.yaml", "*.screen.yml"},
		MapItemPaths: []string{"animations"},
		Lists: []yamlmerge.ListKeySpec{
			{Path: "nodes", Fields: []string{"id"}, Label: "node"},
			{Path: "nodes.**.children", Fields: []string{"id"}, Label: "node"},
		},
		Canonicalize: func(data []byte) ([]byte, error) {
			doc, err := ParseScreen(data)
			if err != nil {
				return nil, err
			}
			return EncodeScreen(doc)
		},
	})
}
