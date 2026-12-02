# Social

`online/social` holds the in-memory cores of a game service's social features, `online/realtime` serves the authenticated realtime WebSocket, online status fan-out, and persistent notification inbox, and `online/realtime/client` connects NSGo games to it on native targets and the web.

## Parties

`social.Parties` manages open parties, member limits, deterministic leader handover and pending queue state before matchmaking. A party created with a size below 1 holds 4 players; when the leader leaves, the member who joined earliest leads, and the last member to leave disbands the party. Any member joining or leaving clears the pending queue state, so the leader queues again with the new members.

## Friends and blocks

`social.Graph` keeps friend invitations, friendships and blocks between accounts. `AddFriend(a, b)` invites `b`, or makes the two friends when `b` has already invited `a`; adding a friend or invitee again changes nothing. A block in either direction refuses it with `ErrBlocked`, and `MaxFriends` (on either side when accepting) or `MaxPendingInvites` with `ErrLimit`. `RemoveFriend` cancels, declines or ends a friendship on both sides. `Block(a, b)` records that `a` blocks `b` and removes any friendship or invitation between them; only `Unblock(a, b)` by the blocker lifts it, and `Blocked` reports a block in either direction. `Friends(a, state)` lists `a`'s relations in one state, or all of them, sorted.

## Groups

`social.Groups` holds groups with owner, admin, member, requested and banned roles. An open group admits an account that joins as a member, a closed one records it as requested, and joining again keeps an account's role. `MaxMembers` caps the owners, admins and members, not the requests. Only an owner or admin may `Promote`, and only a member to admin; the owner cannot leave its own group, a banned account cannot leave to lift its ban, and `Search` finds groups by a case-insensitive name prefix.

## Chat

`social.Chat` keeps channel members and messages. `ChannelID` names a room, group or direct channel, sorting a direct channel's two accounts so both sides name the same channel. `BeforeSend` may rewrite or refuse a message before it is stored, as a moderation filter, `MaxBytes` caps a message's content, a group channel takes messages only from accounts that joined it and a DM channel only from its two accounts, `Blocks` refuses a DM when either account blocks the other, and `Sweep` drops messages older than `Retention`. A sender may `Edit` or `Delete` its own message; a deleted message keeps its place in `History` and `HistoryBefore`, which page backwards from a message ID.

## Realtime notifications

`online/realtime.Service` serves one authenticated WebSocket per `(account, device)` at `GET /v1/socket` alongside the HTTP persistent notification inbox (`GET /v1/notifications` with cursor pagination and `DELETE /v1/notifications/{id}`). Mount it into the combined backend with `backend.Backend.MountRealtime(svc.Handler())` (or under a custom prefix with `Mount`).

### Socket handshake and envelope

Clients authenticate during the opening handshake with an account token verified by `Config.Verify`:

- Native clients send `Authorization: Bearer <token>` and negotiate subprotocol `nsgo-realtime.v1`.
- Browser (`js/wasm`) clients cannot attach custom HTTP headers to `WebSocket`; they pass the token via `Sec-WebSocket-Protocol` using `realtime.EncodeAuthSubprotocol(token)` alongside `nsgo-realtime.v1`, and the server replies with only `nsgo-realtime.v1`.
- An optional `device` query parameter (`?device=<id>`) or `X-Device-ID` header binds one socket per `(account, device)`. Duplicate sessions on the same `(account, device)` either replace the older socket with close code `4000` (`DuplicateReplaceOld`, the default) or reject the new handshake with HTTP `409 Conflict` (`DuplicateRejectNew`).

All messages travel as UTF-8 JSON text frames carrying a strict versioned envelope `{v, type, id, body}` (`v: 1`):

- Server to client: `welcome`, `notification`, `status`, `ack`, `error`.
- Client to server: `follow`, `unfollow`, `status`, `ping`.

### Online status and auto-follow

Clients send `follow` and `unfollow` envelopes (subject to `Config.MaxFollow`, default 200) and update their own short status text up to 128 bytes (`MaxStatusBytes`) with `status`. An account stays online while at least one device socket is active; transitions and status updates fan out to all followers on the local process and across replicas. Setting `Config.Friends` (a `FriendLister`, which adapts `social.Graph` or a database friend store) automatically follows an account's friends when its socket connects and immediately pushes their current online status.

### Persistent notification inbox and SQL stores

Server code sends notifications with `Service.Notify(ctx, realtime.Notification{To, Code, Subject, Content, Sender, Persistent})`:

- Codes below `0` are reserved for built-in events (`CodeFriendRequest = -1`, `CodeFriendAccepted = -2`, `CodeGroupJoinRequest = -3`, `CodeGroupJoinAccepted = -4`, `CodeTournamentRoundEnd = -5`, `CodeReward = -6`). Game-defined notifications use codes `>= 0`.
- When `Persistent` is true, the notification is saved in `Config.Store` before live delivery so offline recipients can retrieve it later with cursor pagination (`GET /v1/notifications?cursor=&limit=`) and delete it (`DELETE /v1/notifications/{id}`, recipient-only).
- When `Persistent` is false, the notification is pushed only to currently connected sessions and dropped if the recipient is offline.

`MemoryStore` keeps persistent notifications in memory; `online/realtime/sqlitestore` (SQLite via `modernc.org/sqlite`) and `online/realtime/pgstore` (PostgreSQL via `pgx/v5`) share the schema and queries in `online/realtime/sqlstore` and pass the contract suite in `online/realtime/storetest`.

### Cross-process bus

Across multiple backend replicas, `Service` distributes live notifications, online status transitions, and duplicate-session kicks through `realtime.Bus`. `MemoryBus` runs in-process by default; `pgstore.OpenBus(ctx, dsn, channel)` uses PostgreSQL `LISTEN/NOTIFY` with `pgx/v5` and no extra dependencies. Persistent notifications whose JSON exceeds `MaxBusPayloadBytes` are sent across the bus as compact ID references and loaded from the shared SQL store by receiving replicas.

### Game client

`online/realtime/client` connects NSGo games to `realtime.Service` on native targets and in the browser (`GOOS=js GOARCH=wasm`). Call `client.New` and `Start(ctx)` to maintain the socket with exponential reconnect backoff; inside the game loop's `Update`, call `Poll()` or `Drain(fn)` without blocking to consume `EventConnected`, `EventDisconnected`, `EventNotification`, `EventStatus`, and `EventError`. `Follow`, `Unfollow`, and `SetStatus` automatically replay after reconnects, and `ListNotifications` / `DeleteNotification` access the HTTP inbox.
