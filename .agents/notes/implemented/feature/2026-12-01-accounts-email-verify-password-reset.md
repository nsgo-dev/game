# Agent Note: Accounts email verification, password reset, and SMTP delivery

Status: implemented

## Problem

`pkg/online/accounts` previously supported password changes and identity unlinking ([accounts password and unlink](2026-11-28-accounts-password-unlink.md), [atomic last-credential check and session revocation](../bug-fix/2026-11-30-accounts-password-sessions-unlink.md)), but still had no way to verify email ownership or recover a forgotten password. `Register` and `LinkEmail` accepted any well-formed email address without verification, `Profile` carried no verified state, there was no `Mailer` interface or SMTP implementation in `cmd/accountsd`, and no HTTP routes or storage for single-use verification or password-reset codes.

## Decision

Add email verification, password reset, per-address mail rate limiting, and pure-Go SMTP delivery with plain-text localized templates:

- **`Mailer` interface (`pkg/online/accounts/mail.go`)**: `Options.Mailer` accepts `Send(ctx, to, template, data map[string]string) error` with `MailVerifyEmail` (`"verify_email"`) and `MailPasswordReset` (`"password_reset"`). Leaving `Options.Mailer` nil disables both request methods with `ErrMailDisabled` (`503 mail_disabled`). `WithMailLocale` attaches an optional template locale tag to the request context.
- **Single-use hashed codes**: Each verification or reset code is formatted `id.secret` (16 random hex bytes + 32 random base64url bytes), mirroring `Session` secrets. Only `SHA-256(secret)` is stored in `Code.SecretHash` and compared with `subtle.ConstantTimeCompare`. Codes are scoped by `Kind` (`CodeVerifyEmail` vs `CodePasswordReset`) and bound to `(AccountID, Email)` so a code of one purpose can never be replayed for the other.
- **Per-address rate limiting and enumeration defense**: Both `RequestEmailVerification` and `RequestPasswordReset` enforce a bounded in-memory sliding-window rate limit per `(kind, email)` (default 3 requests per `15m`). `RequestPasswordReset` checks the rate limit and generates random code material before looking up the account, treats unknown and suspended accounts identically (returning `nil` / `204` without sending mail), logs and swallows non-context `Mailer.Send` errors so SMTP bounces cannot act as an oracle, and pads response duration to an EWMA of measured send latency (capped at 2s) so unknown addresses take as long as known ones.
- **Argon2id DoS protection on `ResetPassword`**: `ResetPassword` validates password policy and pre-checks the code's existence, kind, constant-time hash, expiry, and account suspension via `Store.Code` before acquiring a hash slot and running Argon2id, then re-verifies and consumes the code atomically in `Store.ResetPasswordCode`.
- **Verified sign-in gate**: `Account` (embedded in `Profile`) gains `EmailVerified bool`. When `Config.RequireVerifiedEmail` is true, `SignInEmail` refuses unverified accounts with `ErrEmailUnverified` (`403 email_unverified`) only after verifying the password and checking suspension, so callers without the password still receive `ErrInvalidCredentials`.

### Schema and store contract

- `Store` gains `CreateCode`, `Code`, `DeleteCode`, `VerifyEmailCode`, and `ResetPasswordCode`, covered by `storetest` (`EmailVerificationCodes`, `PasswordResetCodes`, `ConcurrentCodeConsumption`, `ConcurrentSignInAndPasswordReset`) across `MemoryStore`, `sqlitestore`, and `pgstore`.
- `sqlstore.SchemaVersion` bumps from `2` to `3`. `upgrades[1]` adds `email_verified INTEGER NOT NULL DEFAULT 0` to `accounts` and creates `account_codes (id, account_id, kind, email, secret_hash, created_at, expires_at)` with `ON DELETE CASCADE` and `account_codes_account (account_id)`. Opening a version 1 or 2 database upgrades it in place within the migration transaction.
- `VerifyEmailCode` and `ResetPasswordCode` follow the same per-account row-lock ordering (`lockAccount` with `FOR UPDATE` on Postgres, `_txlock=immediate` on SQLite) as `CreateSession`, `ChangePasswordHash`, and `UnlinkIdentity`. Locking `accounts` first prevents deadlocks, guarantees single-use consumption under concurrent requests, refuses suspended accounts without consuming the code, and makes password-reset session revocation atomic with `CreateSession`.

### Configuration and SMTP templates

- `Config` gains `requireVerifiedEmail` (`bool`, omitted when false) and `mail:` (`MailConfig`: `codeTTL`, `rateLimit`, `rateWindow`, `from`, `smtp`, `templates`, `defaultLocale`). `SMTPConfig` holds `host`, `port` (default 587), `username`, `passwordEnv` (default `ACCOUNTS_SMTP_PASSWORD`, never storing passwords in YAML), and `tls` (`starttls`, `tls`, or `none`, logging a warning for `none` on non-loopback hosts).
- `cmd/accountsd` implements a stdlib-only SMTP `Mailer` (`cmd/accountsd/mailer.go`) supporting STARTTLS, implicit TLS, and plain local mode, RFC 2047 Q-encoding for non-ASCII subjects, and strict CRLF header-injection rejection. Templates are plain text files (`Subject: ...\n\n<body>`) under `<templates>/<locale>/<template>.txt` (defaulting to `<configDir>/mail` with built-in `en` and `zh` defaults when `mail.templates` is unset), pre-parsed at startup with `text/template` (`missingkey=error`) so runtime sends never touch the filesystem.

### HTTP routes and OpenAPI

- Player routes added to `Service.Handler` and [accounts OpenAPI contract](2026-12-01-accounts-openapi.md) (`pkg/online/accounts/openapi.yaml` and `website/public/schemas/accounts-openapi.v1.yaml`):
  - `POST /v1/me/email/verify/request` (bearer `accounts`, optional `{"locale"}` -> `204`)
  - `POST /v1/me/email/verify` (code-authenticated `{"code"}` -> `204`)
  - `POST /v1/password/reset/request` (`{"email", "locale"?}` -> `204`)
  - `POST /v1/password/reset` (`{"code", "newPassword"}` -> `204`)
- `GET /v1/me` includes `emailVerified` in `Profile`; `Export` and operator account payloads include `emailVerified` when true. Wire errors add `invalid_code` (400), `email_unverified` (403), `rate_limited` (429), and `mail_disabled` (503).

## Alternatives considered

- **Calling `Store.SetPasswordHash` followed by `Store.DeleteSessions` on `ResetPassword`**: reuses existing store methods without adding `ResetPasswordCode`. Rejected because two separate calls are not atomic (leaving a sign-in race and a crash window where old sessions survive, the exact defect fixed for `ChangePassword` in [atomic last-credential check and session revocation](../bug-fix/2026-11-30-accounts-password-sessions-unlink.md)) and would still require atomic single-use code consumption.
- **Requiring a bearer token on `POST /v1/me/email/verify`**: keeps all `/v1/me/*` routes bearer-authenticated. Rejected because `Service.VerifyEmail(code)` is intentionally code-only so players can verify from an email link or on a device without an active session (for instance after losing a session when `requireVerifiedEmail: true`), and the 256-bit single-use secret is already a bearer credential.
- **Dispatching `Mailer.Send` asynchronously in a background goroutine for timing equalization**: decouples HTTP latency from SMTP completely. Rejected because synchronous `Service.RequestPasswordReset` callers and tests rely on delivery completing before the method returns, and background goroutines complicate graceful shutdown and error handling; padding against an EWMA of measured send latency equalizes known and unknown timing while keeping `Mailer.Send` synchronous.
- **Storing SMTP credentials in `accounts.yaml`**: simplifies single-file setup. Rejected because human-edited YAML configs are committed and diffed; reading the password from `$ACCOUNTS_SMTP_PASSWORD` (or `passwordEnv`) matches `$ACCOUNTS_POSTGRES_DSN`.

## Consequences

- **Benefits**: Players can verify email addresses, recover forgotten passwords safely without account enumeration or session survival, and receive localized plain-text emails from `accountsd` with zero new third-party dependencies.
- **Costs**: `Store` gains five methods and `sqlstore.SchemaVersion` moves to 3, so third-party `Store` implementations must add the code methods (tested by `storetest.Run`). Per-address mail rate limits live in process memory; multi-node deployments should still place `accountsd` behind a shared reverse-proxy rate limiter.

## Verification

- `storetest` (`MemoryStore`, `sqlitestore` in-memory and file, and `pgstore` when `ACCOUNTS_POSTGRES_DSN` is set) covers `EmailVerificationCodes`, `PasswordResetCodes`, `ConcurrentCodeConsumption`, and `ConcurrentSignInAndPasswordReset`, plus SQLite and Postgres schema upgrades from versions 1 and 2 to version 3.
- `pkg/online/accounts/mail_test.go` verifies code expiry, single-use replay refusal, cross-purpose refusal, unknown-vs-known timing parity with a delayed mailer, per-address rate limiting across known and unknown addresses, `RequireVerifiedEmail`, suspension preservation, session revocation on reset, and secret redaction from logs and store.
- `pkg/online/accounts/openapi_test.go` and `internal/repocheck` verify strict OpenAPI 3.1 contract parity and byte-identical publishing to `website/public/schemas/accounts-openapi.v1.yaml`.
- `cmd/accountsd/mailer_test.go` exercises STARTTLS, implicit TLS, plain local SMTP, AUTH PLAIN, custom localized templates, RFC 2047 subject encoding, CRLF injection refusal, startup validation, and an end-to-end `accountsd serve` flow.
