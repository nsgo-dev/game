package inventory

import (
	"github.com/nsgo-dev/game/pkg/jsonschema"
	"reflect"
)

func reflectItemType() reflect.Type { return reflect.TypeOf(ItemDef{}) }

// Schema returns the draft-07 JSON Schema for an item catalog. The schema
// requires version 1 or 2 and rejects unknown top-level, item, retired and refund fields.
func Schema(opts jsonschema.Options) (*jsonschema.Schema, error) {
	items, err := jsonschema.Reflect(reflectItemType(), opts)
	if err != nil {
		return nil, err
	}
	stringSchema := func() *jsonschema.Schema { return &jsonschema.Schema{Types: []jsonschema.Type{jsonschema.TypeString}} }
	one := 1.0
	refund := &jsonschema.Schema{
		Types: []jsonschema.Type{jsonschema.TypeObject},
		Properties: []jsonschema.Property{
			{Name: "item", Schema: stringSchema()},
			{Name: "count", Schema: &jsonschema.Schema{Types: []jsonschema.Type{jsonschema.TypeInteger}, Minimum: &one}},
		},
		Required: []string{"item"}, AdditionalProperties: jsonschema.False(),
	}
	retirement := &jsonschema.Schema{
		Types: []jsonschema.Type{jsonschema.TypeObject},
		Properties: []jsonschema.Property{
			{Name: "id", Schema: stringSchema()},
			{Name: "replacement", Schema: stringSchema()},
			{Name: "refund", Schema: refund},
		},
		Required: []string{"id"}, AdditionalProperties: jsonschema.False(),
	}
	renamed := &jsonschema.Schema{Types: []jsonschema.Type{jsonschema.TypeObject}, AdditionalProperties: stringSchema()}
	return &jsonschema.Schema{
		Schema: jsonschema.Draft07,
		ID:     opts.ID,
		Title:  opts.Title,
		Types:  []jsonschema.Type{jsonschema.TypeObject},
		Properties: []jsonschema.Property{
			{Name: "version", Schema: &jsonschema.Schema{Types: []jsonschema.Type{jsonschema.TypeInteger}, Enum: []any{MinVersion, CurrentVersion}}},
			{Name: "renamed", Schema: renamed},
			{Name: "retired", Schema: &jsonschema.Schema{Types: []jsonschema.Type{jsonschema.TypeArray, jsonschema.TypeNull}, Items: retirement}},
			{Name: "items", Schema: &jsonschema.Schema{Types: []jsonschema.Type{jsonschema.TypeArray, jsonschema.TypeNull}, Items: items}},
		},
		Required: []string{"version"}, AdditionalProperties: jsonschema.False(), Definitions: items.Definitions,
	}, nil
}
