//go:build !release

package particles

import "github.com/nsgo-dev/nsgo/core"

func (e *Emitter) syncBatchStats() {
	e.batch.Stats = e.Stats
}

func (e *Emitter) drawChild(d *core.Drawing, ch *Emitter) {
	if ch.Stats == nil && e.Stats != nil {
		ch.Stats = e.Stats
		ch.Draw(d)
		ch.Stats = nil
		return
	}
	ch.Draw(d)
}
