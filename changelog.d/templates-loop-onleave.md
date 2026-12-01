### Changed

- `template/rhythm`, `template/shmup2d`, `template/visualnovel`, and `template/idle`: replaced hand-written lifecycle/quit hooks with `game.Loop.OnLeave`, restoring focus-loss pause in `rhythm` and focus-loss saving in `visualnovel` and `idle` (#1703).
