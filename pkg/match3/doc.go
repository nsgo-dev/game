// Package match3 is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package match3 provides deterministic match-3 puzzle boards, versioned YAML
// level definitions, shape detection (3, 4, 5, L, and T), extensible special
// pieces and combinations, multi-hit blockers (jelly, ice, chain, and crate),
// gravity across holes and past blockers, step-by-step cascade resolutions,
// score-ranked hints, seeded deadlock reshuffles, saveable snapshots, and
// headless level simulation and solving.
//
// Every random draw comes from a [random.Stream], so identical seeds and swap
// sequences produce identical boards, cascades, and reshuffles on every
// platform.
package match3
