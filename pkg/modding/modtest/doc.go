// Package modtest is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package modtest runs TSX/JS game mods headlessly against a fake [modding.GameBridge]
// built from a game's [modding.Surface] (modkit.yaml), without opening a window or
// launching the host game. Mod authors can write declarative YAML test suites
// (mod.test.yaml, read by [ParseSuite] and executed by [RunFile] or `game mod test`),
// and Go tests can drive [Harness] directly to step mods, emit events, seed state,
// and assert spawns, state writes, emitted events, sounds, logs, and mounted panels.
package modtest
