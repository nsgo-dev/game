# Agent Note: Locate YAML decode errors at their offending keys

Status: implemented

## Problem

`loaderr.Locate` used the deepest value starting on a YAML decoder error's line. For one-line flow mappings this could identify a later, valid key, and for nested values it could identify an index inside a valid value. Editors and agents then highlighted the wrong location for unknown fields, duplicate keys and type errors.

## Decision

`fromYAMLMessage` resolves unknown-field and duplicate-key messages by matching their key name on the diagnostic line. yaml.v3 writes a duplicate key with `%#v`, so the key is read back with `strconv.Unquote` before matching, and a duplicate whose original shares the line resolves to the last key of that name, the redefinition the message is about. For YAML type errors on a scalar, the decoder quotes the offending value (shortened to its first 7 bytes and `...` past 10 bytes), so the lookup selects the one scalar on the line with the reported tag and that value, including sequence items such as `pts[1]`. Matching the tag alone is not enough: every scalar in a flow mapping has the same tag at the same depth, and the first key would always win. For mapping and sequence kinds, which carry no value, it selects the shallowest keyed value on the line whose tag matches. Every branch falls back to the deepest-value lookup when nothing matches or several scalars do. Columns come from `FindField`, except for the matched key of an unknown-field or duplicate-key message, whose own column is used because `FindField` cannot tell two keys with the same path apart.

## Alternatives considered

- Keep selecting the deepest value and adjust only columns. This still points at a nested scalar or unrelated flow key, so it does not repair the field contract.
- Parse decoder message offsets directly. YAML v3 exposes a line but no reliable key offset for these errors, while the parsed node tree already carries key positions and tags.

## Consequences

Unknown and duplicate keys now retain their exact path in block and flow mappings. Type errors in flow mappings select the key whose value has the reported YAML kind and, for scalars, the reported value. Existing fallback behavior remains for diagnostics without a matching AST value. Regression tests cover all three issue reproductions and existing loaderr decode cases.
