### Added

- `pkg/online/netplay`: client-owned entities in `ServerWorld` and `ClientWorld` with `EntityState.Owner`, `Owner` spawn option, `ServerWorld.SetOwner` authority transfer, `ServerWorld.OnOwnerUpdate` server-side validation and correction, echo-free owner deltas, `ClientWorld.Owns`, `ClientWorld.Publish`, `ClientWorld.OnOwnerChanged`, automatic return to server ownership on disconnect, and per-field `owner: client` / `owner: server` enforcement via `LayoutDocument` (`SetLayouts`) (#1443).
- `pkg/online/gameserver`: `Limits.OwnerUpdatesPerSecond`, `Limits.BurstOwnerUpdates`, `ErrOwnerUpdateRateLimited`, and `Guard.WrapTransport` to rate-limit client owner-update packets per peer without throttling snapshot acknowledgments (#1443).

### Changed

- `pkg/online/netplay`: bumped replication wire protocol (`ReplicationVersion`) from 2 to 3 to widen the entity presence mask to 16 bits, replicate `EntityState.Owner`, and add client-to-server `OwnerUpdate` (message type 6) (#1443).
