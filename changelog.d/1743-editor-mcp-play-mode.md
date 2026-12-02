### Added

- Editor MCP live Play mode tools (`play_start`, `play_stop`, `play_step`, `play_input`, `play_state`, `play_frame`, and `output_read`) in `pkg/editor/editormcp` backed by an in-process `mcp.Bridge` per Play session, with staged-edit refusal on `play_start`/`play_stop`, `Editor.PlayInputSource` priority over agent input, Play-mode `"agent playing"` task dot status, `viewport_overlays` support in `play_frame`, and cursor-filtered Output panel reads with panic reports (#1743).
