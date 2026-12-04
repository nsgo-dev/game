# Agent Note: Point loader fixes at published format references

Status: implemented

## Problem

Several format loaders and editor MCP errors told users to open repository-relative `docs/en/...` files. Those paths are unavailable in downstream projects and make an otherwise actionable load error point at the wrong place. Scene errors also used the same fallback regardless of the document schema version.

## Decision

Loader fix text uses published documentation URLs for flow and skeletal formats, and editor MCP scene parsing points at the published scene documentation. Scene parsing derives the fix URL from the declared version and selects the matching published JSON Schema URL for versions 1 through 4. Documents with a missing or unsupported version receive the stable scene documentation URL instead. The scene errors guide now shows the same published-schema fix text emitted by the loader.

## Alternatives considered

- Keep repository-relative documentation paths and expect callers to rewrite them. Rejected because every downstream tool would need its own fragile replacement and raw loader errors remain unusable.
- Always point scene errors at the generic scene documentation page. Rejected because the parser already knows the declared version and the versioned schema gives more precise guidance.

## Consequences

Error fixes remain self-contained when displayed in editor, CI, or MCP output and no longer expose repository layout. Scene callers receive version-specific schema links when the version is valid. Unknown-version errors cannot select a schema and use the stable documentation page.

## Verification

Scene tests cover all four schema-version URLs and reject repository-relative paths. The existing format and editor package tests continue to exercise the loaders and MCP parsing paths.
