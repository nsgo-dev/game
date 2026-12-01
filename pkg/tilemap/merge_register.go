package tilemap

import "github.com/nsgo-dev/game/internal/yamlmerge"

func init() {
	yamlmerge.Register(yamlmerge.Format{
		Name:     "tileset",
		Priority: 20,
		Patterns: []string{"*.tileset.yaml", "*.tileset.yml"},
		Lists: []yamlmerge.ListKeySpec{
			{Path: "physicsLayers", Fields: []string{"name"}, Label: "physics layer"},
			{Path: "navigationLayers", Fields: []string{"name"}, Label: "navigation layer"},
			{Path: "terrains", Fields: []string{"name"}, Label: "terrain"},
			{Path: "tiles", Fields: []string{"id"}, Label: "tile", Sort: true},
		},
		Canonicalize: func(data []byte) ([]byte, error) {
			doc, err := ParseTileset(data)
			if err != nil {
				return nil, err
			}
			return EncodeTileset(doc)
		},
	})
}
