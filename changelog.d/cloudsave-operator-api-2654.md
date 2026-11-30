### Added

- `game/pkg/online/cloudsave`: operator routes on the admin listener of `cloudsaved` (`Service.AdminRoutes`) to read store statistics, list an account's slots (deleted ones included) and versions, download a version's payload behind a separate `cloudsave.read.payload` permission, restore a kept version conditionally on the slot's current copy, and purge a slot or every slot of an account (`cloudsave.purge`). Every write and every payload download is audited, a restore with the slot's hashes before and after, and the routes are in the OpenAPI description (#2654).
- `game/pkg/online/cloudsave`: `Store.PurgeAccount` and `Store.Stats` (accounts, live slots, kept bytes) on the memory, SQLite and Postgres stores, with `Service.PurgeAccount` and `Service.Stats`, checked by `storetest.Run` (#2654).

### Changed

- `game/pkg/online/cloudsave`: a `Store` of your own must now implement `PurgeAccount` and `Stats` (#2654).
- `game/pkg/online/cloudsave/sqlstore`: `Stats` is an alias of `cloudsave.Stats` and also counts accounts (#2654).
