package tags_test

import (
	"fmt"

	"github.com/nsgo-dev/game/pkg/tags"
)

func ExampleParse() {
	reg, err := tags.Parse([]byte(`version: 1
tags:
  - name: status.debuff.stun
  - name: ability.fire
`))
	if err != nil {
		fmt.Println(err)
		return
	}
	// Has matches declared names exactly, not their parents.
	fmt.Println(reg.Has("ability.fire"), reg.Has("ability"))

	// Encode writes the tags sorted by name.
	out, err := tags.Encode(reg)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Print(string(out))
	// Output:
	// true false
	// version: 1
	// tags:
	//   - name: ability.fire
	//   - name: status.debuff.stun
}

func ExampleContainer() {
	c := tags.Container{}
	// Two effects stun the entity, so the tag holds two references.
	c.Add("status.debuff.stun")
	c.Add("status.debuff.stun")

	// Has matches parents and children; HasExact only the tag itself.
	fmt.Println(c.Has("status.debuff"), c.HasExact("status.debuff"))

	c.Remove("status.debuff.stun")
	fmt.Println("after one removal:", c.HasExact("status.debuff.stun"))
	c.Remove("status.debuff.stun")
	fmt.Println("after two removals:", c.HasExact("status.debuff.stun"), len(c))
	// Output:
	// true false
	// after one removal: true
	// after two removals: false 0
}

func ExampleQuery_Match() {
	c := tags.Container{}
	c.Add("ability.fire")
	c.Add("status.debuff.stun")

	q := tags.Query{
		All:  []string{"ability"},
		Any:  []string{"ability.ice", "status.debuff"},
		None: []string{"status.immune"},
	}
	fmt.Println(q.Match(c))

	// Gaining an immunity rules the entity out.
	c.Add("status.immune.stun")
	fmt.Println(q.Match(c))
	// Output:
	// true
	// false
}
