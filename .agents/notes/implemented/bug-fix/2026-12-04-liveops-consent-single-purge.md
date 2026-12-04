# Agent Note: liveops consent revocation purges once

Status: implemented

## Problem

`TestAnalyticsWithConsentConcurrentRevocationPurgesOnce` (`pkg/online/liveops/consent_test.go`) failed on CI's race detector job with `purges=2, want 1`, and on a Mac under `-race -count=2000` it failed 19 times. `Analytics.allowed` and the manager branch of `Analytics.SetConsent` (`pkg/online/liveops/analytics.go`) read `Consent.Allowed` outside `a.mu` and only then took `a.mu` to set `wasAllowed = true`. A goroutine that read the grant just before another goroutine's `SetConsent(ConsentDenied)` revoked it could set `wasAllowed` again after that call had cleared it and purged, so the next `SetConsent(ConsentDenied)` purged a second time.

## Decision

Read `Consent.Allowed` and record `wasAllowed` under one hold of `a.mu` in both places. While `Analytics.SetConsent` is changing a shared manager, `allowed` also avoids restoring `wasAllowed`, even if it observes the old grant before the manager write completes. A read that happens before the revoking call's final section is then followed by that section, which clears `wasAllowed` and purges once. `Consent` releases its own lock before it calls `OnChange` listeners, and the listener `NewAnalyticsWithConsent` registers is the only path that takes `a.mu` from inside `Consent`, so taking `Consent`'s lock while holding `a.mu` cannot deadlock.

## Alternatives considered

- Dropping the exact count from the test, or accepting two purges: purging twice is harmless for an idempotent provider, but the test documents the contract that a revocation purges once, and a provider that reports or bills purges would see the extra one.
- An atomic flag swapped on revocation: it does not close the window, since the stale read happens before any swap.

## Consequences

`Track` on a manager-backed `Analytics` now takes `a.mu` exclusively for the grant check instead of only when the grant is true; the section is a map lookup under `Consent`'s lock, so the cost is small next to sending an event. Concurrent `SetConsent` transitions own `wasAllowed` until their purge decision completes, preventing a tracking call from rearming a revoked transition.

## Verification

`go tool nsgo test ./pkg/online/liveops/ -- -race` passes, and `-race -count=2000 -run TestAnalyticsWithConsentConcurrentRevocationPurgesOnce` passes 2000 of 2000 with the fix against 1981 of 2000 without it.
