# Agent Note: Ads configuration loader and schema

Status: implemented

## Problem

The ads configuration contract could be parsed from bytes, but embedded and filesystem projects had no shared loader and YAML editors had no published schema entry point.

## Decision

`LoadAdsConfigFS` reads `ads.yaml` from an `fs.FS` and delegates validation to `ParseAdsConfig`. `EncodeAdsConfig` prefixes the published `ads.v1.json` schema URL while preserving deterministic YAML output. The parser still rejects unknown fields, invalid limits, empty placements, and trailing documents.

## Alternatives considered

Keeping the format as a parser-only helper would make embedded and on-disk configuration behave differently. Omitting the schema comment would require every project to configure YAML tooling separately. Both were rejected in favor of the shared filesystem entry point and published schema.

## Consequences

Ads placement files now have the same load, save, and editor-validation workflow as other versioned liveops formats. The host ad bridge and native SDK integrations remain outside this package.
