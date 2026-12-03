# Agent Note: Ads configuration loader and schema

Status: implemented

## Problem

The ads configuration contract could be parsed from bytes with `ParseAds`, but embedded and filesystem projects had no shared `fs.FS` loader that preserved the source file name in `*loaderr.Error` diagnostics.

## Decision

`LoadAdsConfigFS` reads `ads.yaml` from an `fs.FS` (rejecting a nil `fs.FS` cleanly), delegates parsing and validation to `parseAds`, and attaches the file name and line/column via `loaderr.Locate`. This matches `LoadRemindersFS` and preserves `ParseAds` / `EncodeAds` strict checks (version 1, `KnownFields(true)`, non-negative limits, valid unique placements, and single-document YAML with the `ads.v1.json` schema comment).

## Alternatives considered

Keeping `ads.yaml` as a byte-only `ParseAds` helper would force callers loading embedded assets to duplicate `fs.ReadFile` and `loaderr.Locate` wiring, and delegating directly to `ParseAds` would drop the file name from `*loaderr.Error`. Both were rejected in favor of a dedicated `LoadAdsConfigFS` entry point matching `LoadRemindersFS`.

## Consequences

Ads placement files now have the same `fs.FS` load, save, editor-validation, and file-attributed error workflow as other versioned liveops formats. The host ad bridge and native SDK integrations remain outside this change.
