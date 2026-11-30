### Fixed

- `SaveAsync` and `LoadAsync` keep `core.Storage` operations and callbacks on the owning scope, avoiding reactive graph panics (#1733).
