# Agent Note: game-side accounts client

Status: implemented

## Problem

Games had to hand-roll session persistence, concurrent token refresh, Sign in with Apple / mini-program sign-in and linking, Apple credential revocation checks, and guest-to-platform account conflict handling, often storing long-lived credentials in plain `core.Storage` or overwriting a guest's progress on a taken identity.

## Decision

`liveops.Account` implements the game-side client over `accounts.Service`:

- **Keychain boundary**: `NewAccountForScope(cx, opts)` binds `cx.Secrets()` (Apple Keychain / Android Keystore) under `SecretsKey` (default `"session"`), never writing to `core.Storage`. `NewAccount(opts)` accepts any `SecretStore` for headless callers and tests. The linked Sign in with Apple user ID is stored under `<SecretsKey>.apple_user` so the raw session key keeps its plain string format.
- **Single-flight token & optional guest creation**: `Token(ctx)` serializes refresh and (when `AccountOptions.AutoGuest` is true and the account has not signed out) initial `POST /v1/guest` creation behind one waiter per `Account`, guarded by a monotonic generation counter `gen` so a refresh or guest creation that finishes after `SignOut` or a new sign-in is discarded and cannot resurrect the previous session.
- **Platform sign-in and linking**: `SignInWithApple`, `LinkWithApple`, `SignInMiniProgram` and `LinkMiniProgram` marshal NSGo's callback-based `cx.SignInWithApple` and `cx.SignInMiniProgram` through `cx.Post` while respecting both `ctx.Done()` and `cx.Context().Done()` so callers running off the engine goroutine never hang on scope disposal. `AccountOptions.AppleProvider` (default `"apple"`) and `AccountOptions.MiniProgramProvider` (default `string(platform)`) map platforms to `accounts.Service` provider names.
- **Conflict resolution without data loss**: When `POST /v1/link/identity` returns `409 taken`, `LinkIdentity` leaves the active session and keychain untouched, fetches `Current` from `GET /v1/me`, temporarily probes `POST /v1/signin/identity` + `GET /v1/me` to populate `Existing`, and returns `*AccountConflict`. `ResolveConflict(ctx, conflict, choice)` applies `KeepCurrent` (safe zero value; revokes the probe session) or `SwitchToExisting` (persists `Existing`'s session and Apple user ID, updates signals and revokes the previous session), rejecting double resolution with `ErrConflictResolved`. `409 already_linked` maps to `accounts.ErrAlreadyLinked` instead of `*AccountConflict`.
- **Reactive UI and revocation**: On a scope-backed `Account`, `ProfileSignal()`, `CurrentProfile()` and `SignedIn()` read `core.Signal` values updated via `cx.Post` from the latest mutex-protected snapshot so out-of-order posts never regress UI state. `NewAccountForScope` checks `cx.AppleCredentialState` on startup and whenever `cx.Env().Lifecycle()` returns to `LifecycleActive`, signing out locally, deleting keychain entries, revoking the server session asynchronously and firing `OnSignedOut(SignOutAppleRevoked)` when Apple reports `core.AppleCredentialRevoked`. HTTP `401` on refresh fires `OnSignedOut(SignOutSessionRevoked)`; `403 suspended` returns `*accounts.SuspendedError` and retains the session.

## Alternatives considered

- **Storing sessions in `core.Storage`**: rejected because app preferences are readable app data rather than a keychain boundary.
- **Packing session and Apple user ID into a JSON blob under `SecretsKey`**: rejected because existing callers and tests expect `SecretsKey` to hold the raw session secret directly; a sibling `<SecretsKey>.apple_user` key preserves compatibility.
- **Signing out on `core.AppleCredentialNotFound`**: rejected because `nsgotest` defaults unknown users to `AppleCredentialNotFound`, and Apple's revocation signal is `AppleCredentialRevoked`.
- **Deferring `SignInIdentity` until `ResolveConflict(SwitchToExisting)` without probing**: rejected because the conflict dialog needs `Existing`'s profile (ID, email, linked identities) before the player decides whether to discard guest progress.

## Consequences

- Games pass `account.Token` directly to `CloudClientOptions.Token` and other service clients with shared single-flight refresh, audience isolation, and zero keychain boilerplate.
- Platform sheet methods (`SignInWithApple`, `LinkWithApple`, `SignInMiniProgram`, `LinkMiniProgram`) block waiting for `cx.Post` and HTTP I/O, so callers must invoke them off the engine goroutine (documented in Go doc and `docs/{en,zh}/accounts.md`).
- Probing `Existing` on `409 taken` opens a temporary session on `Existing` that is revoked by `KeepCurrent` (and replaced on `SwitchToExisting`); if the caller discards `*AccountConflict` without calling `ResolveConflict`, that probe session remains until revoked or expired.
- Tested under `nsgotest` with an in-process `accounts.Service` (`pkg/online/liveops/account_nsgotest_test.go`) covering restart restoration, single-flight guest creation and refresh across expiry margin, revoked-session sign-out, conflict keep/switch paths, Apple revocation on foreground and startup, mini-program link/sign-in, `CloudClient` integration, and error mappings (`ErrGuestsDisabled`, `ErrAlreadyLinked`, `*accounts.SuspendedError`).
