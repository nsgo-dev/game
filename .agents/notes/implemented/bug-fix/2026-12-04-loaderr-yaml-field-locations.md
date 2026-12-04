# Agent Note: Locate YAML decode errors at their offending keys

Status: implemented

## Problem

`loaderr.Locate` used the deepest value starting on a YAML decoder error's line. For one-line flow mappings this could identify a later, valid key, and for nested values it could identify an index inside a valid value. Editors and agents then highlighted the wrong location for unknown fields, duplicate keys and type errors.

## Decision

`fromYAMLMessage` resolves unknown-field and duplicate-key messages by matching their key name on the diagnostic line. yaml.v3 writes a duplicate key with `%#v`, so the key is read back with `strconv.Unquote` before matching, and a duplicate whose original shares the line resolves to the last key of that name, the redefinition the message is about. For YAML type errors on a scalar, the decoder quotes the offending value (shortened to its first 7 bytes and `...` past 10 bytes), so the lookup selects the one scalar on the line with the reported tag and that value, including sequence items such as `pts[1]`. Matching the tag alone is not enough: every scalar in a flow mapping has the same tag at the same depth, and the first key would always win. For mapping and sequence kinds, which carry no value, it selects the shallowest keyed value on the line whose tag matches. Every branch falls back to the deepest-value lookup when nothing matches or several scalars do. Columns come from `FindField`, except for the matched key of an unknown-field or duplicate-key message, whose own column is used because `FindField` cannot tell two keys with the same path apart.

The reverse case, an `*Error` that a format's own `UnmarshalYAML` returned with `Line` and `Column` but no `Field` (cutscene's `Duration`, loot's `Range`, replay's axes, the alias and anchor guards in gameui, editor and l10n), gets its `Field` from `fieldAtPosition` (#3162): the path of the value in the first YAML document that starts exactly at that line and column, or of the value whose mapping key starts there, so a decoder refusing a key gets the key's path. A block mapping or sequence starts where its first entry does, and a decoder may refuse either the collection or that entry; there the enclosing path wins, because it holds the problem in both readings, while the deeper one is wrong in one of them. Aliases are not followed, so an aliased value is named where its anchor is. A position with no node (a later document, a separator, an error with `Line` but no `Column`) leaves `Field` empty, and so does the root, whose path is empty anyway. `LocateJSON` does not do this, so JSON-only loaders keep the YAML parser out of their builds.

## Alternatives considered

- Keep selecting the deepest value and adjust only columns. This still points at a nested scalar or unrelated flow key, so it does not repair the field contract.
- For an error with a position but no field, use `fieldAt`, the deepest value on the line. A flow mapping or sequence puts several values on one line, and the column already names the one at fault.
- Have each custom `UnmarshalYAML` set `Field` itself. A decoder only sees its node, not the path to it, and every format would repeat the work that `Locate` does once with the whole document.
- Parse decoder message offsets directly. YAML v3 exposes a line but no reliable key offset for these errors, while the parsed node tree already carries key positions and tags.

## Consequences

Unknown and duplicate keys now retain their exact path in block and flow mappings. Type errors in flow mappings select the key whose value has the reported YAML kind and, for scalars, the reported value. Existing fallback behavior remains for diagnostics without a matching AST value. Regression tests cover all three issue reproductions and existing loaderr decode cases. Errors from a format's own decoders now carry the same field paths as decoder errors (`tracks[0].clips[1].duration`), covered by loaderr table tests and cutscene `Parse` tests; a refused first key of a block mapping is reported against the mapping.
