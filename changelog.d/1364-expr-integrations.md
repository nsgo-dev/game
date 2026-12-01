### Added

- `pkg/expr`: added `ParseVars` for typed variables (`KindNumber`, `KindBool`, `KindString`), dotted variable names (such as `player.hp`), `CheckSyntax`, `Expr.Source`, and `Expr.Kind` (#1364).
- `pkg/dialogue`: switched Yarn expression evaluation to `pkg/expr` with `visited` and `visited_count` as registered functions and added `dialogue.Options.Funcs` for custom game functions (#1364).
- `pkg/tooling/gamedebug`: added the `eval <expression>` console command, expression evaluation in `set <var> <expression>` for tunables, and `Console.RegisterFunc` (#1364).
- `pkg/datatable`: added the `expr` column kind (`KindExpr` / `*expr.Expr`, with `table:"...,expr,vars=..."`) parsed and type-checked at load time with file, line, and column error reporting and deterministic YAML round-tripping (#1364).

### Changed

- `pkg/expr`: promoted `game/pkg/expr` from experimental to stable so stable packages such as `game/pkg/dialogue` can depend on it directly (#1364).
