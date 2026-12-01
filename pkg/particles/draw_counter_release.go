//go:build release

package particles

import "github.com/nsgo-dev/nsgo/core"

func (*Emitter) syncBatchStats() {}

func (*Emitter) drawChild(d *core.Drawing, ch *Emitter) {
	ch.Draw(d)
}
