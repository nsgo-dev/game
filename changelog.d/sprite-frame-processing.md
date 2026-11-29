### Added

- `game sprite frames` turns a directory of PNG frames or an animated GIF into an atlas and a looping `.animation.yaml` clip, with chroma key and despill (`-key`, `-tolerance`, `-softness`, `-despill`), loop seam selection that drops a duplicate end frame (`-seam`), a shared bottom-center or center anchor written as each frame's pivot (`-anchor`) and nearest-neighbor scaling (`-width`, `-height`); `pkg/tooling/spriteframes` holds the same steps as pure functions (`ChromaKey`, `LoopSeam`, `Anchor`, `ResizeNearest`) (#1941).
