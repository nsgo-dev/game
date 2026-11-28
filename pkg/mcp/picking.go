package mcp

// PickHit identifies an entity selected at a running-game viewport point.
type PickHit struct {
	Ref       string
	ObjectRef string
	Layer     string
	Distance  float32
}

// PickPointFunc resolves a viewport point to ordered hits, topmost first.
type PickPointFunc func(x, y float32, all bool) []PickHit

// SortPickHits orders hits by nearest distance while preserving stable order for ties.
func SortPickHits(hits []PickHit) {
	for i := 1; i < len(hits); i++ {
		for j := i; j > 0 && hits[j].Distance < hits[j-1].Distance; j-- {
			hits[j], hits[j-1] = hits[j-1], hits[j]
		}
	}
}
