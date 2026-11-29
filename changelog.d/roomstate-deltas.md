### Added

- `pkg/online/netplay/roomstate`: `State` holds named room fields with `ViewAll`, `ViewOwner`, `ViewTeam` or `ViewServer` visibility and encodes deterministic JSON deltas of the fields changed since a version for one viewer, sending `null` to viewers that lose sight of a deleted or re-scoped field and never revealing hidden fields to others (#1693).
