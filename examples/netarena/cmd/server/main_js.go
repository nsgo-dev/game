//go:build js

// The dedicated server listens on sockets, which a browser build has none of,
// so the web target only carries this refusal.
package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprint(os.Stderr, "netarena-server: a dedicated server runs outside the browser; build it for a desktop or server target\n")
	os.Exit(2)
}
