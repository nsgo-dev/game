# Agent Note: Deterministic leaderboard tournament core

Status: implemented

## Problem

Self-hosted leaderboards had no join window, entrant or attempt limits, recurring round model or exactly-once round settlement callback.

## Decision

`selfhost.Tournament` models scheduled and recurring rounds in memory. It atomically admits entrants and, per round, counts attempts and keeps each account's best score. `EndRound` settles every ended round once and in order, tracked as the highest settled round number, and calls `OnRoundEnd` after releasing the lock so the callback may use the tournament; the last round is clipped to the tournament's end. Ranking ties use account ID for deterministic order. Persistence and HTTP adapters can record the settled round number before delivering rewards.

## Alternatives considered

- Encode tournaments as ordinary boards and track attempts externally. That races submissions and makes recurring settlement difficult to make exactly once.
- Add SQL schema and HTTP routes in this first boundary. The existing leaderboard store migrations are separate work, so the lifecycle semantics land independently for adapters to adopt.

## Consequences

Games can test tournament windows and limits without cron jobs. Deployments need a persistence adapter for restart-safe settlement and should connect the callback to their reward system once storage integration lands.
