# Agent Note: Agent-driven generated assets, six generator kinds, and v2 provenance schemas

Status: implemented

## Problem

Earlier incremental slices of `nsgo-dev/game#1748` (`.agents/notes/implemented/feature/2026-11-28-asset-generator-kinds.md` and `.agents/notes/implemented/feature/2026-11-30-asset-generation-mcp-tools.md`) added the six `AssetGeneratorKind` enum values and basic MCP wrappers, but left four gaps:

1. `textures`, `models`, `animation`, and `tiles` had no in-memory decoders, previews, or multi-file Pick/Undo support and were refused before calling a generator.
2. `asset_generate`, `asset_candidates`, and `asset_vary` did not enforce the Art and audio privacy switch (`PrivacyArtAndAudio`), returned no style checks or preview thumbnails, and had no way for an agent to mark a recommended candidate with a reason while preserving the person-only Pick invariant.
3. `.source.yaml` and `editor.yaml` had no version-2 schemas or explicit migrations for strict `kind`/`files` validation and persisted `agent.generators`, and `credits.Collect` did not attribute secondary files listed in `files`.
4. `game release` did not write a generated-content disclosure summary beside `CREDITS.md`.

## Decision

1. **All six generator kinds validated strictly in memory**: `AssetGeneratorKind.Generatable()` now returns `k.Valid()`. `pkg/editor/asset_gen_kinds.go` validates every untrusted payload in memory before anything touches disk:
   - `textures`: albedo PNG plus optional normal/roughness maps decoded via `decodeUntrustedImage`, paired with a deterministic `resource.Material` `.material.yaml` draft and `texseam.Check`.
   - `models`: glTF 2.0 `.glb` decoded with `gltf.Load(raw, nil)` (forbidding external URIs), checking embedded images, finite bounds, triangle and texture budgets against `brief.yaml`, rendering an isometric software thumbnail, and loading directly into the model viewer via `PreviewGeneratedModelCandidate`.
   - `animation`: either a sprite strip sliced into an atlas JSON validated by `sprite.LoadAtlas`, or glTF animation clips validated by `gltf.Load(raw, nil)`.
   - `tiles`: a tile-grid-aligned PNG paired with a deterministic `tilemap.TilesetDoc` `.tileset.yaml` draft with terrain rules validated by `tilemap.ParseTileset`.
   - `PickGeneratedCandidate` and `UndoPickedCandidate` atomically write/restore the primary file, all secondary `ExtraFiles`, and the v2 `.source.yaml` sidecar (listing all covered files in `files`) as ONE undoable History step.
2. **Person-only Pick invariant and privacy gating**: `editormcp` exposes `asset_generate`, `asset_candidates`, `asset_vary`, and `asset_recommend` (returning style checks and labeled PNG contact-sheet thumbnails) and deliberately exposes NO pick tool. `PickGeneratedCandidate` and `UndoPickedCandidate` refuse calls when `AgentMutating() || AgentActorActive()` with `ErrAssetPickPersonOnly`. All four tools require `PrivacyArtAndAudio` in `checkPrivacyPre` and `checkPrivacyPost`, and `asset_generate` checks target/reference paths against `checkPathPrivacy`. `SubmitArtAndSoundPrompt` routes art/sound tasks through `AgentTaskArtSound`.
3. **Version-2 additive schema bumps without breaking Go API compatibility**: `pkg/importsettings` keeps `AssetSourceVersion = 1` / `AssetSourceSchemaURL` unchanged and adds `AssetSourceCurrentVersion = 2` (`source.v2.json`) plus `MigrateAssetSource`. `pkg/editor` keeps `SettingsVersion = 1` / `SettingsSchemaURL` unchanged and adds `SettingsCurrentVersion = 2` (`editor-settings.v2.json`, adding `agent.generators` while v1 rejects it) plus `MigrateEditorSettings`. Keeping v1 constants intact avoids breaking `apidiffcheck` while allowing lossless round-trips of both v1 and v2 documents.
4. **Multi-file credits and store disclosure**: `credits.Collect` indexes every path in `AssetSource.Files` against its sidecar's license, and `game release` writes a deterministic `GENERATED_CONTENT.md` (`credits.WriteGeneratedContent`) beside `CREDITS.md` whenever any `*.source.yaml` sidecar exists.

5. **Recovery keeps secondary files**: a completed job is the source of truth after a restart and for a fingerprint dedup hit, so `pkg/tooling/genjob` moves to version 2 (`genjob.CurrentVersion = 2`, with `genjob.Version = 1` kept unchanged so the exported constant stays API-compatible) and records each candidate's secondary outputs under `files` (stored file name, project-relative `path`, media type, size, SHA-256). Recovery re-checks every file's size and hash, refuses a `path` outside the target's stem, re-validates the content (PNG decode, `resource.Material`, `tilemap.ParseTileset`, `sprite.LoadAtlas`), and restores the tile grid and sprite frame metadata from the drafts. Any failure drops the whole request rather than letting Pick write a partial set.
6. **Re-pick removes stale secondary files**: Pick reads the existing sidecar for the target and, in the same undoable step, deletes the secondary files it listed that the new candidate does not produce, so no file is left without provenance. Undo restores them.
7. **Secondary files have no hash of their own**: they inherit the sidecar's license, and only the primary file's `sha256` is checked. This keeps the v2 sidecar format as shipped in this change; per-file hashes in `files` would let release checks detect a replaced secondary file and are left for a later version.

## Alternatives considered

### Re-derive secondary files at recovery from the primary bytes

Strongest argument: no format change to `job.yaml`. Rejected: the normal and roughness maps are separate generator outputs, and the atlas and tileset drafts depend on wire parameters (frame size, fps, tile size, terrain mode) that the job record does not keep, so they cannot be rebuilt from the primary PNG alone.

### Mutate `AssetSourceVersion` and `SettingsVersion` constants from 1 to 2

Strongest argument: single version constant per package. Rejected: changing exported constant values is an incompatible Go API change flagged by `apidiffcheck`, whereas the repository's established multi-version pattern (`tilemap.TilesetFormatVersion`/`TilesetCurrentVersion`, `cutscene.MinVersion`/`CurrentVersion`, `gameui.ScreenMinVersion`/`ScreenFormatVersion`) keeps v1 constants stable and adds `*CurrentVersion` and `*SchemaURLV2`.

### Allow the agent to pick generated candidates into a staging branch or pending review

Strongest argument: fewer clicks when prototyping. Rejected: generated media carries external license and commercial-use obligations and binary payloads cannot be diffed line-by-line like scene YAML; keeping Pick strictly person-only ensures a person inspects the preview, checks, and recommendation reason before any generated byte enters the project.

## Consequences

- Agents can generate, inspect, vary, and recommend assets across all six generator families under `PrivacyArtAndAudio` without ever writing authored project files.
- `PickGeneratedCandidate` writes version-2 `.source.yaml` sidecars covering all multi-file outputs, and `game release` writes `GENERATED_CONTENT.md` beside `CREDITS.md` for store AI-content disclosures.
- Supersedes the remaining open items noted in `.agents/notes/implemented/feature/2026-11-28-asset-generator-kinds.md` and `.agents/notes/implemented/feature/2026-11-30-asset-generation-mcp-tools.md`.
