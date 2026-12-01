//go:build js && wasm && !release

package startuptime

import (
	"math"
	"syscall/js"
	"time"
)

func navigationOffset() (time.Duration, bool) {
	perf := js.Global().Get("performance")
	if !perf.Truthy() {
		return 0, false
	}
	origin := perf.Get("timeOrigin")
	if origin.Type() != js.TypeNumber {
		return 0, false
	}
	if o := origin.Float(); math.IsNaN(o) || math.IsInf(o, 0) || o <= 0 {
		return 0, false
	}
	nowFn := perf.Get("now")
	if nowFn.Type() != js.TypeFunction {
		return 0, false
	}
	ms := perf.Call("now").Float()
	if math.IsNaN(ms) || math.IsInf(ms, 0) || ms < 0 {
		return 0, false
	}
	return time.Duration(math.Round(ms * float64(time.Millisecond))), true
}

func markHost(name string) {
	defer func() { _ = recover() }()
	perf := js.Global().Get("performance")
	if !perf.Truthy() || perf.Get("mark").Type() != js.TypeFunction {
		return
	}
	perf.Call("mark", "nsgo:"+name)
}
