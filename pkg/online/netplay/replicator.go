package netplay

import "fmt"

// ReplicatorConfig describes prefab kinds and spawn limits for world replication.
type ReplicatorConfig struct {
	Prefabs    map[uint16]string
	SpawnLimit int
}

// Validate checks prefab mappings and limits.
func (c ReplicatorConfig) Validate() error {
	if c.SpawnLimit < 0 {
		return fmt.Errorf("netplay: spawn limit must be non-negative")
	}
	for k, v := range c.Prefabs {
		if v == "" {
			return fmt.Errorf("netplay: prefab kind %d has empty name", k)
		}
	}
	return nil
}
