# Agent Note: Primary keys in typed data tables

Status: implemented

## Problem

Typed rows only have a position in the input file. A duplicate identifier can survive loading, and each caller has to maintain its own lookup. The typed document validator used by the [data table editor](2026-11-25-datatable-editor.md) needs to agree with the runtime reader.

## Decision

One string or integer field per row type may carry the `key` option in its `table` tag. Keys compare as the declared Go field type. The format readers report duplicate keys with the cell and the first matching row. Typed documents and YAML encoding also validate uniqueness. Row plans reject unknown options so a misspelling cannot silently bypass the check.

A `Table` publishes the index, rows, and version together. A retained [view](2026-11-28-datatable-immutable-views.md) holds its generation's index. The data files keep their existing schema.

## Alternatives considered

Build the index at the point of lookup. That keeps the loading path unchanged, but each caller repeats the work and can miss duplicates until a lookup is needed.

Use one normalized string representation for all key types. That allows callers to supply different representations of a key. Exact typed equality avoids aliases between distinct numeric and text identifiers.

## Consequences

Lookup uses an additional index for each retained keyed generation and no index for unkeyed tables. Authors with previously ignored tag options must remove or correct them. [Set reloads](2026-11-30-match-table-snapshots.md) use the indexes to check cross-table references. The typed project check remains under #1334.

## Verification

Tests exercise located duplicate errors across YAML, CSV, and JSON, parity with the typed document and writer, invalid tag options, and lookup consistency after successful and rejected reloads.
