# Agent Note: League 2D template with guest accounts and self-hosted boards

Status: implemented

## Problem

No template showed the online services a score-chasing game needs together: a player identity with no sign-in screen, all-time and weekly boards with the player's own rank, and a best made offline that still reaches the boards later (#3354). The pieces existed separately (`liveops.Account`, `pkg/online/accounts`, `pkg/online/leaderboard/selfhost` and its client), but nothing showed how to run them as one server or how a client keeps scores while it cannot reach it.

## Decision

`template/league2d` is Score League, a 60-second arcade round (`round.go`, tuned by `data/round.yaml`) whose results show the global and weekly boards side by side.

- **Accounts**: the client is a `liveops.Account` with `AutoGuest`, so the first sync creates a guest and the platform's keychain keeps its session. The keychain key is `sessionKey(base)`, one per server URL: the server comes from `-server` or any opened link's `?server=`, and with liveops' default key a link naming another server sent this server's session there, and that server's refusal made liveops sign out locally and delete the session, losing the player's guest and ranks.
- **Pending scores**: `savedScores.Pending` keeps every scored round the server has not taken, oldest first, and `addPending` drops the scores a newer one ties or beats. A board period still running that holds an older score also holds every newer one, so a dropped score can never be a board's best, and what stays falls in score with the oldest the best of all. `post` gives each board the first pending score made since `Board.Current.Start` (any of them for an all-time board), so last week's offline best goes on the all-time board and this week's best, even a lower one, on the weekly board. The client never computes a period itself; it reads each board's current period from the server. A successful sync removes exactly the scores it posted, so a round that ended during the sync stays pending.
- **Server**: `-serve :8443` (`serve.go` and `server.go`, `!js`; `serve_js.go` refuses it on the web) mounts the account service at `/accounts/` and the leaderboard at `/leaderboard/` through `backend.New`. Its data directory (`.game/server`, or `-data`) holds a 0600 Ed25519 signing key, the accounts in `sqlitestore` and the scores in `selfhost.OpenFileStore`, so a restart keeps every session and rank. `server/accounts.yaml` and `server/leaderboard.yaml` are embedded, and a test keeps both canonical.
- **Trust**: scores are reported by the client and the server checks only each board's `min` and `max`. The template is a starting point for a game's own server, not an anti-cheat design, and its guide says so.
- **Results guard**: the results stay for `resultsGuard` before any press, the Play again button included, starts the next round, so a tap meant for the round's last moment does not skip the boards.
- **CI**: `template-list` emits a `serve` matrix of every template with `serve.go` crossed with `linux_x64` and `web`, and the `template-servers` job, which replaces `coop2d-builds`, builds each entry from a rendered project. `required` needs `template-servers`. The template's `nsgo.yaml` allows `modernc.org/sqlite` and `modernc.org/memory` under `licenses.allow`, because NSGo's license check does not recognize SQLite's public-domain dedication or memory's `LICENSE-LOGO`.

## Alternatives considered

- One pending score replaced only by a higher one: it is the smallest save, but a best from an earlier week then blocks every lower score of the current week, so the weekly board never gets the week's best.
- Computing the week's start on the client from `server/leaderboard.yaml`'s rule: it would let the client keep one score per week, but it copies the server's period rule into the client, where a change to the board's reset or time zone silently breaks it; reading `Board.Current` keeps the server the only authority.
- Accepting `?server=` only on the web or only for same-origin or loopback servers: it narrows where a link can point the client, but a per-server keychain key already keeps one server's session from reaching another, and a game that ships pins its server by editing `defaultServer` anyway.
- A separate server binary under `cmd/`: a template's Go files cannot import the project's own package path, so it would need the configuration in a subpackage; a `-serve` mode of the game's binary, as coop2d does, keeps one module and one build.

## Consequences

- A score game gets tested account, board and offline rules to keep, with the server's configuration in reviewable YAML, and the tests run against a real loopback server: playthroughs by touch, keyboard and controller, the own row below the top ten, offline play posting on the next start, each board taking the best of its own period, a session kept when a link names another server, and a restart keeping sessions and ranks.
- Offline, the pending list grows by one entry for each round that scores below every later one; it stays small in practice and is cleared by the next sync that reaches the server.
- Changing the server URL a release points at gives its players new guests, because each URL keeps its own session.
- Related: [Accounts client](../architecture/2026-11-28-accounts-client-1653.md) describes `liveops.Account` and `AutoGuest`.
