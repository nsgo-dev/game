### Added

- `tools/gameschema`: publish JSON Schemas for mod Workshop metadata, shader materials, resource files (one `oneOf` arm per built-in kind), skeletal rigs, library packs and indexes, data tables, stats (versions 1 and 2), item catalogs (versions 1 and 2), quest books (versions 1 and 2), loot tables and beat maps, and have their encoders write the schema line; `modding.EncodeManifest` now writes the existing manifest schema line too (#1510).
- `jsonschema`: emit and check the `oneOf` keyword, for a format a loader reads in several shapes such as a loot range written as an integer or a `min`/`max` mapping (#1510).
- `internal/repocheck`: fail when a format with conformance checks has neither a published schema nor an explicit entry on the program-written or pre-existing authored-format allowlists (#1510).
