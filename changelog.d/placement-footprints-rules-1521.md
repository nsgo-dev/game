### Added

- `game/placement`: versioned YAML footprint documents (`Parse`, `Encode`, `Validate`) with an `x`/`.` cell mask, a pivot, allowed rotations, and `requires`, `forbids` and `adjacent` tag rules on square or axial hex lattices; `Grid[ID]` over a game's `Terrain` (or the in-memory `Area`) with `CanPlace` and `CanMove` returning every refused cell and reason for a red or green preview, `Place`, `Move`, `Remove`, `At`, `Get`, `Cells` and `All`; `PlanPlace`, `PlanMove` and `PlanRemove` returning a `Change` that `game/undo` histories apply and revert; and placed objects saved as a deterministic YAML layout (`Grid.Layout`, `Grid.Load`, `EncodeLayout`, `ParseLayout`) (#1521).

### Changed

- `game/placement`: `New`, `Footprint{ID, Cells}`, `Rotate`, `Failure` and `Grid[T].CanPlace(Footprint, Cell) []Failure` are replaced. Declare footprints in a YAML document and build the grid with `placement.NewGrid[ID](doc, terrain)`; place by footprint name with `grid.Place(id, name, cell, rotation)`, read `grid.CanPlace(name, cell, rotation).Problems` instead of the failures, remove by ID with `grid.Remove(id)`, and turn cells with `placement.Square.Rotate` (#1521).
