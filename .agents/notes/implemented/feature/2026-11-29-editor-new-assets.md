# Agent Note: Editor authored asset creation, placement, and YAML tileset layer attachment

Status: implemented

## Problem

Skeletal rigs (`*.skel.yaml`), 3D GridMaps (`*.gridmap.yaml`), and YAML tilesets (`*.tileset.yaml`) could only be edited once a file already existed on disk, and layers could not be pointed at a YAML tileset file through the tilemap setup UI. Even after project-aware creation helpers were added for rigs and GridMaps, authors and MCP agents had no visible menu items, commands, dialog, file-browser actions, MCP tools, or post-save placement prompt, and atlas-backed tilemaps could not convert to layered YAML tileset grids (#1504).

## Decision

1. **Kernel-enforced project-relative creation (`pkg/editor/new_assets.go`, `rig.go`, `gridmap.go`, `tileset_editor.go`)**:
   - `Editor.NewRigProjectFile`, `Editor.NewGridMapProjectFile`, and `Editor.NewTilesetProjectFile` validate project-relative slash paths with `fs.ValidPath` and canonical extensions (`.skel.yaml`/`.skel.yml`, `.gridmap.yaml`/`.gridmap.yml`, `.tileset.yaml`/`.tileset.yml`), encode canonical YAML, and write through `os.OpenRoot` (`root.MkdirAll` + `root.OpenFile(..., O_WRONLY|O_CREATE|O_EXCL, 0o644)`) before opening anything in the editor. Path traversal, symlink escapes, and accidental overwrites are refused atomically.
   - `NewTilesetProjectFile` accepts either a grid image (auto-inferring `columns` and `tileCount` from PNG/JPEG/GIF dimensions when omitted) or a sprite atlas (auto-populating sorted `frames` from `Resolver` when omitted).
2. **Unified commands, menus, modal dialog, and post-save placement (`commands.go`, `menubar.go`, `main_layout_ui.go`, `files.go`, `new_assets_ui.go`, `gridmap_palette.go`)**:
   - Register `CmdNewRig` (`file.newRig`), `CmdNewGridMap` (`file.newGridMap`), and `CmdNewTileset` (`file.newTileset`) in the command registry, Command Palette, desktop **File > New** submenu, header File menu, and file browser row context menu (pre-filling the clicked directory). All UI strings are localized in `locales/en.yaml` and `locales/zh.yaml`, and all dialog styling uses Spec theme tokens.
   - Add `PlaceGridMap` / `PlaceOpenGridMap` alongside `PlaceRig` / `PlaceOpenRig`, add **Place in Scene** to `GridMapPaletteView`, and show a Spec success toast offering **Place in scene** (which dismisses itself on placement) right after a new rig or GridMap is saved while unplaced in the open scene.
3. **Tilemap setup UI for YAML tileset layers and one-step conversion (`tilemap_setup.go`, `tilemap_setup_ui.go`)**:
   - `AddLayerLayeredTilemap` creates a layered inline grid naming a `*.tileset.yaml` file (raising a version 1 scene to version 2, restored on Undo).
   - `SetLayerTilemapTilesetFile` switches `tilesetFile` on a layered grid or converts an atlas-backed single grid into a layered grid naming `tilesetFile`, preserving every painted tile (matching atlas frame names when the tileset uses the same atlas, otherwise preserving 1-based GIDs within `doc.Count()`) as one undoable step.
   - `layerTilemapSection` exposes **Atlas** vs **Tileset File** source selection when adding a tilemap (defaulting to **Atlas** when atlases exist so existing workflows stay unchanged) and a **Use Tileset File** conversion control on single-grid tilemaps.
4. **Editor MCP tools (`pkg/editor/editormcp/new_assets.go`, `tools.go`, `privacy.go`)**:
   - Expose `rig_create`, `gridmap_create`, and `tileset_create` (`ActionCreate`, checking `PermissionActionCreate` on the target path and also `PermissionActionEdit` on the open scene when `place: true`), documented in `docs/en/mcp.md` and `docs/zh/mcp.md`.

## Alternatives considered

- **Opening an unsaved in-memory asset from `File > New` and deferring file creation until Save**: Rejected because scene references (`components.skeletal.rig`, `gridMap`, `tilesetFile`) require a project-relative path before placement or layer attachment, and creating the canonical file up front lets authors place or attach it immediately.
- **Keeping `SetLayerTilemapTileset` overloaded for both atlas names and `.tileset.yaml` paths**: Rejected because atlas names and project file paths have different validation rules and produce different tilemap representations (`tileset` + `data` vs `tilesetFile` + `tileLayers`); separate `AddLayerLayeredTilemap` and `SetLayerTilemapTilesetFile` keep the API explicit and backwards-compatible.
- **Removing `toolbar-new` from the top level of the header File menu into a nested submenu**: Rejected because existing workflows and tests open `toolbar-file` and press `toolbar-new` directly, and listing `New Scene…`, `New Rig…`, `New GridMap…`, and `New Tileset…` together at the top of the header File menu (while grouping the three asset commands under desktop **File > New**) keeps single-click creation fast.

## Consequences

- Authors and agents can start, edit, save, and attach skeletal rigs, 3D GridMaps, and YAML tilesets end-to-end without hand-writing YAML or calling Go helpers.
- Existing atlas-backed tilemaps can migrate to YAML tilesets with collision/terrain/animation rules in one undoable step without losing painted tiles.
- Every new file creation path shares `os.OpenRoot` + `fs.ValidPath` + `O_EXCL` enforcement, preventing traversal or overwrite bugs across UI and MCP entry points.
