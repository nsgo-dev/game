# Agent Note: Wait for the destructive-action dialog to close before the next action

Status: implemented

## Problem

The operator-console smoke test waited for the revoke audit record, then opened the suspend action immediately. The audit file can become visible before the revoke confirmation dialog has finished closing. On a slower Windows runner the next action could therefore be attempted while the previous dialog still covered the player page, causing a timeout while waiting for the next reason field.

## Decision

After the revoke audit record appears, the test waits for `id:confirm-reason` to disappear before pressing the suspend action. This synchronizes the test with the UI state it is about to exercise while leaving the console and service behavior unchanged.

## Alternatives considered

- Increase the timeout. This would make the failure slower and would not establish that the previous dialog had closed.
- Sleep for a fixed duration. A duration would remain sensitive to runner load and would not observe the required UI state.

## Consequences

The smoke test proceeds to the next destructive action only after the revoke confirmation has closed. The audit assertion remains in place, so the test still verifies that the revoke request was recorded.

## Verification

`TestSmokeSignInSuspendAuditRestore` passed ten times normally, three times under the race detector, and the full admin-console web test package passed.
