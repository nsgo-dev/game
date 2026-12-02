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

## Alternatives considered

### Mutate `AssetSourceVersion` and `SettingsVersion` constants from 1 to 2

Strongest argument: single version constant per package. Rejected: changing exported constant values is an incompatible Go API change flagged by `apidiffcheck`, whereas the repository's established multi-version pattern (`tilemap.TilesetFormatVersion`/`TilesetCurrentVersion`, `cutscene.MinVersion`/`CurrentVersion`, `gameui.ScreenMinVersion`/`ScreenFormatVersion`) keeps v1 constants stable and adds `*CurrentVersion` and `*SchemaURLV2`.

### Allow the agent to pick generated candidates into a staging branch or pending review

Strongest argument: fewer clicks when prototyping. Rejected: generated media carries external license and commercial-use obligations and binary payloads cannot be diffed line-by-line like scene YAML; keeping Pick strictly person-only ensures a person inspects the preview, checks, and recommendation reason before any generated byte enters the project.

## Consequences

- Agents can generate, inspect, vary, and recommend assets across all six generator families under `PrivacyArtAndAudio` without ever writing authored project files.
- `PickGeneratedCandidate` writes version-2 `.source.yaml` sidecars covering all multi-file outputs, and `game release` writes `GENERATED_CONTENT.md` beside `CREDITS.md` for store AI-content disclosures.
- Supersedes the remaining open items noted in `.agents/notes/implemented/feature/2026-11-28-asset-generator-kinds.md` and `.agents/notes/implemented/feature/2026-11-30-asset-generation-mcp-tools.md`.
