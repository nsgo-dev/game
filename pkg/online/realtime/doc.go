// Package realtime is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package realtime provides an authenticated realtime WebSocket service,
// online status fan-out, and a persistent notification inbox for online game
// backends.
//
// Each signed-in client opens one WebSocket connection per (account, device)
// at GET /v1/socket, authenticated with its account token in the opening
// handshake (Authorization: Bearer <token> on native clients, or the
// Sec-WebSocket-Protocol subprotocol nsgo-auth.<token> / nsgo-auth-b64.<b64>
// for browsers). Messages travel as UTF-8 JSON text frames carrying a versioned
// envelope {v, type, id, body}:
//
//   - Server -> Client: "welcome", "notification", "status", "ack", "error"
//   - Client -> Server: "follow", "unfollow", "status", "ping"
//
// Notifications are sent from server code via Service.Notify. Codes below 0
// are reserved for built-in platform events (CodeFriendRequest,
// CodeFriendAccepted, CodeGroupJoinRequest, CodeGroupJoinAccepted,
// CodeTournamentRoundEnd, CodeReward); game-defined events use codes >= 0.
// Persistent notifications are stored in a Store (in-memory via MemoryStore,
// or SQLite/Postgres via the sqlstore, sqlitestore, and pgstore subpackages),
// listed with cursor pagination over HTTP at GET /v1/notifications, and
// deleted by their recipient at DELETE /v1/notifications/{id}. Non-persistent
// notifications are delivered only to currently connected sessions and dropped
// for offline recipients.
//
// Across server replicas, notifications, status updates, and duplicate-session
// kicks flow through the Bus interface (MemoryBus in-process by default, or
// pgstore.Bus over Postgres LISTEN/NOTIFY).
package realtime
