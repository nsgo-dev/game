# Agent Note: Leaderboard operator and monthly period boundary

Status: implemented

## Problem

Self-hosted boards only kept a best score and supported all-time, daily and weekly periods. Games could not express set/increment/decrement semantics, attach a subscore or metadata, or run monthly seasons.

## Decision

Board configuration gains an operator enum, metadata byte bound and monthly reset. Records and public entries carry subscore and JSON metadata. Monthly periods use calendar month IDs and boundaries rather than fixed durations. Existing absent fields keep the best operator and old period behavior.

The self-hosted service applies operators before ranking, validates and copies JSON metadata, persists subscores and metadata in the text file store, and exposes the fields through the HTTP contract. Existing records and configurations remain readable because the new JSON fields are optional and an omitted operator means best.

## Alternatives considered

- Encode operators as separate boards. That duplicates ranking configuration and prevents one logical board from changing its update semantics.
- Approximate months as 30-day periods. Calendar-month IDs and `AddDate` preserve short months and match user-visible seasons.

## Consequences

Signed validation is required for mutating operators because a client-supplied increment or decrement would otherwise be forgeable. Monthly period IDs use calendar arithmetic, including short months, while the existing daily and weekly UTC IDs stay unchanged. The SQL store keeps the subscore and metadata in schema version 2 and stores the service-computed record on a set, increment or decrement board instead of keeping the better score. A server proof signs the board, account and score only, so on a signed board the subscore and metadata are still the client's.
