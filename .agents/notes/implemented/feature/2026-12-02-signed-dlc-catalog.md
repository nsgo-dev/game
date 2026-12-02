# Agent Note: Signed DLC catalog, rollback protection, and cache pruning

Status: implemented

## Problem

`assets.DLCManager` previously verified only a per-pack Ed25519 signature over the pack archive's 32-byte SHA-256 digest (`PackSpec.Signature`). A pack's `id`, `group`, `version`, `url`, `min_build`, `max_build`, and `size` were unsigned, so anyone serving the manifest could reassign one signed archive to another pack ID or group, alter build bounds, or serve an older signed version indefinitely. In addition, games had no API to fetch and cache a catalog for offline starts, compute pending download sizes net of resumable `.part` files, or enumerate and prune superseded `id@version` packs from `PackCache`.

## Decision

`pkg/assets/dlc_catalog.go` defines a strict version-1 JSON catalog document (`Catalog`, `CatalogVersion = 1`) carrying `version`, a strictly positive monotonic `serial`, `packs`, and an Ed25519 `signature`.

### Catalog format and signature scope

- `ParseCatalog` decodes with `decodeStrictJSON` (refusing unknown fields, case-folded duplicate keys, and trailing data) and validates `version == 1`, `serial > 0`, unique non-empty pack IDs, valid build ranges, non-negative sizes, valid 64-character hex SHA-256 digests, and valid optional signatures, returning located `*loaderr.Error` values.
- `EncodeCatalog` emits canonical 2-space indented JSON (`SetEscapeHTML(false)`) with `packs` sorted by `id` (never `null`) and a trailing newline so `ParseCatalog` → `EncodeCatalog` is deterministic and lossless.
- `Catalog.CanonicalBytes` encodes compact single-line JSON (`SetEscapeHTML(false)`) containing `version`, `serial`, and `packs` sorted by `id`, covering each pack's `id`, `group`, `url`, `version`, `min_build`, `max_build`, `size`, and lowercase `sha256` (excluding `Catalog.Signature` and standalone `PackSpec.Signature`). Because canonical catalog bytes are JSON objects (always longer than 32 bytes and beginning with `{`), they cannot collide with the raw 32-byte SHA-256 digests signed by `SignPack`.
- `SignCatalog` and `VerifyCatalog` sign and verify `CanonicalBytes` with Ed25519. Standalone `PackSpec.Signature` remains supported for packs distributed without a catalog; packs from a catalog verified by `DLCManager.FetchCatalog` or `CachedCatalog` are tracked on the manager by canonical tuple so callers need not duplicate per-pack signatures, while any tampered field or non-empty bad `PackSpec.Signature` still fails closed with `ErrInvalidSignature`.

### Rollback protection, offline starts, updates, and pruning

- `CatalogStore` (`LoadCatalog` / `SaveCatalog`) persists the canonical signed catalog across launches. `DLCOptions.Storage` wires `CoreCatalogStore` over NSGo's `core.Storage` under `DefaultCatalogStorageKey` by default; `NewFileCatalogStore` (atomic temp file + rename) and `NewMemoryCatalogStore` cover non-Scope and test environments.
- `DLCManager.FetchCatalog` verifies the downloaded catalog (failing closed with `ErrInvalidSignature` unless `AllowUnsigned` is set) and enforces `cat.Serial >= max(inMemoryLastSerial, storedSerial)`, refusing lower serials as well as a different catalog body at the same serial with `ErrCatalogRollback`. On transport/network errors when `ctx` is not cancelled, it falls back to `CatalogStore` after re-verifying the cached catalog's signature; tampered catalogs, rollback responses, and non-200 HTTP statuses never fall back to the cache.
- `DLCManager.Updates(c)` is read-only, skips packs incompatible with `DLCOptions.AppBuild`, verifies existing cache entries by size and SHA-256, and reports `DownloadBytes = max(Spec.Size - resumablePartBytes, 0)` (ignoring oversized `.part` entries).
- `PackCache.Keys() ([]string, error)` enumerates sorted committed pack keys on both `DirPackCache` and `MemoryPackCache`. `DLCManager.Prune(c)` removes completed cache entries not listed in `c` (refusing a nil catalog), skipping currently mounted packs and marking them `removePending` so they are deleted when their last mount closes, matching `Remove`.
- `pkg/tooling/dlc` ([deterministic DLC pack builder](2026-11-29-dlc-pack-builder.md)) writes and signs `catalog.json` alongside `manifest.json` during `game dlc build` (auto-incrementing `serial` from any existing `catalog.json` unless `-serial` is specified, and refusing a lower explicit serial), and `game dlc verify` validates both `catalog.json` signatures and local archives.

## Alternatives considered

- **Extend `PackManifest` in place with `serial` and `signature` fields**: Rejected because `PackManifest` is an unversioned legacy format whose strict parser explicitly refuses unknown top-level keys such as `signature` (`TestParsePackManifestRefusesUnknownFields`), and introducing a dedicated versioned `Catalog` preserves backward compatibility for standalone `manifest.json` consumers while adding a required `version: 1` field.
- **Keep `PackCache` unchanged and introduce an optional `KeyLister` interface**: Rejected because `pkg/assets` is experimental, the issue specifies `PackCache.Keys() ([]string, error)` directly on both caches, and making `Keys` part of `PackCache` ensures every custom cache supports `Prune` without silent no-ops.
- **Sign a separate YAML catalog format**: Rejected because `PackSpec` and `manifest.json` are already JSON, `pkg/assets` already has strict duplicate-key-refusing JSON decoding (`decodeStrictJSON`), and program-generated catalogs (`game dlc build`, `CatalogStore`) are explicitly permitted to use JSON without adding YAML canonicalization ambiguity to cryptographic signatures.

## Consequences

- **Benefits**: Pack metadata (`id`, `group`, `url`, `version`, build range, `size`, `sha256`) and catalog freshness (`serial`) are cryptographically bound under one Ed25519 signature; games can preview exact remaining download sizes before downloading, start offline from a re-verified cached catalog, and reclaim disk space safely without breaking mounted packs.
- **Costs**: Adding `Keys() ([]string, error)` to `PackCache` is an incompatible API change for any out-of-tree `PackCache` implementation (documented under `### Changed` in `changelog.d/signed-dlc-catalog.md` per the experimental package policy). `Updates` hashes already-cached packs to guarantee accuracy against on-disk corruption, which does linear I/O over cached packs when called.

Moved from `pkg/assets` to `pkg/assets/remote` in [Decouple pkg/assets from net/http and crypto/tls via pkg/assets/remote](../architecture/2026-12-02-assets-remote-split-2914.md).
