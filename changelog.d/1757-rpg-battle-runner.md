### Added

- `pkg/battle`: completed deterministic turn-based and ATB gauge battle runner with YAML-authored `Rules` (`battle-rules.v1.json`) and `StatesFile` (`battle-states.v1.json`), `pkg/expr` damage/hit/evasion/crit/escape formulas, all 8 action scopes, element charts, damage variance, multi-resource costs, item consumption via `Runner.Bag`, guard/escape, state restrictions and `stats.Sheet` modifiers, enemy AI planning (`PlanEnemyCommand`, `PlanTroopCommands`, `ResolveParty`), troop events running `flow.Commands` (`CheckTroopEvents`), victory rewards (`ClaimRewards` via `rpgdata.Progression` and `pkg/loot`), and `rpgdata` helpers (#1757).
- `template/rpg2d`: migrated Hollowbrook's turn-based battles onto `pkg/battle.Runner` (#1757).

### Changed

- `pkg/battle`: extended `Fighter`, `State`, `Action`, `Command`, `Event`, `Rules`, `Runner`, and `Snapshot` to support YAML rules and states, ATB gauge mode, `pkg/expr` formulas, multi-resource costs, items, enemy AI, troop events, and rewards (#1757).
