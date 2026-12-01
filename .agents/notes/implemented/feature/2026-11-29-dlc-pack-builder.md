# Agent Note: Deterministic DLC pack builder

Status: implemented

## Problem

`assets.DLCManager` can verify and mount signed ZIP packs, but projects had no repository-supported way to produce the archive, digest, signature, or manifest entry it consumes.

## Decision

`pkg/tooling/dlc` owns a strict version-1 YAML definition and builds packs from already-encoded asset files. It sorts selected paths, fixes ZIP entry timestamps to the Unix epoch, writes a stable archive name, computes SHA-256, optionally signs the raw digest with an Ed25519 private key supplied by `GAME_PACK_KEY`, merges a sorted `manifest.json` entry, and writes and signs the monotonically versioned `catalog.json` ([signed DLC catalog](2026-12-02-signed-dlc-catalog.md)). `game dlc build` exposes this flow and `game dlc verify` checks local archives, hashes, and optional catalog/pack signatures before upload.

The definition parser refuses unknown fields and extra YAML documents, reports validation failures through `*loaderr.Error`, and is covered by shared format conformance and load-error tests. Include and exclude globs operate on slash-separated relative paths. A pack definition is intentionally independent of `game.yaml` so release automation can build from an asset output directory without mutating project settings.

## Alternatives considered

Using a shell script or an external ZIP tool would have reduced Go code, but archive timestamps and file ordering would vary across hosts and signing behavior would drift from the runtime verifier. Extending `game assets` would reuse its inputs, but would couple pack publication to the full asset rebuild and make a pack definition unavailable to CI jobs that already have built assets.

## Consequences

Repeated builds of the same files and definition produce byte-identical ZIPs, and CI can fail before upload when a manifest or signature is invalid. Patch/base diffing and editor integration remain follow-up work because this slice establishes the archive and manifest contract first.
