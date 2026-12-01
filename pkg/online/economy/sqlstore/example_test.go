package sqlstore_test

import (
	"fmt"

	"github.com/nsgo-dev/game/pkg/online/economy/sqlstore"
)

func Example() {
	fmt.Println(sqlstore.SchemaVersion)
	// Output: 1
}
