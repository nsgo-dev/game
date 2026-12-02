# Agent Note: Social friends and blocks

Status: implemented

## Problem

Accounts had no shared friend edges or block state for parties, chat and friend leaderboard queries.

## Decision

`social.Graph` stores symmetric friend and invite edges, converts mutual invites to friends, prevents blocked interactions, supports friend and pending-invite limits and returns deterministic friend listings. A block is a directed edge owned by the blocker: blocking removes the other side's friend or invite edge, only the blocker can lift it, and `Blocked` checks both directions, so a blocked account cannot undo a block by calling `Unblock` or `RemoveFriend`.

## Alternatives considered

Letting clients submit friend lists cannot enforce blocks or mutual acceptance. Per-feature lists duplicate edge state and drift between chat, parties and leaderboards.

## Consequences

The in-memory graph provides the lifecycle contract for SQL and HTTP adapters. Durable SQLite/Postgres persistence, cursor pagination, YAML configuration, friend codes, identity import, `/v1/friends` HTTP routes, and server-side leaderboard integration landed in [Social friends SQL schema, service and leaderboard friends scope](../architecture/2026-12-02-social-friends-sql-and-service-1677.md).
