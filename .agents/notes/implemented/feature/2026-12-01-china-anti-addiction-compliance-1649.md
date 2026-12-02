# Agent Note: China NPPA real-name compliance, holiday calendar, and PII redaction

Status: implemented

## Problem

Completing mainland China publishing compliance (#1649) on top of the initial `pkg/online/antiaddiction` policy helpers (see [anti-addiction age and spending rules](../architecture/2026-11-28-antiaddiction-1649.md)) required:

- Persisting real-name verification status and monthly minor spending totals across `MemoryStore`, `sqlitestore`, and `pgstore` without breaking external `accounts.Store` implementations or storing plaintext Chinese Resident IDs / legal names.
- Evaluating Beijing-time play windows and monthly rollovers reliably on mobile/minimal containers without importing `_ "time/tzdata"` (which bloats Android AAB size by ~83 KiB).
- Calling the NPPA real-name verification and batched login/logout reporting APIs in pure Go with zero third-party SDKs and strict PII redaction.
- Blocking capped purchases in `liveops.Purchases` before the platform store sheet opens and providing a lightweight health advisory splash screen in `pkg/gameui`.

## Decision

1. **Fixed UTC+8 Beijing zone**: `antiaddiction` uses `time.FixedZone("CST", 8*3600)` (`BeijingLocation()`) everywhere—`Window`, `Calendar`, `ParseResidentID`, `AgeAt`, `AgeFromYearMonth`, and `MonthKey`. Mainland China abolished DST in 1991, so fixed +08:00 is exact and avoids pulling `time/tzdata` into client binaries such as `examples/caverun`.
2. **Strict versioned YAML holiday/workday calendar**: `antiaddiction.Calendar` (`version: 1`, `holidays`, `workdays`) refuses unknown fields, duplicate keys, invalid/duplicate dates, and dates appearing in both lists. `workdays` overrides default Fri/Sat/Sun play windows for State Council make-up workdays; `LoadCalendarFromRoot` enforces `os.Root` + `fs.ValidPath`.
3. **Pure-Go NPPA subpackage (`pkg/online/antiaddiction/nppa`)**: Kept separate from `pkg/online/antiaddiction` so policy-only callers link no HTTP client. Implements AES-128-GCM payload encryption (12-byte nonce prepended to ciphertext+tag, base64 in `{"data":"..."}`), SHA-256 header+query+body signing (`crypto/subtle.ConstantTimeCompare` in `VerifySignature`), `io.LimitReader` response bounds, `BatchReporter` up to NPPA's 128-record batch limit, and local ISO 7064 Mod 11-2 ID validation before hitting the wire.
4. **Accounts schema v5 and PII minimization**: `sqlstore` upgrades v1/v2/v3/v4 -> v5 in place (v4 is `account_public_profiles` from #2928, which landed first), adding `realname_status`, `realname_birth_year`, `realname_birth_month`, `realname_pi`, `realname_verified_at` to `accounts` and creating `account_monthly_spend(account_id, month, total_fen)`. Plaintext Resident IDs and legal names are never persisted, logged, returned in errors, or exported (`PI` is tagged `json:"-"`). `AgeFromYearMonth` uses a conservative month-boundary check (`currentMonth <= birthMonth` decrements age) so a minor never receives adult access or a higher spending band early.
5. **Backward-compatible `RealNameStore` extension**: `SetRealName`, `CheckAndRecordSpend`, and `MonthlySpend` live on the optional `accounts.RealNameStore` interface implemented by `MemoryStore` and `sqlstore.Store`, preserving 100% compatibility with existing `accounts.Store` implementations (`apidiffcheck` reports zero breaking changes). `CheckAndRecordSpend` locks the account row inside the DB transaction (`FOR UPDATE` on Postgres, `_txlock=immediate` on SQLite) so concurrent requests cannot double-spend past monthly fen caps.
6. **Play-window gating on `Refresh` & `PreCheck` on `Purchases`**: When `AntiAddictionPolicy.EnforcePlayWindow` is set, `RefreshFor` refuses non-`ServiceAudience` tokens outside the minor window (`403 play_window_closed` with `until`) or after guest trial expiry (`403 guest_trial_expired` / `403 realname_required`), while keeping `ServiceAudience` (`"accounts"`) open so players can still submit `POST /v1/me/realname` and inspect `GET /v1/me/compliance`. `liveops.PurchasesOptions` adds `PreCheck` and `PreCheckAsync` consulted before `Buy` and `BuyOffer` open the store sheet. `gameui.HealthAdvisoryScreen` renders the mandatory 4-line "健康游戏忠告", CADPA 8+/12+/16+/18+ badge (or custom `AgeBadgeSlot`), and publishing disclosures using only `core` and `base`.

## Alternatives considered

- **Importing `_ "time/tzdata"` in `pkg/online/antiaddiction`**: Rejected because `examples/caverun` imports `pkg/online/accounts`, which imports `pkg/online/antiaddiction`; embedding `tzdata` would bloat Android/Web binaries by ~83 KiB even though Beijing time is permanently UTC+8.
- **Adding `SetRealName` and `CheckAndRecordSpend` directly to `accounts.Store`**: Rejected because it would break external `accounts.Store` implementations and fail `apidiffcheck` when an optional `RealNameStore` extension interface gives full SQLite, Postgres, and memory support with zero breaking changes.
- **Storing full birth date (including day) or hashed Resident ID**: Rejected because issue #1649 explicitly mandates storing only birth year and month (and NPPA's pseudonymized `PI`) to minimize PII retention; conservative month-boundary age calculation prevents any compliance loophole.

## Consequences

- Games targeting mainland China get a complete, pure-Go compliance stack across `antiaddiction`, `antiaddiction/nppa`, `accounts`, `liveops`, and `gameui` with zero third-party SDKs and zero breaking API changes.
- Operators must update their `calendar.yaml` annually when the State Council publishes the next year's holiday and adjusted workday schedule.
- Any player whose birthday falls in the current calendar month is treated conservatively as the younger age until the first day of the next month (Beijing time).
