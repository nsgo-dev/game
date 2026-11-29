# Agent Note: game-side accounts client

Status: implemented

## Problem

Games had to hand-roll session persistence and concurrent token refresh, often storing long-lived credentials in plain preferences.

## Decision

Add `liveops.Account` with a small `SecretStore` adapter, session restoration, single-flight `/v1/refresh`, email sign-in, sign-out, and `ErrSignedOut` handling. The account client keeps the token in memory and writes only the session to the caller's keychain.

## Consequences

Cloud clients can use `Account.Token` directly, and concurrent callers share one refresh request. `NewAccountForScope` adapts `core.Secrets`, and `Register`, `LinkEmail`, `LinkIdentity` and `Profile` use a token for the service's own audience; a linking conflict is an `*AccountConflict` naming the provider. Platform sign-in flows that produce the provider credential remain follow-up work. A refresh that returns after `SignOut` or a new sign-in is discarded, so it cannot restore the previous account.

## Alternatives considered

Storing sessions in `core.Storage` was rejected because it is readable app data rather than a keychain boundary. A global token cache was rejected because games may host multiple account services or test accounts.
