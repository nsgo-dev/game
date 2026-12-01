### Fixed

- `game/spatial/index`: fixed `clampInt64` overflow and infinite-loop risk at `2^63`, `Quadtree.QueryCircle` skipping out-of-world root items and zero-radius circles, `Quadtree.subdivide` handling of non-finite world bounds, `Hash.Query`/`QueryCircle` zero-radius and huge-span queries, and `Hash.Nearest` ring search across large float64 coordinates (#2733).

### Removed

- `game/spatial`: removed the incomplete `IndexHash` / `NewIndexHash` wrapper (use `game/pkg/spatial/index` directly for core-free float64 indices or `spatial.Hash` for `core.Bounds`) (#2733).
