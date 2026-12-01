# Agent Note: Purchase account tokens and offers

Status: implemented

## Problem

Purchases had no helper to map the service account ID to StoreKit's UUID app-account token and could not pass a signed promotional offer through the liveops wrapper.

## Decision

`accounts.AppAccountToken` derives a stable UUID-shaped token from a validated 32-hex account ID. `Purchases.BuyOffer` forwards a server-signed `core.PromotionalOffer` while preserving ledger, pending, cancellation and verification handling.

## Alternatives considered

Sending the raw account ID would violate StoreKit's UUID contract and expose the service identifier. Reimplementing purchase delivery for offers would duplicate the existing idempotent ledger path.

## Consequences

Games can bind App Store purchases to accounts and use promotional offers. Server-side App Store JWS chain verification, notification handling and promotional offer signing live in `pkg/online/storeverify`; see [App Store JWS verifier trust decisions and notification contract](../architecture/2026-12-01-appstore-storeverify-1642.md).

## Verification

`go tool nsgo check ./pkg/online/accounts ./pkg/online/liveops`, `go tool nsgo test ./pkg/online/accounts ./pkg/online/liveops`, `bun run verify-notes`, and `go run ./tools/changelog check` pass.
