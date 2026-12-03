# Agent Note: Ephemeral party service over realtime sockets, bus routing, and matchmaking

Status: implemented

## Problem

[Social party lifecycle](../../implemented/feature/2026-11-28-social-party-lifecycle.md) introduced only a synchronous, single-process `social.Parties` struct without realtime WebSocket transport, closed-party join requests, friend invitations, block checks, disconnect grace handover, rate-limited party data relay, `gameserver.Matchmaker` integration, or cross-replica routing. Meanwhile, [realtime socket envelope and inbox](../../implemented/feature/2026-12-02-realtime-socket-envelope-and-inbox.md) and [social friends SQL service](../../implemented/architecture/2026-12-02-social-friends-sql-and-service-1677.md) landed the WebSocket transport, `Bus`, and friend/block graph that parties build on (#1688).

## Decision

Keep the existing synchronous `social.Parties` core intact (now mutex-guarded with `Get`, `RequestJoin`, `Accept`, `Kick`, `Promote`, `Close`, `SetOpen`, `SetLabel`) and add `social.PartyService` (`NewPartyService`) wired into `pkg/online/realtime` and `pkg/online/gameserver`:

### Ephemeral ownership and cross-replica `realtime.Bus` routing

- Party state lives in memory only on the replica where `Create` ran, encoded in the party ID (`p_<nodeID>_<seq>`). Any operation arriving on another replica inspects the owning `nodeID` and tunnels a `party_rpc` request/reply pair over `realtime.Bus` (`BusEvent.Payload`), preserving sentinel errors (`ErrPartyFull`, `ErrPartyClosed`, `ErrPartyPermission`, `ErrBlocked`, `ErrRateLimited`, `ErrPartyPending`, etc.) across processes.
- `DeliverMatch` and `ExpireTicket` look up `byTicket[ticketID]` locally first and, when `PartyID` is omitted on another replica, broadcast across `realtime.Bus` so whichever replica owns the ticket clears `Pending` and pushes `CodePartyMatchFound` to all members.
- `realtime.Service` stays decoupled from `social`: it gains generic `RegisterHandler(msgType, MessageHandler)`, `AddStatusListener(func(StatusEvent))`, `Bus()`, `NodeID()`, `AckBody.Data`, `BusEvent.Payload`, `TypeParty`, and reserved negative notification codes `CodePartyInvite = -7` through `CodePartyData = -13`. `realtime/client.Client` adds `Request(ctx, msgType, body)` and `Send(msgType, body)` for request/response correlation over the existing envelope `ID`.

### Authorization, disconnect grace handover, and matchmaking ticket safety

- Open parties admit callers directly (`PartyJoined`); closed parties record pending requests (`PartyRequested`) and notify the leader (`CodePartyJoinRequest`) unless the caller holds a valid, unexpired invite (`InviteTTL`). Only the leader may approve join requests (`Accept(ctx, id, leader, requester)`), `Kick`, `Promote`, `SetOpen`, `SetLabel`, `Queue`, `CancelQueue`, or `CloseParty`; an invitee calling `Accept(ctx, id, invitee, invitee)` checks only the invite map, never the join-request list.
- When `PartyOptions.Friends` (`PartyFriendChecker`, satisfied directly by `*social.Service` via `Blocked` and `AreFriends`) is set, joins, accepts, and invites refuse blocked pairs (`ErrBlocked`), and `RequireFriendToInvite` restricts invites to mutual friends.
- Disconnect tracking subscribes to `Realtime.AddStatusListener` (and exposes `HandleDisconnect` / `HandleReconnect` / `SweepDisconnected` for deterministic tests). Only online-to-offline transitions across all devices of an account arm a `LeaderGracePeriod` timer (default `15s`); reconnecting cancels the timer, while expiry removes the member, passes leadership deterministically to `Members[0]` (the oldest remaining member) if they were leader, and cancels any pending matchmaking ticket.
- `Queue` validates leadership, refuses duplicate queues with `ErrPartyPending`, builds one `gameserver.Ticket` with all members and `QueueProperties` (`Rating`, `Deadline`, `Strings`, `Numbers`, `Query`, `MinCount`, `MaxCount`, `CountMultiple`), and rolls back `Pending` if `PartyMatchmaker.Enqueue` fails or if a concurrent membership change occurs. Every membership change (`Join`, `Accept`, `Leave`, `Kick`, `CloseParty`, disconnect expiry) clears `Pending` and calls `PartyMatchmaker.Cancel(ticketID)` outside the mutex.
- `DeliverMatch` verifies `Pending && TicketID == match.TicketID`, clears `Pending` while keeping all members in the party for subsequent matches, and notifies every member with the shared `Matchup` and only that member's own `gameserver.SignedReservation`.
- `Create` refuses with `ErrPartyFull` when the replica already holds `100_000` parties or when the leader already belongs to `MaxPartiesPerAccount` (default `DefaultMaxPartiesPerAccount = 8`) of that replica's parties, counted from `memberParties`. Without the per-account cap a single authenticated socket could loop `create` envelopes, fill the replica-wide table and lock every other player out of `Create` until each of its parties expired through `LeaderGracePeriod`. The cap still lets one account lead or join several parties at once, which earlier behavior allowed and `docs/en/social.md` never ruled out, and it bounds only `Create`: `Join` and `Accept` add members to existing parties and cannot grow the table.
- `Close` sets a `rpcClosed` flag under `pendingMu` before it drains `pendingRPC`, and `callRemote` checks that flag under the same mutex. Reading `closed` there, which `Close` writes under `mu`, was a data race and could register a pending RPC after the drain.
- `SendData` caps payloads at `MaxPartyDataBytes` (`2048` bytes, safely below PostgreSQL's `7900`-byte `NOTIFY` cap) and enforces a per-`(partyID, sender)` rolling-window rate limit (`DataRateLimit`), relaying `CodePartyData` to all other members.

## Alternatives considered

- **Persist parties in SQL (`socialstore`) and query Postgres on every party action**: avoids `Bus` RPC routing across replicas. Rejected because party state is explicitly ephemeral (`#1688`), bound to live WebSocket sessions, and should disappear when all members disconnect or a replica restarts without leaving stale database rows.
- **Let `pkg/online/realtime` import `pkg/online/social`**: simpler direct calls from `readLoop`. Rejected because `realtime` already keeps `FriendLister` decoupled from `social` and `gameserver`; keeping `RegisterHandler` and `AddStatusListener` on `realtime.Service` preserves clean one-way dependencies (`social` -> `realtime`, `gameserver`).
- **Limit each account to one party at a time**: the common rule in party systems, and it would also close the `create` flood. Rejected for now because it changes `Join`/`Accept` semantics that existing callers may rely on; a per-account `Create` cap closes the flood without that change.
- **Keep disconnected leaders in `Party.Members` when handing over leadership**: avoids removing a briefly dropped player after grace expiry. Rejected because once `LeaderGracePeriod` expires, leaving an unreachable member in `Members` would include a dead player in the next `Ticket.Party` and consume a `MaxSize` seat until manually kicked; treating grace expiry as a timeout leave handles solo disbandment, leadership transfer, and ticket cancellation uniformly.

## Consequences

- **Benefits**: games gain an end-to-end realtime party lifecycle (`PartyService` + `"party"` WebSocket envelope + `realtime/client.Request` + `gameserver.Matchmaker`/`SignedReservation` delivery) that works identically in-process and across multiple backend replicas over `realtime.Bus`.
- **Costs**: because party state lives in owner-node memory, if the replica owning a party crashes permanently, remote replicas calling `Get`/`Join`/`Leave` time out after `RPCTimeout` (`ErrPartyUnavailable`) and players start a fresh party on a healthy replica.
- **Verification**: `GOFLAGS=-race go tool nsgo test ./pkg/online/social ./pkg/online/realtime ./pkg/online/realtime/client`, `go tool nsgo check` on all touched packages (including `-target web` for `realtime/client`), `go tool nsgo test ./internal/repocheck`, `go -C tools run ./changelog check`, and `bun run verify-notes`.
