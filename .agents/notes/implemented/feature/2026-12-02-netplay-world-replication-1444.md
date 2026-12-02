# Agent Note: Netplay entities.World replication bridge and net/replication.yaml format

Status: implemented

## Problem

Games using `pkg/entities.World` and `pkg/entities.Prefab` with `pkg/online/netplay` had to hand-write per-tick mirroring between ECS entities and `ServerWorld` / `ClientWorld` snapshots. Hand-written glue easily drops spawns between ticks, leaks client entities after despawns or server restarts, lets server and client prefab tables drift silently, overwrites client-only components, or bypasses per-component ownership rules.

At the same time, `pkg/online/gameserver` imports `pkg/online/netplay` and must remain completely free of `github.com/nsgo-dev/nsgo` dependencies (enforced by `TestHeadlessPackagesDoNotDependOnNSGo`), whereas `pkg/entities` depends on `github.com/nsgo-dev/nsgo/core` and `pkg/save`. Meanwhile, `pkg/entities` must not import `pkg/online/netplay` so single-player games such as `examples/caverun` never link networking transports.

## Decision

Split the `entities.World` replication feature across two packages with explicit, acyclic boundaries:

1. **Headless YAML configuration in `pkg/online/netplay`** (`replication_config.go`):
   - Defines version 1 `net/replication.yaml` (`ReplicationConfigVersion = 1`, `ReplicationDocument`, `ReplicatedPrefab`, `ReplicatedComponent`, `ReplicationSchemaURL = "https://nsgo.games/schemas/replication.v1.json"`).
   - `ParseReplicationYAML` decodes with `KnownFields(true)`, refuses trailing YAML documents and invalid versions/kinds/modes/owners/negative limits, and returns located `*loaderr.Error` diagnostics.
   - `EncodeReplicationYAML` validates and writes canonical two-space YAML with the `# yaml-language-server` header, `prefabs` sorted by ascending `kind`, and `components` sorted by ascending `name` for deterministic, lossless round trips.
   - `PrefabTableHash(map[uint16]string)` computes a deterministic 64-bit SHA-256-derived fingerprint over sorted `(kind, prefabName)` entries so code-driven and YAML-driven configurations produce identical hashes across architectures.
   - Preserves the existing `netplay.ReplicatorConfig` and `netplay.EntitySpawn` types without breaking API compatibility.

2. **ECS replication bridge in `pkg/online/netplay/worldsync`**:
   - Imports both `pkg/online/netplay` and `pkg/entities` without introducing NSGo imports into `pkg/online/netplay` or `pkg/online/gameserver`, and without introducing `netplay` imports into `pkg/entities`.
   - `WorldReplicator` wraps `*netplay.ServerWorld` and `*entities.World`, maintains a bidirectional `netplay.EntityID <-> entities.Entity` table, hooks `World.OnDestroy` so both `Despawn` and direct `world.Destroy` remove replicated entities, enforces `ReplicatorConfig.SpawnLimit` (`ErrSpawnLimitReached`) and registered kinds (`ErrUnknownKind`), and syncs chosen components registered via `Sync[T]` or `SyncFromDocument`.
   - `WorldMirror` wraps `*netplay.ClientWorld` and `*entities.World`, maintains its own bidirectional `EntityID <-> entities.Entity` table, verifies the 64-bit `PrefabTableHash` on every entity before spawning (`ErrPrefabTableMismatch`), refuses unregistered kinds (`ErrUnknownKind`), delivers custom `spawnData` via `OnSpawnData` (rolling back and destroying the entity on error), applies synced components with optional interpolation (`Interpolate(renderTick)`), cleans up entities on despawns and server epoch resets, and leaves non-synced components strictly local.

### Wire frame and mapping contract

Every replicated entity's state travels inside `netplay.EntityState.Props` (leaving replication v3 wire framing unchanged) using a versioned binary frame (`'W'`, `0x01`):

- `tableHash` (`uint64` LE): checked on every snapshot before spawning or applying updates.
- `flags` (`uint8`): presence bits for `spawnData`, `components`, `clientSeq`, and `correctionSeq`.
- `spawnData` (`uvarint` length + bytes): retained on the server entity record so late joiners receive the entity's spawn payload in full snapshots.
- `components` (sorted by ascending component name): each entry carries flags (`removed`, `binary`, `clientOwned`), name, and payload bytes.
- Codec priority for `Sync[T]`: (1) explicit binary `LayoutCodec[T]` via `WithCodec`, (2) deterministic binary codec derived from `#1442` `netplay.LayoutDocument` (using `wire.QuantizeFloat` / `wire.DequantizeFloat` when quantized), (3) registered `entities.RegisterCodec[T]` JSON codec fallback. Components without any codec return `ErrCodecNotFound`.
- Per-component ownership (`#1443`): `WorldReplicator` handles `ServerWorld.OnOwnerUpdate`, rejects any client packet containing `OwnerServer`, `OnSpawn`, `Never`, or unregistered components, validates `OwnerClient` updates via `ReplicatorConfig.OnOwnerComponent`, and increments `correctionSeq` whenever an update is rejected, clamped, or overridden on the server. `WorldMirror` always applies `OwnerServer` components and preserves the owning client's live local `OwnerClient` components unless the entity just spawned, ownership changed, or `correctionSeq` advanced.

### Relationship to prior notes

- Builds on [World replicator configuration](2026-11-29-world-replicator-1444.md) and [replicated entity spawn](../architecture/2026-11-29-entity-spawn-1444.md), which established the initial `netplay.ReplicatorConfig` and `netplay.EntitySpawn` contracts.
- Extends [Netplay entity layout contract](2026-11-29-net-layout-contract.md) and [Netplay client-owned entities and replication v3 authority contract](../architecture/2026-12-01-netplay-client-owned-entities-1443.md).

## Alternatives considered

1. **Place `WorldReplicator` and `WorldMirror` directly in `pkg/online/netplay`**: matches the original issue snippet's single `netplay.` qualifier, but `pkg/online/gameserver` imports `pkg/online/netplay` and must stay NSGo-free (`TestHeadlessPackagesDoNotDependOnNSGo`). Importing `pkg/entities` from `pkg/online/netplay` would pull `github.com/nsgo-dev/nsgo/core`, `pkg/save`, and `pkg/sound` into every headless dedicated server build.
2. **Place the bridge in `pkg/entities`**: avoids breaking `gameserver`'s headless guarantee, but would pull `pkg/online/netplay` (and its transport dependencies) into `pkg/entities` and bloat single-player games such as `examples/caverun`.
3. **Bump `netplay.ReplicationVersion` to v4 to add prefab table hash and component records to the core snapshot header**: avoids wrapping a sub-frame inside `EntityState.Props`, but forces wire breakage for all existing v3 peers that do not use `entities.World` and duplicates delta/split-snapshot plumbing that `ServerWorld` already provides over `Props`.

## Consequences

- **Benefits**: `pkg/online/netplay` and `pkg/online/gameserver` remain 100% NSGo-free; `pkg/entities` and single-player binaries pay zero size cost; `net/replication.yaml` is schema-validated, deterministic, and usable by headless tools; and ECS games get one-declaration prefab spawning, late-join sync, prefab table mismatch detection, layout/JSON codec selection, interpolation, and per-component client ownership over replication v3.
- **Costs**: callers import both `pkg/online/netplay` and `pkg/online/netplay/worldsync` (using `worldsync.NewWorldReplicator`, `worldsync.NewWorldMirror`, `worldsync.Sync[T]`); synced component state on an entity is re-packed into `Props` whenever any synced component on that entity changes (unchanged entities still send zero `Props` bytes via `ServerWorld`'s delta bitmask).
- **Verification**: `-race` loopback tests in `pkg/online/netplay/worldsync` cover spawn/update/despawn, direct `world.Destroy`, late join with `spawnData`, `SpawnLimit`, unknown kinds, prefab table mismatch, `LayoutCodec` + `LayoutDocument` quantized codecs + `entities.RegisterCodec` fallback, non-synced local components, per-component owner validation/clamping/rejection/forgery/transfer, interpolation, `Every` cadence, and server epoch resets; `pkg/online/netplay` verifies `net/replication.yaml` round-trip, conformance (`formattest`), and `*loaderr.Error` diagnostics; `examples/squadhost` exercises the full stack end to end with `gameserver.Host`.
