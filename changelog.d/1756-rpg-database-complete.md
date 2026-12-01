### Added

- `game/pkg/rpgdata`: add per-category versioned YAML files (`classes.yaml`, `actors.yaml`, `skills.yaml`, `enemies.yaml`, `troops.yaml`) with `LoadDir`, `LoadFS`, `LoadDirWithRefs`, `LoadFSWithRefs`, `SaveDir` and per-category `Parse*`/`Encode*` codecs reporting cross-reference errors with file, field path and line (#1756).
- `game/pkg/rpgdata`: add table and `pkg/expr` formula experience and stat curves (`ExpCurve`, `Class.StatCurves`, `Class.ExperienceForNext`, `Class.TotalExperienceFor`), class and enemy `Traits`, actor `MaxLevel` and starting `Equipment`, full skill definitions (`Scope` including `random_enemies: n`/`TargetCount`, `ability.Cost` `Costs`, `HitType`, `DamageType`, `Element`, `Variance`, `Critical`, `Effects`, `EvalFormula`), enemy `Stats`, `Drops` and conditional weighted `Actions`, troop `Events`, `ExternalRefs` validation, and `stats.Sheet`-backed `Progression` (`NewClassProgression`, `NewActorProgression`, `GainExperience`, `ApplyToSheet`, `ApplyTraits`, `Snapshot`/`Restore`) (#1756).
- `game/pkg/editor`: open combined and per-category `rpgdata` YAML files in the Data Table panel with category tabs, validated cell edits, row operations, undo/redo and lossless saves (#1756).

### Changed

- `template/rpg2d`, `template/roguelike2d`: load foe combat stats and roguelike player level progression from `data/rpg.yaml` using `game/pkg/rpgdata` (#1756).
