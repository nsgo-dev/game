# Agent Note: JSON Schemas for the authored YAML formats that had none

Status: implemented

## Problem

`tools/gameschema` published schemas only for 44 formats, and many files a person writes had none: a mod's `workshop.yaml`, a shader material, a resource file, a skeletal rig, a library `pack.yaml` and `index.yaml`, a data table, a stats file, an item catalog, a quest book, a loot table and a beat map. Editors and AI tools therefore completed and checked none of those keys, and a misspelt field surfaced only when the game loaded the file. The formats' encoders also did not write the `yaml-language-server` line that names the schema, so even the existing schemas were not bound to a file.

`inventory.Schema` already reflected the item catalog for a core slice of #1510, but nothing published it and no test noticed a formattest format that lacked a schema.

## Decision

`tools/gameschema` keeps building each published schema from the format's Go type, and gains an optional `build` hook for a format one type cannot reflect: a resource file is a `oneOf` over one arm per built-in kind, a skeletal rig is reflected from the package's own wire type, a data table has an untyped envelope, and an inventory or quest book has one schema per version. A stats file now reads versions 1 and 2, so it publishes two: `stats.v1.json` reflects the package's version 1 wire type and `stats.v2.json` the version 2 gameplay-effect fields. A tag query's authored YAML form (a dotted name or nested mapping) is a written `QueryDoc` definition, not a reflected one, because the reflector cannot see its custom YAML marshaler. The tool writes every schema to `website/public/schemas` and `-check` still fails on drift.

Each format's package owns its schema contract. It defines `SchemaURL` (or one per version) and a `SchemaComment` that `Encode` writes on the first line, as `l10n`, `importsettings` and `sceneformat` already did. `Parse` ignores the comment like any YAML comment, so the round-trip tests stay byte-exact after the fixtures gain the same line. A plugin resource kind has fields the published schema cannot know, so `resource.Encode` writes no comment for one rather than a schema that would reject valid files.

`pkg/jsonschema` emits and checks the `oneOf` keyword for the two places a loader reads more than one shape: a resource file's `type` selects its arm, and a `loot.Range` is an integer or a `min`/`max` mapping. The reflector still emits no `oneOf`; the cases are built by the packages that need them.

`TestEveryFormattestFormatHasASchemaOrAReason` in `internal/repocheck` classifies every format whose tests run `formattest.Run`: `schemaDocs` names its published schema URL, which the test checks for a file under `website/public/schemas` with the same `$id`; `programWrittenDocs` lists a file a program writes for itself; and `authoredSchemaDebt` is the explicit, checked-in allowlist of authored formats that predate the rule and still have no schema. A new authored format must add a schema in the same change, and a program-written file is listed once with `programWrittenFile`.

## Alternatives considered

### One schema per resource kind, or one schema with a `oneOf`

One file per kind means eleven published files and eleven URLs for one documented format family, and a writer must know which kind's URL to name. The single `resource.v1.json` with `oneOf` on `type` matches how `resource.Parse` selects the type and was the issue's preferred shape, at the cost of one small keyword in `pkg/jsonschema`.

### Hand-write the JSON Schema files

A checked-in schema would drift from the Go types silently. Reflecting the same types the loaders decode, as the earlier formats do, makes the schema and the loader share their tags and doc comments, and `gameschema -check` fails when either changes.

### Enforce schemas for every formattest format at once

Many authored formats (cards, ability, rpgdata, procedural rooms and others) predate this change and are not in the issue's list. Refusing CI until all of them have schemas would either block every other change or force a much larger, lower-quality batch. `authoredSchemaDebt` holds each remaining format as an explicit, checked-in allowlist entry rather than a free-form reason, so existing gaps can shrink one format at a time and adding one is a visible decision, while a new format without a schema is refused by default.

### Validate only the Go types, not the canonically written files

The schema is for the file, not the value. The new tests validate each format's canonical testdata and `Encode` output against its published schema, so a tag that reflects a different key than the encoder writes fails before a user sees a wrong completion.

## Consequences

- A format with a published schema now writes its schema URL on every save, so editors validate it with no extra configuration. Files that are not canonical gain the line when they are next saved, which is the same normalization the encoders already performed.
- `resource.v1.json`, `loot.v1.json` and the data table envelope are deliberately looser than a hand-written schema could be: plugin resource kinds, cross-field loot rules and per-table columns remain the loader's checks, and `datatable.Schema[T]` remains the per-row-type contract.
- `internal/repocheck` carries a long `authoredSchemaDebt` list. Each entry is a decision, and removing one as its schema lands is the intended workflow; the list only shrinks.
- The published schema URLs are stable per version: `quest.v1.json`, `inventory.v1.json` and `stats.v1.json` keep validating version 1 files after version 2 exists, as the scene and mod schemas do.

## Related

- [Inventory catalog JSON Schema](2026-11-29-inventory-schema-1510.md), the core slice this change publishes and completes.
- [Per-project scene schema](2026-11-27-per-project-scene-schema.md), the component registry's schemas.
