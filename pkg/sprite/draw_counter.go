package sprite

// DrawCounter counts the draw submissions of the batches it is attached to as Batch.Stats, and why sprites left the one-call atlas path. Draw only adds to it; call Reset once per frame for per-frame figures. A nil counter costs nothing.
type DrawCounter struct {
	// AtlasCalls counts Drawing.DrawAtlas submissions, and AtlasSprites the sprites in them.
	AtlasCalls, AtlasSprites int
	// SingleCalls counts sprites drawn on their own.
	SingleCalls int
	// Reasons counts why sprites drew on their own or a run was cut short, by reason: "tint", "blend", "mask", "effect", "mirror" and "unevenScale" for a sprite that cannot draw through DrawAtlas, "lone" for a run of one, and "alphaChange" for a run cut where opacity changes between full and faded.
	Reasons map[string]int
}

// Reset zeroes every count, keeping the Reasons map for reuse.
func (c *DrawCounter) Reset() {
	if c == nil {
		return
	}
	c.AtlasCalls = 0
	c.SingleCalls = 0
	c.AtlasSprites = 0
	clear(c.Reasons)
}

func (c *DrawCounter) atlas(n int) {
	if c == nil {
		return
	}
	c.AtlasCalls++
	c.AtlasSprites += n
}

func (c *DrawCounter) single(reason string) {
	if c == nil {
		return
	}
	c.SingleCalls++
	c.breakReason(reason)
}

func (c *DrawCounter) breakReason(reason string) {
	if c == nil {
		return
	}
	if c.Reasons == nil {
		c.Reasons = map[string]int{}
	}
	c.Reasons[reason]++
}
