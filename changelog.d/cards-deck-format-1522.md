### Added

- `pkg/cards/deck`: versioned card-set YAML (`deck.ParseCardSet`, `deck.EncodeCardSet`) with a published schema `https://nsgo.games/schemas/cardset.v1.json`, energy-aware `StartTurn` and `Play` (a zero-energy turn refuses costed cards), and atomic `Snapshot`/`Restore` for deterministic deckbuilder saves and replays (#1522).
