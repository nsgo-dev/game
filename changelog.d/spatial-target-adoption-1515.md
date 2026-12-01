### Changed

- `examples/starburst` and `template/rts2d` find their nearest targets with `spatial.Hash.Nearest` instead of scanning every entity; Starburst shares the index with its bullet queries (#1515).
