package datatable

import "github.com/nsgo-dev/game/internal/yamlmerge"

func init() {
	yamlmerge.Register(yamlmerge.Format{
		Name:     "datatable",
		Priority: 10,
		Patterns: []string{"*.table.yaml", "*.table.yml", "data/**/*.yaml", "data/**/*.yml"},
		MatchContent: func(root map[string]any) bool {
			_, hasVersion := root["version"]
			_, hasRows := root["rows"]
			return hasVersion && hasRows
		},
		Lists: []yamlmerge.ListKeySpec{
			{
				Path:      "rows",
				Fields:    []string{"id"},
				AltFields: [][]string{{"key"}, {"name"}, {"code"}, {"slug"}},
				Label:     "row",
			},
		},
		Canonicalize: func(data []byte) ([]byte, error) {
			doc, err := ParseDocument("", data)
			if err != nil {
				return nil, err
			}
			return doc.Marshal()
		},
	})
}
