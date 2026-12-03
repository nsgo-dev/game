### Added

- `game new` templates and `game merge -setup` add a commented Git LFS block to `.gitattributes` for large media and unmergeable source art, with `lockable` on layered art, 3D authoring files and long audio (#1537).
- `game new -lfs` enables that Git LFS block in the new project's `.gitattributes`, so its media and source art are tracked from the first commit, and adds `lfs: true` to the generated CI workflow's checkout steps so CI checks, tests and releases the media rather than its pointers (#1537).
- `game index` records a Git LFS pointer's `oid` as its file's `sha256`, so the index is byte-identical with and without fetched content, and `game check` still finds images moved across a checkout without LFS content (#1537).
- `game assets` and `game check` report an unfetched Git LFS pointer for images, audio, fonts and models, and for the buffers and images a model names, as `Git LFS pointer, content not fetched` with the `git lfs pull` fix instead of a decode error (#1537).
- The new `pkg/lfs` package parses strict Git LFS pointers and returns the unfetched-content error, shared by `game index` and the runtime loaders (`gltf`, `scenemodel`) (#1537).
- The editor Changes panel lists `git lfs locks`, marks a changed file locked by another artist, and offers Lock and Unlock on files `.gitattributes` marks `lockable`; it asks the LFS server only when a changed file is lockable (#1537).

### Changed

- `tooling/refs` no longer exports the Git LFS pointer parser: `ParseLFSPointer`, `LFSPointer` and `ContentSHA256` moved to the new `pkg/lfs` package as `ParsePointer`, `Pointer` and `ContentSHA256`, which the project index and the runtime loaders share (#1537).
