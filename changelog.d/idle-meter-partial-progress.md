### Fixed

- `game/idle`: `Meter.Spend` and `Meter.Add` keep the progress toward the next unit instead of restarting the interval, a spend on a rewound clock no longer moves the anchor back (which let a player set the clock back, spend and set it forward to refill), `FullIn` counts the partial interval, and a nil `*Meter` no longer panics in `Value` (#1518).
