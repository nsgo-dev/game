# Agent Note: Locate YAML decode errors at their offending keys

Status: implemented

## Problem

`loaderr.Locate` used the deepest value starting on a YAML decoder error's line. For one-line flow mappings this could identify a later, valid key, and for nested values it could identify an index inside a valid value. Editors and agents then highlighted the wrong location for unknown fields, duplicate keys and type errors.

## Decision

`fromYAMLMessage` resolves unknown-field and duplicate-key messages by matching their key name on the diagnostic line. For YAML type errors it walks the parsed node tree and selects the shallowest mapping value on that line whose YAML tag matches the reported kind, falling back to the existing deepest-value lookup when no matching key exists. Columns continue to come from `FindField`, so they point at the selected mapping key.

## Alternatives considered

- Keep selecting the deepest value and adjust only columns. This still points at a nested scalar or unrelated flow key, so it does not repair the field contract.
- Parse decoder message offsets directly. YAML v3 exposes a line but no reliable key offset for these errors, while the parsed node tree already carries key positions and tags.

## Consequences

Unknown and duplicate keys now retain their exact path in block and flow mappings. Type errors in flow mappings select the key whose value has the reported YAML kind. Existing fallback behavior remains for diagnostics without a matching AST value. Regression tests cover all three issue reproductions and existing loaderr decode cases.
