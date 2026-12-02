// Package selfhost is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package selfhost is a self-hostable leaderboard service, for cross-platform games and games on platforms without a game service: one board ranks the scores a player's devices submit from every platform, keyed by the account the accounts package signs in.
//
// # Boards
//
// A versioned YAML Config declares the boards. Each has a sort order (descending for points, ascending for times), a reset period (allTime, daily or weekly, in UTC) and, for a resetting board, how many earlier periods stay readable after a reset. A board ranks each account's best score in a period; equal scores rank by who got there first.
//
// # Submitting
//
// Service.Submit records a score for an account. Over HTTP (Service.Handler) the account is the subject of the player's account token, which the handler verifies offline with an accounts/authtoken Verifier, so a player can only submit their own scores.
//
// A board with validation: signed accepts a score only with a proof from the game server: after deciding a match or checking a replay, the server signs the board, account and score with a ProofSigner, and the client submits the proof beside the score. The configuration lists the servers' public keys and how long a proof stays valid.
//
// # Queries
//
// Top pages through a period from the first rank, Around returns the entries around an account, and Friends ranks a set of accounts the game supplies. Each reads the current period, the previous one, or an earlier period the board keeps by its ID. Ranking is behind the Ranker interface: MemoryRanker ranks in memory with an order-statistic skip list per board period (O(log n + entries returned)), and selfhost/sqlstore ranks in SQLite or Postgres so several service processes can share one board without loading entries into memory.
//
// # Storage
//
// The service keeps its records in a Store or Ranker: NewMemoryStore for tests, OpenFileStore for one JSON Lines file per board period (ranked in memory by MemoryRanker), or selfhost/sqlitestore and selfhost/pgstore (backed by selfhost/sqlstore, which implements both Store and Ranker). New drops the periods boards no longer keep; a reset drops them as it happens.
//
// # Operators
//
// DeleteAccount removes an account's entries, Hide leaves an account out of every other player's pages while it still sees its own, and ResetBoard starts a board over before its time. Each change shows at once and the Store keeps it. AdminRoutes serves them, with board listings, on the admin listener of package admin, behind the permissions PermRead, PermDelete, PermHide and PermReset.
package selfhost
