### Added

- `game/pkg/tags`, `game/pkg/project`, `game/pkg/tooling/assetcheck`, `game/pkg/tooling/refs`, `game/cmd/game`: complete gameplay tags with interned `Tag` IDs and implied parent prefixes, sorted reference-counted `Container` (`Has`, `HasExact`, `HasAny`, `HasAll`), nestable zero-allocation `{all, any, none}` YAML queries (`ParseQueryDoc`/`CompileQuery`/`ParseQuery`), `game.yaml` `tags.file` configuration, `game check` undeclared-tag validation with `loaderr` field paths and nearest-name suggestions across gameplay YAML formats, `game mv -tag old new` in-place tag renaming, and hierarchical tag matching in `pkg/inventory`, `pkg/cards`, and `pkg/ai` (#1720).

### Changed

- `game/pkg/tags`: replaced the string-map `Container` and string-slice `Query` stub with compiled `*Registry`-bound interned `Tag` IDs (`Container` is now a sorted reference-counted struct, `Query` holds compiled `[]Tag` and nested `[]Query` clauses, `Query.Match` takes `*Container`, and `Registry.Has` matches implied parent prefixes while `Registry.HasDeclared` checks explicit entries) (#1720).
