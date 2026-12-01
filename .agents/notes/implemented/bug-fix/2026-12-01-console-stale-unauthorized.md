# Agent Note: A late 401 only signs the console out of the session it answered

Status: implemented

## Problem

`app.run` in `pkg/online/admin/console/internal/web/main.go` cleared a service's identity on any 401 that was not an answer to the sign-in call. When the console loads, `start` asks every service who is signed in; on a page without a session each of those calls answers 401. If one of those answers is delivered after the operator has signed in to that service, it cleared the new session's identity: the service's pages left the navigation and the console behaved as signed out of it, while the session itself was still valid. `TestSmokeViewerSeesNoActions` failed on a Windows runner this way, with the leaderboard page's entry missing from the navigation after `signIn` had seen it.

## Decision

`run` records the identity it sent the call with and clears the service's identity on a 401 only while the console still holds that same identity. A 401 to a call made without a session, or with a session the console has since replaced, answers a session the console no longer uses. `TestStaleUnauthorizedKeepsNewerSession` holds the leaderboard's first whoami answer until the console has signed in, then delivers it and checks that the leaderboard page stays reachable.

## Alternatives considered

- Wait in the console for the load-time whoami answers before allowing sign-in: rejected because a slow service would block signing in to every other one, and it would not cover other calls made before a later sign-in.
- Count a generation per service instead of comparing identities: rejected because the identity pointer already changes on every sign-in and sign-out, so a counter would duplicate it.
- Fix only the smoke test by waiting for the whoami answers before signing in: rejected because the race is in the console and a slow network reproduces it in a browser.

## Consequences

A late 401 from before a sign-in is ignored, and a 401 to a call made with the current session signs the console out of that service as before. The embedded build in `pkg/online/admin/console/dist` is regenerated with the change, and `dist.inputs` records it.
