### Added

- `pkg/online/social`: persistent `Store` backends (`MemoryStore`, `sqlstore`, `sqlitestore`, `pgstore`, and `storetest`), configured `Service` with versioned YAML `Config` (`maxFriends`, `maxPendingInvites`, `inviteRateLimit`), deterministic friend codes, `ImportFriends` via `accounts.Store.AccountByIdentity`, `Notifier` lifecycle hooks, and authenticated `/v1/friends` HTTP routes (#1677).
- `pkg/online/backend`: `Backend.MountSocial` mounts a social HTTP handler directly at `/v1/friends` (#1677).
- `pkg/online/leaderboard/selfhost`: `FriendGraph`, `Options.Friends`, `Service.FriendsOf`, `GET /v1/boards/{board}/friends`, and server-side mode on `POST /v1/boards/{board}/friends` reading friends from the server-side graph instead of the client request body (#1677).
