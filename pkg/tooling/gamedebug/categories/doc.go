// Package categories is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package categories provides built-in gamedebug.Category implementations for NSGo Game's core gameplay systems: ability.Caster, stats.Sheet, ai.Perception, perception3d.Perception, pathfind.NavAgent, and pathfind3d.NavAgent.
//
// Keeping these adapters in a separate subpackage lets games register built-in gameplay debugger categories with gamedebug.Overlay or snapshot them into gamedebug.VLog without forcing pkg/tooling/gamedebug itself to import ability, stats, or navigation packages. Under -tags release, every constructor returns a zero-cost no-op stub that never invokes its lookup callback.
package categories
