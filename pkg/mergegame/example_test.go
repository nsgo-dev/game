package mergegame_test

import (
	"fmt"

	"github.com/nsgo-dev/game/pkg/mergegame"
)

func Example() {
	doc, err := mergegame.Parse([]byte(`version: 1
chains:
  - id: tools
    tiers:
      - {id: pebble, value: 1}
      - {id: axe, value: 4}
  - id: plants
    tiers:
      - {id: seed, value: 1}
      - {id: sprout, value: 3}
      - {id: tree, value: 10}
`))
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(doc.ChainIDs(), doc.SortedChainIDs())

	// Merging two items of a tier yields the next tier, until the chain's last one.
	tier := "seed"
	for {
		next, ok := doc.Next("plants", tier)
		if !ok {
			fmt.Println(tier, "is the top tier")
			break
		}
		fmt.Printf("%s -> %s (value %d)\n", tier, next.ID, next.Value)
		tier = next.ID
	}
	// Output:
	// [tools plants] [plants tools]
	// seed -> sprout (value 3)
	// sprout -> tree (value 10)
	// tree is the top tier
}

func ExampleDocument_Validate() {
	doc := mergegame.Document{Version: 1, Chains: []mergegame.Chain{{ID: "gems", Tiers: []mergegame.Tier{{ID: "shard", Value: 2}}}}}
	fmt.Println(doc.Validate())
	// Output:
	// mergegame: chain "gems" needs at least two tiers
}
