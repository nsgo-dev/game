# Agent Note: Social chat channels

Status: implemented

## Problem

Social messages had no channel IDs, bounded content, history, edit/delete policy or pre-send moderation hook.

## Decision

`social.Chat` stores channel-scoped messages with canonical room/group/DM IDs, bounded JSON content, history paging, sender-authorized edits/deletes, group membership checks, bidirectional DM block checks and a `BeforeSend` hook.

## Alternatives considered

Reusing match packets would lose history and make moderation impossible outside a match. A transport-specific implementation would prevent HTTP history and SQL adapters.

## Consequences

The in-memory core provides message semantics for realtime and persistence adapters. SQL persistence, reports, typing/read events and transport adapters remain service policies.
