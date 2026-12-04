# Agent Note: Merge template with chains, generators, orders and a board saved after every move

Status: implemented

## Problem

`pkg/mergegame` held the merge chains, generators, orders and board rules (see `2026-11-29-mergegame-format.md`), but no project put them together into a game: a board view with drag and drop, energy and generator charges shown as live timers, an order bar, a level curve that opens the board, and a save that survives the app closing at any moment, including mid-drag (#1527).

## Decision

The `template/merge2d` module is Market Garden. Its rules come entirely from `pkg/mergegame`; the template adds the view, the input, the level curve and the save.

- **Data**: `data/chains.yaml`, `data/generators.yaml` and `data/orders.yaml` are the package's formats, three product chains of eight tiers plus two generator chains of two tiers (basket and hamper, mill and bakery). Generators are ordinary chain items, so a second basket merges into a hamper. The board size, the energy meter, the starting items and the level curve are `data/levels.yaml`, a template-local strict format (`ParseLevels`, `EncodeLevels`) like match3's `economy.yaml`: each level names its total XP, the rectangles it opens, and the energy and items it gives. `loadGameData` checks all four against each other at startup and `TestDataFilesAreCanonical` keeps each in its encoder's form.
- **Reward items go on the cells the level opens**: `Levels.Validate` refuses a level with more items than opened cells, so a level-up never needs a free cell elsewhere and never loses a reward on a full board.
- **Charges follow their generator**: the game keeps one `idle.Meter` per generator cell. `garden.move` carries the meter on a move, swaps meters on a swap and drops both on a merge; `reconcileCharges` then gives any generator without a meter a full one and drops meters on cells without a generator. The same reconcile repairs a save after the data changes.
- **A drag never touches the board until it drops**: pointer input is `core.View.OnTouch` only (the desktops report the primary mouse button as finger 0), the held item is drawn under the finger, and `Board.Move` runs on release. `game.Loop.OnLeave` drops any drag or cursor hold and saves, so closing mid-drag restores the item on its cell; every move, tap, sale and delivery saves immediately.
- **The save is one `save.Store` slot** holding the board as `mergegame.EncodeBoard` YAML text, the charge meters by cell (sorted row-major), the energy `MeterState`, the drop stream's `random.State`, XP, coins and the order bar. Level is derived from XP; on restore the regions of reached levels are opened again.
- **The order bar** cycles through `Orders.Offered(level)` in file order from a saved cursor, skipping orders already shown, so the same play gives the same orders.
- **New games use a fixed seed** (`newGameSeed`), so the tests and two new games drop the same items for the same taps.
- The game pins the `game` pseudo-version of main that holds `mergegame`'s Fill fix; that version writes `game.yaml` version 2, so this template's project file is version 2 where the older templates still carry version 1 against their older pins.

## Alternatives considered

### Put the level curve in `pkg/mergegame`

A curve with region unlocks would serve other merge games, but its shape (rectangles, rewards on opened cells, energy grants) is a design choice of this game. Kept template-local until a second game wants the same thing.

### Start board as a `mergegame` board-state file

`data/board.yaml` in the board format would reuse a parser, but the locked cells would repeat the level curve's regions and could disagree with them. The start items live in `data/levels.yaml`, and the locks are derived from the curve.

### Mouse through `OnMouseDown`/`OnMouseUp`

The desktops report the primary button both as mouse events and as finger 0 of `OnTouch`; handling both would double every click. Touch events alone cover touchscreens, the mouse and the web.

## Consequences

The repository has a complete merge game to copy or initialize as `github.com/nsgo-dev/game/template/merge2d`. Items and generators are procedural shapes with no sound, so a production game supplies art and audio. A hold area, liveops hooks, rewarded ads for energy and cloud save remain for later parts of #1527. Verification: `go tool nsgo test ./template/merge2d/template` plays merges, orders, energy run-out and refill across a simulated absence, a generator recharge, level-ups, the sell and undo, and a mid-drag close by touch, the mouse, the keyboard and a controller.
