# Agent Note: Signed remote config and A/B experiments (`liveops/remoteconfig`)

Status: implemented

## Problem

Shipped games need to adjust balance numbers, toggle crashing features, check minimum supported app versions without a dedicated server, and run sticky A/B experiments without waiting on store review. Fetching unsigned JSON from a CDN lets a compromised cache or MITM rewrite flags for every player, while ad-hoc client `rand` bucketing reshuffles players on every launch and corrupts experiment metrics.

## Decision

Split remote config into an NSGo-free core package (`pkg/online/liveops/remoteconfig`) shared by headless servers, backend daemons, CLI tools, and clients, plus a thin client wrapper (`liveops.RemoteConfig` in `pkg/online/liveops/remoteconfig.go`) and CLI verbs (`game remoteconfig keygen|check|sign|diff` in `internal/gamecli/remoteconfig.go`).

Related notes:
- [Consent manager](2026-11-28-consent-manager-1647.md) (privacy purposes gating exposure events)
- [Analytics batching and profiles](2026-11-28-analytics-batch-1646.md) (per-account properties and `experiment_exposure` delivery)
- [Wall-clock schedules](../feature/2026-12-01-liveops-schedule-1333.md) (reused for `Experiment.Event` windows)

### Format (`remoteconfig.yaml`, `version: 1`)

- Declares `version: 1`, optional non-negative `serial` (monotonic revision number for anti-rollback), optional `minAppVersion` (default and per-platform SemVer 2.0.0 floor plus `https://` `storeURL`), typed `keys` (`bool`, `int`, `float`, `string` with required typed `default`), ordered targeting `rules`, weighted `experiments`, and optional `signature`.
- `Parse` refuses unknown fields (`KnownFields(true)`), duplicate YAML keys, YAML anchors/aliases/merge keys, trailing YAML documents, invalid SemVer ranges, type mismatches between defaults/overrides and declared key types, and experiment weight sums outside `1..10000`.
- `Marshal` emits deterministic 2-space YAML prefixed with `# yaml-language-server: $schema=https://nsgo.games/schemas/remoteconfig.v1.json`, preserving `signature` so signed documents round-trip losslessly.

### Signature and anti-rollback contract

- `CanonicalBytes(doc)` validates `doc` and encodes its deterministic 2-space YAML with `signature` omitted.
- Document signatures sign `"nsgo-remoteconfig-v1\x00" || CanonicalBytes(doc)` with Ed25519 and format as `"v1.<keyID>.<base64url-nopad>"`, where `keyID` is `authtoken.KeyID(pub)` (first 8 bytes of SHA-256 in hex) and strict alphabet validation rejects whitespace or non-canonical encodings before base64 decoding.
- Server-evaluated `GET /v1/config` responses (`ServerResponse`) sign canonical unsigned JSON under a distinct domain separator (`"nsgo-remoteconfig-eval-v1\x00"`) so a resolved per-player payload can never be replayed as a raw document or vice versa.
- `liveops.RemoteConfig` requires at least one pinned Ed25519 public key (`RemoteConfigOptions.PublicKeys`), re-verifies signatures both on HTTP fetch and when reloading the local cache on startup (failing closed to embedded `Defaults` if the cache is tampered with), refuses any fetched payload whose `serial < highestSerial` (`remoteconfig.ErrRollback`), and in document mode also refuses same-serial equivocation when a fetched document carries `serial == highestSerial` with different canonical unsigned bytes.

### Deterministic bucketing and evaluation order

- `Bucket(salt, subject)` computes:
  `uint64_be(SHA-256("nsgo-remoteconfig-bucket-v1\x00" || salt || "\x00" || subject)[0:8]) % 10000`
  using big-endian decoding for architecture independence (32-bit, 64-bit, WASM) and NUL separators to prevent salt/subject boundary collisions. Modulo bias over `2^64` is `< 10^-15`.
- `subject` prefers `Identity.AccountID` (sticky across devices) and falls back to `Identity.InstallID` (sticky across launches). Empty subjects fail closed and are never assigned to percentage rules or experiments.
- Precedence order is fixed:
  1. First active experiment (in declaration order) whose assigned variant overrides the key. Control variants may omit `values` so they fall through to rules/defaults while still recording exposure.
  2. First matching rule (in declaration order) that overrides the key.
  3. The key's declared default value.

### Client isolation, transport caps and consent-gated exposures

- `Fetch(ctx)` enforces `https://` (allowing `http://` only on loopback hosts for local dev/tests), refuses HTTP redirects so bearer tokens cannot leak and HTTPS cannot downgrade, bounds response reads with `MaxResponseBytes` (1 MiB default), sends `If-None-Match`, and stages verified updates into `pending` without altering `active`.
- `Activate()` atomically promotes `pending` into `active` at a game-chosen boundary so gameplay values never mutate mid-level.
- Active experiment assignments emit `liveops.ExposureEventName` (`"experiment_exposure"`) through `liveops.Analytics`. Exposures are only marked deduplicated for the session when `Analytics.Track` returns `true` (consent allowed), so zero events are sent or buffered before consent, and `ReportExposures()` cleanly emits them once consent is granted.

## Alternatives considered

1. **Signing raw file bytes with a detached `.sig` sidecar instead of canonical YAML bytes with an embedded `signature` field**:
   - Strongest argument: zero canonicalization logic; any byte-level CDN tool can attach a sidecar without parsing YAML.
   - Rejected because shipping two coordinated files to a CDN risks version skew between the YAML and its `.sig` during propagation, breaks single-URL fetching (`ETag` covers one object), and prevents a signed `remoteconfig.yaml` from round-tripping through `Parse`/`Marshal` cleanly.
2. **Non-cryptographic hash (`fnv` / `xxhash`) for experiment bucketing**:
   - Strongest argument: marginally faster per evaluation and simpler code.
   - Rejected because `fnv` exhibits visible correlation on sequential IDs (`user-1`, `user-2`, ...) and short salts, whereas `crypto/sha256` is in the standard library, takes sub-microsecond time for remote config evaluation, and guarantees uniform avalanche across arbitrary ID schemes.
3. **Allowing unsigned client fetches by default with an opt-in `PublicKeys` field**:
   - Strongest argument: lowers initial setup friction during prototyping.
   - Rejected because teams routinely forget to turn verification on before launch; requiring at least one pinned `PublicKey` in `NewRemoteConfig` plus providing `game remoteconfig keygen` keeps setup to one command while making shipping unsigned config impossible.

## Consequences

- **Benefits**: Headless servers, CLI tools, native clients, and web builds share one evaluator and format; CDN tampering and cache rollback are cryptographically prevented; players keep stable experiment variants across devices and server replicas; mid-level value drift is impossible without explicit `Activate()`; exposure analytics strictly respect privacy consent.
- **Costs**: Canonical YAML signing requires strict YAML parsing (no anchors, aliases, merge keys, or duplicate keys) and clients must ship with at least one pinned Ed25519 public key (key rotation is supported by pinning multiple keys during rollout).
