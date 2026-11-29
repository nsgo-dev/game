### Added

- `rpgdata`: enemies gain optional `attack` and `defense`, and `Database` gains `Class` and `Enemy` lookups by ID (#1756).

### Changed

- `rpgdata`: `Parse` and `Validate` refuse a negative actor level or one past the class's `maxLevel`, a negative skill cost or enemy experience, gold, attack or defense, a stat curve with an empty name or no values, a learned skill that is not listed or is past the class's `maxLevel`, and a troop with no members, so files with these load no more. Every refusal is a `*loaderr.Error` with the field path, line and fix, a trailing YAML document is reported at its `---` line, and IDs only need to be unique within their own category, so a class and an actor may both be `hero` (#1756).
