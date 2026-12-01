# Agent Note: label rule-derived editor drafts

Status: implemented

## Problem

The editor displayed a deterministic merge fallback as `Agent's suggestion`, and automation drafts did not expose whether a connected agent or the built-in keyword rule produced them. This overstated the source of text shown to the author.

## Decision

Merge options carry a source and use `Agent's suggestion` only when a connected `MergeSuggester` returns successfully. The deterministic fallback uses `Suggested by rule`. Automation drafts carry the same source distinction and show localized `Suggested by rule` or `Drafted by agent` text in the draft card. Existing commit fallback provenance already describes its files, while custom commit drafters retain their supplied provenance.

## Alternatives considered

Replacing the deterministic algorithms with an agent request would add latency and make the editor depend on a connected provider. Removing the source label would leave the misleading UI. The source metadata preserves both deterministic offline behavior and truthful attribution.

## Consequences

Authors can distinguish connected-agent text from rule-derived text before accepting a merge or automation draft. The existing fallback behavior and custom drafter hooks remain intact. The labels add a small source field to merge JSON and a source field to pending automation drafts.

Follow-up: default one-shot agent drafters wired in `editorcmd`, rule-based commit provenance (`Drafted from files`), and visible malformed-answer fallback notes are recorded in [wire default one-shot agent drafters](./2026-12-02-editor-agent-drafters-1508.md).
