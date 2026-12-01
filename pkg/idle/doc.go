// Package idle is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package idle provides the arithmetic and wall-clock primitives idle and incremental games need: a Number that holds values far beyond float64's range, Offline progress earned while the game was closed, wall-clock Meter refills (lives, energy, stamina), real-time Jobs (construction, crops, crafting) that finish offline, a SyncedClock for trusted server time, and formatting of very large numbers in short (1.23K, 4.5万), letter, scientific (1.23e45), engineering and full forms.
//
// A Number is a plain float64 for magnitudes up to 1e300 and a float64 mantissa with an int64 power of ten beyond, so it reaches 10^MaxExponent instead of float64's 1.8e308 while ordinary values keep exact float64 arithmetic. Its operations are plain IEEE-754 float64 operations with no fused multiply-add, so a given sequence of them gives the same bits on every platform, and it reads and writes itself as text ("1.23e45") for saves and data tables.
//
// Offline credits an absence measured from wall-clock timestamps, with a minimum, a cap, an efficiency and protection against a clock moved backwards. Meter and Jobs share those wall-clock rules: monotonic readings are dropped, a rewound clock credits nothing and never takes away progress, a Seen high-water mark stops set-back-and-forward abuse, an optional trusted TimeSource (such as a SyncedClock anchored to server time) can be plugged in, and both persist to versioned JSON or YAML state (MeterState, JobsState).
//
// Format renders a Number for a Locale; English and Chinese locales are built in, and a game can describe its own in a versioned YAML file read by ParseLocale.
package idle
