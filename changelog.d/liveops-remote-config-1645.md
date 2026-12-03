### Added

- `game/pkg/online/liveops/remoteconfig`: add NSGo-free signed `remoteconfig.yaml` (`version: 1`) format with JSON Schema (`remoteconfig.v1.json`), Ed25519 signing/verification over canonical unsigned YAML bytes, deterministic SHA-256 bucketing evaluator (`Bucket`, `Document.Evaluate`, `minAppVersion` forced-update checks, `#1333` schedule event windows), semantic `Diff`, and hot-reloading `GET /v1/config` and `GET /v1/config/document` HTTP `Service` (#1645).
- `game/pkg/online/liveops`: add client `RemoteConfig` with pinned Ed25519 key verification, anti-rollback `serial` enforcement, HTTPS and response-size caps, ETag conditional fetching, offline cache fallback, `Activate` mid-level isolation, typed getters (`Bool`, `Int`, `Float`, `String`), forced-update checks, and consent-gated `experiment_exposure` analytics reporting (#1645).
- `game/cmd/game`: add `game remoteconfig keygen|check|sign|diff` subcommand for generating Ed25519 keys, validating configs (including `-verify` and `-schedule` cross-checks), signing canonical documents, and printing semantic diffs (#1645).

### Changed

- `game/pkg/online/liveops/schedule`: Android builds no longer embed `time/tzdata` and read the system time zone data instead, saving about 450 KB per APK and AAB; every other platform still embeds it (#1645).
