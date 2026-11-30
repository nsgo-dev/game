package sprite

// DrawCounter records sprite draw submissions and why batching broke. It is
// optional and performs no work when nil.
type DrawCounter struct {
	AtlasCalls, SingleCalls int
	AtlasSprites            int
	Reasons                 map[string]int
}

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
	if c.Reasons == nil {
		c.Reasons = map[string]int{}
	}
	c.Reasons[reason]++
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
