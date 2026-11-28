# Agent Note: Netplay peer budget selection

Status: implemented

## Problem

Replication needed a deterministic primitive for selecting changed entities that fit a peer's byte budget while preserving relevance ordering and fair tie breaks.

## Decision

`SelectBudget` copies and sorts candidates by descending priority, then ascending entity ID, and admits entries while the byte budget permits. Oversized or deferred candidates are skipped without mutating the input slice.

## Alternatives considered

Taking entities in store iteration order makes bandwidth depend on spawn history. Random selection breaks replay and makes loss recovery hard to reason about.

## Consequences

ServerWorld replication can layer per-peer budgets and pending baselines on a deterministic selection primitive. Wire-version changes, full ServerWorld integration, and deferred entity ACK bookkeeping remain follow-up work.
