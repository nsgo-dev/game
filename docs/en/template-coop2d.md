# The coop2d template

`coop2d` is a networked 2D co-op room for one to four players: room codes and invite links, an authoritative fixed tick on a server, per-player views, rejoining after a dropped connection or a reload within a grace period, a teammate reviving a downed player, and a solo respawn when no teammate is standing. Create a project from it with:

```sh
go run github.com/nsgo-dev/game/cmd/game@latest new -template coop2d mygame
```

or with NSGo's own command, `nsgo init -template github.com/nsgo-dev/game/template/coop2d -module example.com/mygame mygame`. [Templates](templates.md) lists the others.

## Running it

The game's binary is also its dedicated server. Start the server, then two clients:

```sh
go tool nsgo dev -- -serve :8443
go tool nsgo dev
go tool nsgo dev -- -room <code>
```

A client connects to `ws://127.0.0.1:8443/coop` unless `-server` names another server. On the web, the page's address is the invite link: its `room` parameter names the room to join on start, and a `server` parameter, when present, the server. In a browser `-serve` is refused, since a page cannot listen for connections.

## What it holds

- **Rules.** `Server` in `coop.go` keeps rooms by code and advances each one fixed tick at a time. `Join` refuses an unknown code, a full room and a player already in it. `Leave` keeps a dropped player's seat and state, a downed player staying downed, for `rejoinGrace`, and `Rejoin` gives them back within it; `Remove` frees a seat at once. When the grace period runs out, `Tick` removes the player and returns their ID, and closes a room no one is left in. A player the game's rules mark with `Down` is revived after `reviveTicks` consecutive ticks while a teammate is connected and standing, and gets up alone after `respawnTicks` ticks while no one is; who is standing is decided at the start of each tick, so the result does not depend on the order of the players.
- **Server.** `SessionServer` in `session.go` runs the rules over a [gameserver](gameserver.md) `Host` on any server transport; the dedicated server uses `netplay.ListenWebSocket` with `Auth.GracePeriod` set to `rejoinGrace`, so the transport keeps a dropped peer's ID exactly as long as the room keeps its seat. A client's request opens a private room, whose six-character code `gameserver.Rooms` draws, or seats it by code; the room's match starts with its first player and runs at `tickRate`, ticking the rules and sending each connected player a `View` with their own ID and every player's state. A player is known by their peer ID, which `PlayerID` turns into the rules' ID, and the game's rules act on players through `SessionServer.Rules()`.
- **Membership.** The server reports each change to a room's players through the function given to `NewSessionServer`: `joined`, `rejoined` within the grace period, `dropped` when a connection is lost, `left` when a player leaves on purpose, and `expired` when a dropped player's grace period runs out. The dedicated server logs them.
- **Client.** `SessionClient` in `client.go` asks for a seat and keeps the latest view over any `netplay.Transport`. `OpenSession` dials the server over WebSocket off the UI goroutine and never touches `core.Storage`, which may only be used on the UI goroutine: the screens load the saved `Resume` there and pass it in; `Session` saves the server, the room and the transport's resume token in `core.Storage` after every welcome, and after a reload or restart resumes them with `netplay.DialWebSocketResume`, keeping the player's ID and so their seat and state. A dropped connection is retried off the game's goroutine with `netplay.ReconnectSupervisor`, and the client asks for its seat again once it is back. When the game starts with no room in its launch, the screens open the saved session's room. The Leave button closes the session, which frees the seat at once and forgets the saved session, as a refused join does; closing the game or reloading the page only detaches it, so the server holds the seat for the grace period.
- **Screens.** `game.go` has a lobby that creates a room or joins one by code, and a room screen with the room's code, its invite link on the web, every seat as the player's own view has it, and a Leave button.
- **Tuning in YAML.** `coop.yaml` holds the version, the tick rate, the room size, the grace period and the two timers. `ParseCoopConfig` refuses an unknown field, a second document and an out-of-range value, and `EncodeCoopConfig` writes the file back byte for byte.

## Validation

The template's headless tests cover the rules in process: room creation and joining, invite links, leave and rejoin within the grace period, expiry, teammate revival, solo respawn, YAML validation and concurrent snapshots during the authoritative tick. They also run a `SessionServer` on a real WebSocket listener with two or more clients: joining one room by code with a view per player, refusing a full room and an unknown code, a reloaded client resuming its seat with its state from a stored token and then being revived by a teammate, a solo respawn seen through the client's view, a client reconnecting on its own after a cut connection, expired and departed players freeing their seats, and a resumed session getting its seat back even when its request is drained before its drop. Three more drive the screens with `nsgotest`: creating a room and leaving it, joining the room an invite link names on start, and returning to the saved session's room on a restart. CI runs the tests and builds the generated project for Linux desktop and WebAssembly.

## What it does not hold yet

Players have no position, so a downed player is revived by any standing teammate rather than one standing near them, and the room has no shared objective; the game adds both to its rules and to `View`. There are no playtest baselines for the template yet, no check that a client joins the room its launch link names, and no UDP or WebTransport server, which `netplay` offers and the game can add next to the WebSocket one.
