// Package playtest is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package playtest defines playtest.yaml (bots, seeded headless runs, metrics and goals), a metrics collection API for games, a deterministic headless playtest runner with replay recordings and YAML reports, and built-in bot profiles (platformer-runner, topdown-explorer, shooter, puzzle-solver, and card-ai).
//
// A game reports positioned events (such as deaths, tile visits and pickups), counters, timers, series bars, matchup matrices and perf readouts through a *Collector during each seeded run. Run drives the game headless for every configured seed through a replay.Recorder so any run can be watched or replayed as a deterministic regression test, evaluates every configured metric against its goal (from brief.yaml, game.yaml or playtest.yaml), and produces a deterministic YAML Report with heat-map position data, bar series and win-rate matrices.
package playtest
