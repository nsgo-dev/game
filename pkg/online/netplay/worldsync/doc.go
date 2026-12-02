// Package worldsync is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package worldsync bridges pkg/entities.World and pkg/online/netplay replication:
// WorldReplicator spawns registered prefabs on the authoritative server and replicates
// chosen components through ServerWorld, while WorldMirror spawns matching prefabs on
// clients, applies synced components with optional interpolation, enforces per-component
// owner authority rules, verifies prefab table fingerprints, and maintains bidirectional
// netplay.EntityID <-> entities.Entity mappings.
package worldsync
