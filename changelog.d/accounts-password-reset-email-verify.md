### Added

- `online/accounts`: add `Mailer` interface (`Options.Mailer`), `RequestEmailVerification`/`VerifyEmail`, `RequestPasswordReset`/`ResetPassword`, `Account.EmailVerified`, `Config.RequireVerifiedEmail`, `Config.Mail` (`MailConfig` and `SMTPConfig`), per-address rate limiting, timing-equalized password-reset requests, and HTTP routes `/v1/me/email/verify/request`, `/v1/me/email/verify`, `/v1/password/reset/request`, and `/v1/password/reset` (#1651).
- `cmd/accountsd`: add pure-Go SMTP mail delivery (STARTTLS, implicit TLS, or plain local mode with `ACCOUNTS_SMTP_PASSWORD`) and plain-text localized email templates from the config directory (#1651).

### Changed

- `online/accounts`: extend the `Store` interface with `CreateCode`, `Code`, `DeleteCode`, `VerifyEmailCode`, and `ResetPasswordCode`, and add `EmailVerified` to `Account` (#1651).
- `online/accounts/sqlstore`: bump `SchemaVersion` from 2 to 3, adding `accounts.email_verified` and the `account_codes` table with in-place migration from versions 1 and 2 (#1651).
