### Added

- `pkg/modding`: version 2 `mod.yaml` takes `target: game | editor`, `ManagerOptions.Target` refuses mods for the other host with `ErrWrongTarget`, and `Manager.Run` calls a mod's callback with fault isolation (#1288).
- `pkg/editor/scriptplugin`: editor plugins written as sandboxed TSX scripts under a project's `editor/plugins/`, registered as ordinary editor plugins, with an `"editor"` module for panels, commands, context actions and undoable scene reads and edits gated by the `editor.panel`, `editor.command`, `editor.contextAction`, `scene.read` and `scene.edit` capabilities; a script that throws turns only its plugin off and `Host.Reload` swaps in a new version (#1288).
- `pkg/editor`: `Editor.ReplacePlugin` swaps a registered plugin's contributions in place, and `Editor.SuspendPlugin` turns a plugin off for the session after a fault without editing `game.yaml` (#1288).
