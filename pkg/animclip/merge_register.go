package animclip

import "github.com/nsgo-dev/game/internal/yamlmerge"

func init() {
	yamlmerge.Register(yamlmerge.Format{
		Name:     "states",
		Priority: 20,
		Patterns: []string{"*.states.yaml", "*.states.yml"},
		Lists: []yamlmerge.ListKeySpec{
			{Path: "parameters", Fields: []string{"name"}, Label: "parameter"},
			{Path: "states", Fields: []string{"name"}, Label: "state"},
			{Path: "transitions", Fields: []string{"from", "to", "when"}, AltFields: [][]string{{"from", "to", "label"}, {"from", "to"}}, Label: "transition"},
		},
		Canonicalize: func(data []byte) ([]byte, error) {
			doc, err := ParseStateMachine(data)
			if err != nil {
				return nil, err
			}
			return EncodeStateMachine(doc)
		},
	})
}
