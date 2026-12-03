# Agent Note: Enforce social group roles in one state machine

Status: implemented

## Problem

Online services had no persistent group model with centralized role, ban, owner, and capacity rules (#1685).

## Decision

`social.DecideMember` holds the group role rules (owner/admin/member/requested/banned roles, open and approval-only joins, member caps, last-owner protection) for every group store, and searches order by a case-folded name key so results are deterministic; [persistent groups](../architecture/2026-12-03-social-groups-store-and-roles-1685.md) records the stores and HTTP API built on it.

## Alternatives considered

- Store groups inside a gameserver room: rejected because a group would vanish when its room closes and could not be searched before a match.
- Put role checks in HTTP handlers: rejected because server-side callers and handlers would diverge.
- Use unordered member maps for search: rejected because result order must be deterministic for paging and tests.

## Consequences

Memory, SQLite and Postgres stores apply the same rules, and server code and HTTP handlers reach them through the same Service calls.
