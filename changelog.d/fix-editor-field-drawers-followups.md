### Fixed

- `game/editor`: harden per-field property drawers (`Field.Editor`) by driving connection handler parameter drawers with a combined revision signal so `rev.Get()`-based drawers react to parameter edits, committing valid `color` parameters live in the connections inspector before saving, guarding `angle` against non-finite floats and live theme palette changes, skipping no-op blur commits and disabled writes across built-in drawers, and updating Problems panel warnings atomically when toggling a plugin transitions a hint between unknown and kind-mismatched (#2961, #1278).
