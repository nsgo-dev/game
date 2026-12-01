package sceneformat

import "github.com/nsgo-dev/game/internal/yamlmerge"

func init() {
	yamlmerge.Register(yamlmerge.Format{
		Name:     "prefab",
		Priority: 20,
		Patterns: []string{"*.prefab.yaml", "*.prefab.yml"},
		MapItemPaths: []string{
			"components",
			"properties",
			"overrides",
			"layerOverrides",
			"tilemaps",
		},
		Lists: []yamlmerge.ListKeySpec{
			{Path: "components", Fields: []string{"type"}, AltFields: [][]string{{"name"}, {"id"}}, Label: "component"},
			{Path: "layers", Fields: []string{"name"}, Label: "layer"},
			{Path: "layers.*.objects", Fields: []string{"id"}, Label: "object"},
			{Path: "layers.*.objects.**.children", Fields: []string{"id"}, Label: "object"},
			{Path: "connections", Fields: []string{"from", "event", "to", "handler"}, Label: "connection"},
		},
	})
}
