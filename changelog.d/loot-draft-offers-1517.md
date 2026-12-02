### Added

- `game/pkg/loot`: add versioned draft offer pools (`Pool`, `ParsePool`, `EncodePool`, `ValidatePool`) and stateful `Drafter` (`Offer`, `Take`, `Reroll`, `Banish`, `Lock`, `Unlock`, `Return`, `State`/`SetState`) supporting distinct weighted choices without replacement, max ranks, finite shared copies, rank prerequisites, exclusions and level-based rarity curves (#1517).
