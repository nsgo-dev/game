# Agent Note: Asset read contact sheets

Status: implemented

## Problem

The editor's MCP server showed an agent the viewport (`viewport_image`) and, through the play bridge, the running game (`game_screenshot`), but no tool showed it a project image. To compare candidates or check new art against existing art, an agent had to make one call per image, if it could see them at all, and keep the labels straight itself (#1944).

## Decision

`asset_read` in `pkg/editor/editormcp/assets.go` is a `read` tool that takes 1 to 12 paths from the project root and an optional `maxEdge` from 128 to 1024 (default 512), and returns one PNG contact sheet as native MCP image content.

- Layout: row-major square cells in a grid of `ceil(sqrt(n))` columns, the cell size chosen so that neither side of the sheet exceeds `maxEdge`. Each cell has a dark frame, a label (`<number> <file name>`, cut to the characters that fit) drawn with `basicfont.Face7x13` from `golang.org/x/image`, which the module already requires, and the image on a neutral gray matte, so transparent pixels and cutout edges stand out. Images are scaled down with Catmull-Rom to fit and never scaled up; an image that already fits is copied pixel for pixel.
- Snapshot: each file is read once, bounded to 32 MiB, and its SHA-256 and pixels both come from that one buffer, so the hash in the result always describes the pixels shown. `image.DecodeConfig` runs before decoding, so a small file declaring a huge image is refused before it allocates.
- Paths go through `cleanProjectPath` (no absolute paths, nothing outside the project), and a path whose resolved form differs from the joined form under the symlink-free `projectRoot` is refused as going through a symlink, as `verifyAssetGenReadPath` refuses symlinks for generated assets.
- Privacy: `checkPrivacyPre` refuses the call while Art and audio files are switched off and runs `checkPathPrivacy` on every path, which refuses credentials and the editor's private state under any switch. `checkPrivacyPost` gates `asset_read`'s PNG on Art and audio rather than Viewport images, since the image is the project's art, not a picture of the viewport.
- The structured result lists each cell's `label`, `path`, source `sha256`, `width` and `height`, and the sheet's `width` and `height`. Unchanged files give byte-identical sheets.

## Alternatives considered

- One image per call: rejected, because comparing candidates would then depend on the agent's own bookkeeping across calls, which is what the tool exists to remove.
- Rendering through `viewport_image`: rejected, because it needs a scene that shows the images and cannot read arbitrary project files.
- Gating the sheet on the Viewport images switch like every other PNG result: rejected, because a person who allows viewport pictures but not their art files would then send the art anyway, and one who allows art but not viewport pictures could not use the tool.
- A fixed two-column layout: rejected, because twelve items would make the sheet three times taller than `maxEdge`.

## Consequences

- Candidate IDs from Generated Assets (`request` plus letters), the brief's preview backdrops, `path#frame` atlas frames and sound previews as mono 16 kHz WAV, all in #1944's proposal, are not implemented: the tool reads project files only, on the gray matte, and the server's `Result` carries only PNG media. They remain open on #1944.
- Only PNG, JPEG and GIF decode; other formats are refused with an error that names the supported ones.
- At `maxEdge` 128 with twelve items, cells are 32 pixels and labels show about four characters; the structured result carries the full labels.
