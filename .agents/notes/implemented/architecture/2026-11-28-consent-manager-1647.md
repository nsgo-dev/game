# Agent Note: purpose-based consent records

Status: implemented

## Problem

Analytics previously stored one bare `"granted"` or `"denied"` string under `liveops.analytics.consent`, with no purpose separation, policy version, timestamp, or source of choice. Players could not allow crash diagnostics while refusing analytics, games could not detect privacy-policy changes or honour opt-out / Global Privacy Control regimes, and `CrashReporter` handed `CaptureState` snapshots and metadata to `Reporter` and `QueueDir` with no consent check.

## Decision

`liveops.Consent` provides one shared, storage-backed consent manager over `core.Storage` (via `ConsentOptions.Storage` or `CoreConsentStorage`) or any `ConsentStorage` text adapter, keyed by `DefaultConsentManagerKey` (`"liveops.consent"`).

- **Declared purposes**: built-ins are `analytics`, `crash`, `personalization`, and `marketing` (`DefaultPurposes()`), and games may declare custom `PurposeSpec` entries via `ConsentOptions.Purposes`. Undeclared purposes fail closed.
- **Regimes, policy versions, and GPC**: `OptIn` (default) denies unanswered purposes; `OptOut` allows unanswered purposes until denied or opted out. Bumping `ConsentOptions.Policy` invalidates answers recorded under older policy versions (`RequiresPrompt`, `RequiresPromptForPolicy`, `NeedsPrompt`), while `Record(p)` keeps the previous metadata readable for audit display. Setting `ConsentOptions.GPC` or calling `ApplyGPC()` opts out every purpose with `RespectsGPC: true` using `ConsentSourceGPC`.
- **Legacy migration**: when the consent manager key is absent (or stores a bare `"granted"`/`"denied"` string), `NewConsentWithOptions` migrates an existing bare value from `DefaultConsentKey` (`"liveops.analytics.consent"`) into `AnalyticsPurpose` with `ConsentSourceMigration` under the active policy version. Unrecognised legacy values fail closed.
- **Liveops wiring**: `NewAnalyticsWithConsent` gates `Track` and `Flush` on a shared `Consent` manager and purpose, triggering `ConsentRevoker.Purge()` on revocation via either `SetConsent` or direct `Consent` mutations (`NewAnalytics` remains source-compatible and maps to `AnalyticsPurpose`). `CrashOptions.Consent` and `ConsentPurpose` gate `CrashReporter.reportPanic` so panics are still recovered (and rethrown when `Rethrow` is true) while `CaptureState`, `QueueDir`, and `Reporter` are skipped without consent.
- **UI**: `gameui.ConsentScreen` and `gameui.ConsentSettingsSection` render first-launch/policy-change prompts and embeddable settings controls (native `View(cx)` and canvas `Widgets()`) directly from `consent.Purposes()`, localized via `*l10n.Catalog` and restylable via `*gameui.Theme`.

## Stored record format

Records are persisted as deterministic, versioned JSON text (`ConsentRecordVersion = 1`):

```json
{
  "version": 1,
  "records": {
    "analytics": {
      "choice": "denied",
      "at": "2026-11-30T10:00:00Z",
      "policy": "2026-11",
      "source": "prompt"
    },
    "crash": {
      "choice": "granted",
      "at": "2026-11-30T10:00:00Z",
      "policy": "2026-11",
      "source": "prompt"
    }
  }
}
```

- `choice` encodes as `"unknown"`, `"granted"`, or `"denied"`, and `UnmarshalJSON` also accepts legacy v1 integer values (`0`, `1`, `2`) for backwards compatibility while rejecting any other value.
- `at` is UTC RFC 3339; `policy` is the active policy version string; `source` is a non-empty origin tag (`"prompt"`, `"settings"`, `"default"`, `"gpc"`, `"migration"`).
- Decoding uses `DisallowUnknownFields()`, requires `io.EOF` after the top-level object, checks `version == 1`, and rejects invalid choices or empty sources on non-unknown answers. Any corrupt payload sets `Corrupt() == true` and fails closed (`Allowed(p) == false`, `RequiresPrompt(p) == true`) under both `OptIn` and `OptOut` without overwriting the stored payload until the player saves new choices.
- Failed storage writes never retain an unpersisted `GrantedChoice` in memory, while revocations (`DeniedChoice` / `UnknownChoice`) still take effect immediately and notify listeners so buffered events purge.

## Alternatives considered

- **One global boolean**: rejected because GDPR/ePrivacy and store disclosures require per-purpose choices so players can allow crash diagnostics while refusing analytics or marketing.
- **Replacing `NewAnalytics` with a breaking signature**: rejected because existing games and tests construct `NewAnalytics(store, key, provider)`; adding `NewAnalyticsWithConsent` and automatic legacy key migration preserves compatibility while giving new callers one shared manager.
- **Allowing `OptOut` defaults when stored JSON is corrupt**: rejected because a corrupted record could hide a prior opt-out; failing closed across every regime guarantees no unconsented collection on storage corruption.
- **Storing date of birth or full policy prose inside the consent record**: rejected because the manager only needs a policy version identifier and purpose choice; age gating stays in `liveops.AgeGate` ([age-gate-1648](2026-11-28-age-gate-1648.md)).

## Consequences

- **Benefits**: Analytics, crash diagnostics, and game-defined features share one strict, auditable consent store with automatic legacy migration, policy-bump re-prompting, GPC support, and ready-made localized `gameui` screens.
- **Costs**: `pkg/gameui` now imports `pkg/online/liveops` for `ConsentScreen` and `ConsentSettingsSection` (no cycle, since `liveops` does not import `gameui`). Apple App Tracking Transparency (ATT) remains out of scope until NSGo exposes a platform ATT API.
