// Package stats is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package stats holds gameplay stats and deterministic gameplay effects: named base values changed by additive, multiplicative and override modifiers, instant and periodic base mutations, stacking rules, granted tags, immunity, ongoing suppression and chance rolls counted in fixed steps.
//
// A Sheet keeps one entity's stats. Every change to a base value, modifier or effect recomputes the stats it touches at once, reports each value that changed through Sheet.OnChange, and leaves Sheet.Value a cached read. A stat's value is
//
//	clamp((base + sum of add values) * product of mul values)
//
// or, while any override modifier is present, clamp(the override with the highest priority, the latest added among equal priorities). Adds and muls are applied in the order they were added; with float64 arithmetic that order can change the last digits of a result (0.1 + 0.2 + 0.3 is not exactly 0.3 + 0.1 + 0.2). A sum or product that overflows float64 saturates at the largest finite value of its sign, so values are always finite and within their bounds.
//
// Gameplay effects are applied with Sheet.Apply, which returns a deterministic EffectHandle and checks immunity, require, stacking limits and chance in order (drawing from Sheet.Random only after non-random checks pass). Instant effects and periodic ticks modify stat base values; non-periodic timed and infinite effects add modifiers scaled by stack count, so removing them restores the stat exactly. Sheet.Step advances effects in one documented order per step: expire (firing a due tick on the expiry step), evaluate ongoing queries (suppressing or resuming), tick periods, and recompute. Everything is counted in whole steps and round-trips through Sheet.Snapshot and Sheet.Restore.
//
// Stat definitions and named effects are written in a versioned YAML file (version 1 or 2) read with Parse and written with Encode.
//
// Nothing in stats reads the wall clock, spawns goroutines or keeps package-level state, so sheets are deterministic and replay alike.
package stats
