# Agent Note: Account password changes and identity unlinking

Status: implemented

## Problem

Accounts could link credentials but could not replace an email password or remove an incorrectly linked identity. Store implementations had no atomic identity removal operation, and HTTP clients had no authenticated endpoints for either action.

## Decision

`Store.UnlinkIdentity` removes one provider identity atomically in memory and SQL-backed stores. `Service.ChangePassword` verifies the existing argon2id hash before writing a new hash. `Service.UnlinkIdentity` loads the profile first and refuses to remove the last available sign-in method with `ErrLastCredential`. The authenticated HTTP routes are `POST /v1/password` and `POST /v1/unlink/identity`.

## Alternatives considered

- **Delete identity directly in the service after listing identities**: rejected because concurrent requests could both observe a credential and remove the last one. The store operation keeps deletion atomic, while the service protects the normal path.
- **Accept a new password without the old password**: rejected because this endpoint is bearer-authenticated and a leaked service token must not silently become an account takeover.

## Consequences

Players can recover from a password leak and correct a linked provider without changing the account ID. The service-level last-credential check proved racy and a change left other sessions alive; [atomic last-credential check and session revocation](../bug-fix/2026-11-30-accounts-password-sessions-unlink.md) moves both checks into the store. The last identity-only credential remains protected. Password reset, email verification, and SMTP mail delivery are implemented in [accounts email verification, password reset, and SMTP delivery](2026-12-01-accounts-email-verify-password-reset.md).

## Verification

Service and HTTP tests cover password replacement, old-password rejection, identity unlinking, last-credential refusal and the new routes. Memory, SQLite and Postgres-backed account packages compile and pass their existing tests.
