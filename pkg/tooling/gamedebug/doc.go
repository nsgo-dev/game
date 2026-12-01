// Package gamedebug is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package gamedebug holds development-only tooling and overlays for NSGo games: a frame-time graph, collision and sprite-bounds wireframes, a live scene inspector, a behavior tree and state machine inspector with steering guides, an interactive dev console with typed tunables, named timing scopes with Chrome/Perfetto trace export, an asset memory tracker with budgets, a GC/allocation monitor, and a fixed-step visual log of entity messages, category snapshots and debug shapes saved as JSON Lines.
//
// In default builds every feature is compiled in and Enabled reports true. Building with -tags release swaps the implementation for empty no-ops where Enabled reports false and Overlay.View returns nil, so release binaries link none of the overlay UI, graph, AI inspector, steering guides, console, profiler, memory tracker, GC monitor, visual log, or wireframe code.
package gamedebug
