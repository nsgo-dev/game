### Fixed

- `cards/deck`: `Exhaust` moves the card to the exhaust pile instead of dropping it, so `Piles` reports it, and `Draw` with a very large count no longer tries to allocate that many cards (#1522).
