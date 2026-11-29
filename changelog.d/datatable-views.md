### Added

- `pkg/datatable`: `Table.View` returns an immutable `View` whose `Rows` shares the table's slice without copying and whose `Version` is the load that produced those rows; a reload leaves an existing view unchanged, so a server match can pin one for its lifetime (part of #1700).

### Fixed

- `pkg/datatable`: a reload now increments `Version` before releasing the table's lock, so a reader can no longer see the new rows together with the previous version (part of #1700).
