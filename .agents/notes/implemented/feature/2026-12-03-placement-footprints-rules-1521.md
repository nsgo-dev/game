# Agent Note: Placement footprints, tag rules, undoable changes and saved layouts

Status: implemented

## Problem

City builders, farming sims, base building, tower defense with large towers and RTS all place objects that cover several cells, turn, and may go only on some terrain. The templates do it by hand: towerdefense2d checks one cell for a buildable flag, rts2d checks a square size against build pads at load time, and `world3d.GridMap` has one mesh per cell and no notion of a multi-cell object. The first `pkg/placement` was a square-only occupancy map keyed by a `Footprint{ID, Cells}` the caller built in Go, with failures as free-form strings, no terrain rules, no undo and no saved form (#1521).

## Decision

`pkg/placement` owns the data model of grid building and nothing that draws:

- **Footprint documents** (`Parse`, `Encode`, `Validate`, format ID `placement`): `version: 1`, a `lattice` (`square` or `hex`) and a list of named footprints, each with a `mask` of equal-length rows, a `pivot`, strictly increasing `rotations` (empty means only 0) and the tag lists `requires`, `forbids` and `adjacent`. Validation compiles each footprint into its covered cells and the ring of cells around it at every rotation, so a check never rotates at run time.
- **Mask characters are `x` and `.`**: `#` is the natural choice for a covered cell but starts a YAML comment, so an unquoted `- ##` row reads as null. `#` in a quoted row is refused with a fix naming `x`.
- **Two lattices**: `Square` covers orthogonal and isometric tilemaps and `world3d.GridMap` X/Z cells, because an isometric map indexes cells by column and row exactly as an orthogonal one does; only its projection differs. `Hex` is axial (q in `X`, r in `Y`) because rotation and neighbors are closed-form in axial coordinates and not in offset ones. Rotation is clockwise with rows growing downward: square `(x, y) -> (-y, x)`, hex `(q, r) -> (-r, q + r)`.
- **Terrain is an interface** (`Contains`, `HasTag`) the game implements, with `Area` as the in-memory one. Tags may come from tile flags, typed tile custom data (#1374) or game state such as built roads, and the package imports neither `tilemap` nor `world3d`.
- **`Grid[ID cmp.Ordered]`**: the ordered constraint gives saved layouts a total order by ID with no extra sort key. `CanPlace` and `CanMove` return a `Result` with the covered cells in row order and every `Problem` (per-cell `Outside`, `Occupied`, `MissingTag`, `ForbiddenTag`, then whole-object `NotAdjacent`, `RotationNotAllowed`, `UnknownFootprint`, `UnknownObject`), never only the first, because a preview colors each cell. `Result.Blocked` covers only per-cell reasons.
- **Undo without an import**: `Change[ID]` holds the ID and the placement before and after, and its `Apply`/`Revert` match `undo.Move[*Grid[ID]]`. `PlanPlace`, `PlanMove` and `PlanRemove` validate and return the change unapplied, because `undo.History.Do` applies the move itself; `Place`, `Move` and `Remove` are plan-then-apply for games without a history.
- **Layouts** (`ParseLayout`, `EncodeLayout`, `ValidateLayout`, format ID `placement#layout`): `version: 1` and `objects` in strictly increasing order of ID, each with `id`, `footprint`, `at` and `rotation` (omitted when 0); an empty grid writes `objects: []`. `Grid.Load` places every object into a scratch grid and swaps only when all succeed, and names the refused object in a `*loaderr.Error`.

## Alternatives considered

- **Keep each template's one-cell checks**: no shared package to learn. It cannot express rotated multi-cell buildings, and every genre would reimplement the same rules.
- **Build on `tilemap` or `world3d` directly**: tags and bounds would come for free from the map. It would tie board games and custom grids to a tilemap, and tie the package to experimental 3D code; the `Terrain` interface keeps both adapters outside.
- **Hex in offset coordinates, matching tilemap's (col, row)**: callers would not convert. Rotation and neighbors in offset coordinates depend on the stagger axis and parity of every row, so footprints would not rotate as rigid shapes; axial coordinates are converted once at the edge.
- **Mask as a list of `{x, y}` cells**: one form for both lattices and no character rules. It is unreadable for review compared with rows of a picture, which is what an author edits.
- **Order saved objects by placement order or by cell**: works for any comparable ID. Placement order depends on history, and cell order needs tie-breaking rules; ordering by an ordered ID is simple and total.
- **Mutating `Place` that also returns the change for the history**: one call instead of two. The history would apply the change a second time; planning without applying keeps `undo.History` the only thing that applies recorded changes.

## Consequences

- Games get previews, undo and saves from one package, and the format is checked by `formattest` with fixtures in `pkg/placement/testdata` and entries on both formats pages.
- The old API (`New`, `Footprint{ID, Cells}`, `Rotate`, `Failure`) is gone; the package is experimental and had no importers, and `changelog.d/placement-footprints-rules-1521.md` says how to update.
- Not done yet, and tracked on #1521: a `Ghost` helper that snaps a world-space pointer to a cell and runs drag-then-confirm for touch, `Terrain` adapters for tilemap flags and custom data and for `world3d.GridMap`, conversion between tilemap hex offset coordinates and axial cells, and moving towerdefense2d and rts2d onto the package.
- Verification: `go tool nsgo test ./pkg/placement/...` covers rotated L-shaped masks, hex rotation and adjacency, an isometric tilemap's pointer cell, every problem kind, moves over the object's own cells, an undo history replayed both ways, layout round trips and all-or-nothing loads.
