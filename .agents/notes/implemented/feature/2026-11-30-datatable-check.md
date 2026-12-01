# Agent Note: Check registered data tables through the project editor command

Status: implemented

## Problem

The [data table grid](2026-11-25-datatable-editor.md) checks registered Go row types on open and edit. The untyped command-line asset checker has no access to those types, so invalid cell values can pass CI even when the grid would refuse them.

## Decision

`editorcmd.Options.DataTables` supplies the registry both to the grid and to the headless `-check` path. The grid copies the bindings so later editor registrations can be local to that editor. `game check` reuses the [project editor command delegation](../bug-fix/2026-11-28-cli-check-scene-connections.md) already used for registered components. When the checked directory is a project without a compatible editor command, it prints a note about skipped typed checks.

`Registry.CheckFS` uses the same `ParseDocument` and `RowType.ValidateDocument` path as the grid. It checks matching `.yaml` and `.yml` files, the extensions the editor file browser offers to open in the grid, and reports the first problem per file in walk order. A typed cell diagnostic uses the corresponding YAML key's position. An absent key or alias row uses the row's position. Parser diagnostics keep the loader's source position. The filesystem walk shares the existing project directory exclusion rule through a small internal package, keeping `datatable` [independent of NSGo](../architecture/2026-11-27-datatable-nsgo-free.md).

## Alternatives considered

- Discover the row structs from Go source in the CLI. This avoids building the project editor, but misses registrations selected by Go code, including those defined in dependencies.
- Validate only when a table opens in the grid. This keeps one execution path, but requires someone to open each matching file and gives CI no way to check them.

## Consequences

A project's editor and CI can share one set of row-type bindings. A nonempty registry adds a filesystem walk to the headless command. The command prints table problem columns when known while the existing asset diagnostics keep their established output format. Patterns are relative to the directory supplied to the checker. Cross-table `ref=<table>` columns are resolved across the matched tables by explicit name (`RegisterNamedRowType`/`RegisterNamed`) or filename stem (`Registry.TableName`) and checked in a second pass after per-file validation; see [editor reference editing and cross-table check](2026-12-01-datatable-ref-editor-1334.md).

## Verification

The registry test checks sorting, ignored directories, a schema error, a type error and a case-insensitive duplicate field at their YAML positions. The editor command test checks row-type binding and headless failure. The generated-editor CLI test exercises a real project editor command and expects a table diagnostic alongside connection errors.
