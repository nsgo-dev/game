package inventory

import "errors"

// Recipe exchanges input stacks for output stacks atomically in a single container.
// For versioned YAML recipes with tag inputs, stations, craft times, unlock keys, multi-container exchanges and crafting queues, use RecipeDef, Book, Exchange and Queue.
type Recipe struct {
	// ID is the stable recipe identifier.
	ID string `yaml:"id"`
	// Inputs are the item stacks consumed by the recipe.
	Inputs []Stack `yaml:"inputs"`
	// Outputs are the item stacks produced by the recipe.
	Outputs []Stack `yaml:"outputs"`
}

// Craft validates and applies one recipe to c atomically. On any error the container remains unchanged, including when outputs do not fit after inputs are removed.
func Craft(c *Container, r Recipe) error {
	if c == nil || c.catalog == nil {
		return errors.New("inventory: nil container")
	}
	if r.ID == "" || len(r.Inputs) == 0 || len(r.Outputs) == 0 {
		return errors.New("inventory: recipe needs an id, inputs, and outputs")
	}
	take := make([]Ingredient, len(r.Inputs))
	for i, in := range r.Inputs {
		if in.Empty() || !c.catalog.Has(in.Item) {
			return ErrUnknownItem
		}
		take[i] = Ingredient{Item: in.Item, Count: in.Count}
	}
	for _, out := range r.Outputs {
		if out.Empty() || !c.catalog.Has(out.Item) {
			return ErrUnknownItem
		}
	}
	_, err := Exchange{
		From: []*Container{c},
		Take: take,
		Give: r.Outputs,
	}.Apply()
	return err
}
