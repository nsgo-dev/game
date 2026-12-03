### Added

- `editor/editormcp`: add `asset_recommend` and upgrade `asset_generate`, `asset_candidates`, and `asset_vary` to return `brief.yaml` style checks, preview contact-sheet thumbnails, and recommendation metadata while enforcing the Art and audio privacy switch and keeping Pick strictly person-only (#1748).
- `editor`: implement strict in-memory validators, previews, and single-undo multi-file Pick for `textures` (albedo + optional normal/roughness maps + `.material.yaml` draft), `models` (glTF 2.0 `.glb` validated with `pkg/gltf` and inspectable via `PreviewGeneratedModelCandidate`), `animation` (sprite strip sliced into atlas JSON or glTF animation clips), and `tiles` (tileset PNG + `.tileset.yaml` draft with terrain rules), plus `SubmitArtAndSoundPrompt` routing through `AgentTaskArtSound` (#1748).
- `importsettings`, `editor`: bump `.source.yaml` (`AssetSourceCurrentVersion = 2`, `source.v2.json`) and `editor.yaml` (`SettingsCurrentVersion = 2`, `editor-settings.v2.json`, adding `agent.generators`) with backward-compatible `MigrateAssetSource` and `MigrateEditorSettings` (#1748).
- `tooling/credits`, `game release`: cover multi-file `.source.yaml` `files` entries in license/credits checks and write a deterministic `GENERATED_CONTENT.md` AI-content disclosure summary beside `CREDITS.md` (#1748).

### Changed

- `tooling/genjob`: job records move to version 2 (`genjob.CurrentVersion`) and store each candidate's secondary files in `Candidate.Files`, so a generation recovered after a restart or reused by fingerprint keeps its normal and roughness maps, material, atlas and tileset drafts; version 1 records still load. `Candidate` gains a slice field and is no longer comparable with `==` (#1748).
