# Agent Note: Wait for the destructive-action dialog to close before the next action

Status: implemented

## Problem

The operator-console smoke test waited for the revoke audit record, then opened the suspend action immediately. The audit file can become visible before the revoke confirmation dialog has finished closing. On a slower Windows runner the next action could therefore be attempted while the previous dialog still covered the player page, causing a timeout while waiting for the next reason field.

Waiting for the dialog to close was not enough: the test failed again on a Windows runner with the suspend dialog never opening. The audit record is written before the console hears the revoke response; when the response arrives the page sets its notice and reloads the account, and the reload rebuilds the player page's buttons. A press on the suspend button rendered before the reload goes to a view that the reload has just replaced, so it is dropped.

## Decision

After the revoke audit record appears, the test waits for `id:confirm-reason` to disappear before pressing the suspend action. This synchronizes the test with the UI state it is about to exercise while leaving the console and service behavior unchanged. It then waits for the revoke button to disappear, which happens only once the reloaded account shows no open sessions, so the suspend button it presses is the one the reloaded page shows.

## Alternatives considered

- Increase the timeout. This would make the failure slower and would not establish that the previous dialog had closed.
- Sleep for a fixed duration. A duration would remain sensitive to runner load and would not observe the required UI state.

## Consequences

The smoke test proceeds to the next destructive action only after the revoke confirmation has closed and the player page has reloaded. The audit assertion remains in place, so the test still verifies that the revoke request was recorded.

## Verification

`TestSmokeSignInSuspendAuditRestore` passed ten times normally, three times under the race detector, and the full admin-console web test package passed. With the reload wait it passed twenty times under the race detector.
