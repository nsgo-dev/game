### Added

- The shmup2d template pauses when its active controller disconnects and shows a localized recovery prompt, which a tap or click also dismisses (#1568).

### Fixed

- The platformer2d, fps3d and shmup2d templates' string tables point their editor schema at `https://nsgo.games/schemas/l10n.v1.json`, so saving them through `l10n` no longer rewrites the header.
