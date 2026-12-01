### Added

- `game/pkg/online/liveops/schedule`: core-free wall-clock schedule package (`Load`, `Marshal`, `Period`, `Next`, `Active`) for daily, weekly and monthly resets and half-open `[start, end)` event windows in IANA time zones (with embedded `time/tzdata`) (#1333).
- `game/pkg/online/leaderboard/selfhost`: optional `at` ("HH:MM") and `tz` (IANA time zone) fields per resetting board, delegating period calculation to `pkg/online/liveops/schedule` while keeping midnight-UTC defaults identical (#1333).
- `game/pkg/tooling/assetcheck`: `game check` validation for `schedule.yaml` and `*.schedule.yaml` files (unknown zones, `end` before `start`, and overlapping event IDs) (#1333).
