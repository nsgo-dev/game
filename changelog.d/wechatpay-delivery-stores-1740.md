### Added

- `game/pkg/online/storeverify/wechatpay`: SQLite (`wechatpay/sqlitestore`) and Postgres (`wechatpay/pgstore`) delivery stores keep delivered orders across restarts, the Postgres store locks each order so several server processes deliver it once, and `wechatpay/storetest` checks a store of a game's own (#1740).
