# Agent Note: versus2d online duel template

Status: implemented

## Problem

The fighting2d template is local only, and coop2d is server-authoritative, so no template showed peer-to-peer rollback netcode: a deterministic simulation that saves, loads and checksums its state, input delay, prediction and rollback, desync detection, and a relay that two players reach by a room code (#3357).

## Decision

`template/versus2d` is a slim duel built around `netplay.RollbackSession`. `Match` in `sim.go` keeps positions and velocities in integer subpixels (256 to a pixel) and places `framedata` boxes from them only by exact `float32` conversions, so every CPU and `wasm` computes the same state; `Save` packs the integers, `framedata.World.Save` and each `fighting.Recognizer.AppendState`, and `Checksum` hashes those bytes. The match-over phase is absorbing, so both peers end on one checksum. The game's own binary serves a `netplay.NewRelay` over `netplay.ListenWebSocket` with `-serve`, whose `Join` maps a five-letter room code to a two-peer session; clients dial it with `netplay.DialWebSocket` and `netplay.NewRelayTransport`. `Online` in `online.go` runs a ready check over a `netplay.Router`'s raw control messages and plays each match on its own router view, registered before the player says ready, with the lower peer ID as `Host`. A match counts as over only once its final tick is confirmed by both players' inputs, and a new opponent gets a fresh router so match numbering never collides with the previous opponent's. `SuggestedWait` slows the loop with `SetTimeScale`, `ErrRollbackStalled` names the opponent in a banner, and a stall past `disconnectTimeout` forfeits: the winner sends a `controlForfeit` message for the match so the stalled side ends it as a loss instead of timing out on the winner in turn (both claiming is a no contest), and `DialRelay` returns a `RelayConn` whose WebSocket state turns this player's own dropped connection into an error rather than a forfeit win. A new opponent clears the last match, so the room shows the lobby, not the old result. Desyncs end the match only in development builds (`gamedebug.Enabled`). CI's `served-template-builds` job tests and builds coop2d and versus2d for Linux and the web, and `versus2d-determinism` runs the simulation's determinism tests and golden trace on macOS arm64 and under `GOOS=js GOARCH=wasm` with Node, through `go test`, as `go tool nsgo test` would build its own tool for the environment's GOOS.

## Alternatives considered

Extending fighting2d with online play would have kept one fighting template, but its CPU opponent, combos and roster would have buried the netcode and made every fighting2d change pay the determinism constraints. Float positions with rounding were the simpler port of fighting2d's movement, but they leave determinism across `amd64`, `arm64` and `wasm` to chance, which the golden checksum trace exists to rule out. Numbering matches globally on one router was simpler, but a player who changes opponents would then send ready messages for a match number the new opponent's router does not expect.

## Consequences

The template depends only on the pinned engine's `netplay`, `fighting`, `framedata`, `input` and `gamedebug`. The gallery cover shows the canvas only, as the software rasterizer skips native UI, so the room screen and netcode panel appear only in running builds. There is no matchmaking, spectating, reconnecting or fighter select.
