package l10n

import "github.com/nsgo-dev/game/internal/yamlmerge"

func init() {
	yamlmerge.Register(yamlmerge.Format{
		Name:     "stringtable",
		Priority: 15,
		Patterns: []string{
			"*.strings.yaml", "*.strings.yml",
			"locales/**/*.yaml", "locales/**/*.yml",
			"strings/**/*.yaml", "strings/**/*.yml",
		},
		MatchContent: func(root map[string]any) bool {
			loc, ok := root["locale"].(string)
			if !ok || loc == "" {
				return false
			}
			_, hasStrings := root["strings"]
			_, hasPlurals := root["plurals"]
			return hasStrings || hasPlurals
		},
		MapItemPaths: []string{"strings", "plurals"},
		Canonicalize: func(data []byte) ([]byte, error) {
			st, err := ParseYAML(data)
			if err != nil {
				return nil, err
			}
			return EncodeYAML(st)
		},
	})
}
