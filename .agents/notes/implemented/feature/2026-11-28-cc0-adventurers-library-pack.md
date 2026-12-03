# Agent Note: CC0 Adventurers library pack

Status: implemented

## Problem

The shared library had only a 2D tile pack, so the 3D templates had no multi-bone rigged character that an agent or developer could install, inspect with triangle and clip-duration counts, check against a locomotion animation graph, and credit through `game credits` (#1964).

## Decision

The library ships `cc0-adventurers` (`1.1.0`) with two original CC0-1.0 low-poly rigged text glTF characters, `knight.gltf` and `mage.gltf`, generated deterministically in pure Go by `tools/cc0adventurers`. Both share a 12-joint humanoid skeleton (`Hips`, `Spine`, `Chest`, `Head`, `LeftUpperArm`, `LeftLowerArm`, `RightUpperArm`, `RightLowerArm`, `LeftUpperLeg`, `LeftLowerLeg`, `RightUpperLeg`, `RightLowerLeg`) matching `anim3d.HumanoidBones` and the same twelve clips (`Attack`, `AttackHeavy`, `Block`, `Death`, `Defeat`, `Dodge`, `Hit`, `Idle`, `Jump`, `Run`, `Victory`, `Walk`) with distinct durations.

- Each model's `.gltf.import.yaml` sidecar carries CC0-1.0 credits for `nsgo-dev/game contributors` plus per-clip import settings (`fps: 30` and explicit `loop` flags for all twelve clips).
- `adventurer.animgraph.yaml` (`type: animgraph`, `version: 1`, `model: packs/cc0-adventurers/knight.gltf`) wires all twelve clips into a locomotion `blend1d` + state machine (`locomotion`, `jump`, `block`, `dodge`, `hit`, `death`, `defeat`, `victory`) and two `Spine`-masked one-shot attack layers (`Attack`, `AttackHeavy`).
- `tools/clipinventory` loads each glTF via `pkg/gltf.LoadFS` to emit meshes, skins, bone counts, triangle counts, and clip durations into `library/packs/cc0-adventurers/README.md`, and exposes `-check` for the `Check` workflow in addition to the tools module's staleness test.
- `internal/gamecli/credits.go` (`appendPackCredits`) also collects `.import.yaml` credits from installed `game.yaml` `packs` entries so `game credits` works immediately after `game library install cc0-adventurers` on templates without an `assets` section (while projects with neither `assets` nor credited packs still return the missing-assets error).
- `templatemeta.Manifest` adds optional `compatiblePacks`, validated with `project.ValidatePackName`, and `action3d`'s `template.yaml` lists `cc0-adventurers`.

## Alternatives considered

- **Downloading and bundling external KayKit binary assets**: rejected to avoid external network/binary bloat inside the Go module zip and to keep every pack file reproducibly generated from pure Go source under CC0-1.0 while preserving the exact 12-clip contract so KayKit models can swap in cleanly.
- **Keeping one-triangle single-joint placeholders**: rejected because single-joint rigs cannot exercise `Spine` bone masks in `animgraph.yaml`, distinct triangle counts in `clipinventory`, or multi-joint locomotion poses.
- **Requiring every template to add a dummy `assets.models` target for `game credits`**: rejected because `game library install cc0-adventurers` into a fresh `action3d` project would otherwise fail `game credits` before the author configures an asset build pipeline.

## Consequences

- `game library install cc0-adventurers` into a new `action3d` project produces a tree where `game check`, `game credits`, `gltf.LoadFS`, and `anim3d.ParseGraph` all succeed out of the box.
- `knight.gltf` and `mage.gltf` are larger than 1-triangle fixtures (~150 KB combined) yet stay well inside the root module zip budget, and `tools/cc0adventurers` guarantees deterministic regeneration.
- `adventurer.animgraph.yaml` sets `model: packs/cc0-adventurers/knight.gltf`, a path from the project root. When `game library install -dir` puts the pack elsewhere, `PlanInstall` rewrites a graph's top-level `model:` that names one of the pack's own files under its home directory (`into`, or `packs/<name>`) to the chosen directory, so `game check` stays clean; every other file is written byte for byte. Resolving `model` relative to the graph file was rejected because it would change the meaning of every existing graph's `model:` field.
