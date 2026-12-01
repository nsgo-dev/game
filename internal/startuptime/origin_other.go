//go:build (!js || !wasm) && !release

package startuptime

import "time"

func navigationOffset() (time.Duration, bool) { return 0, false }

func markHost(string) {}
