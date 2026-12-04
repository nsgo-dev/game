# Agent Note: Idle template save notices

Status: implemented

## Problem

The idle template silently disabled saving when its slot could not be read and rendered raw save errors in the HUD. Players could lose progress without a clear next step or a support-readable version and slot diagnostic.

## Decision

The idle template stores a structured `saveNotice` signal. It classifies load and write errors with `save.DiagnosticError`, keeps unreadable and future-version slots read-only, and renders a localized notice with a retry action for write failures. Technical details remain collapsed and can be copied with the app version and build. The notice reads its strings through the game's own `g.t`, so it follows `idleLocale` like the HUD: `l10n.TemplateLocale` would map a `zh-CN` device to English because it only trims subtags and never maps a region to a script. Each blocked code gets wording that matches it: `future_version` asks for an update, `corrupt` and `tampered` say the damaged save was kept aside, `missing_migration` says this build cannot upgrade the save, and an unclassified read error says the save was left untouched. Storage-full write errors ask the player to free space. The details show `Version X (build)` only when the app reports a build, and `Version X` otherwise, so support reports never show an invented build number. The notice does not alter the save envelope or storage keys.

## Alternatives considered

- Reuse the raw error string in the existing HUD. This preserves the smallest UI change but exposes storage keys and implementation details and gives players no consistent recovery guidance.
- Add a shared package-level notice widget. This would reduce duplicated view code across templates, but the other templates already own their localized wording and input reset behavior, so introducing a shared abstraction would expand the change beyond the idle slice.

## Consequences

Idle games now tell players when a save is unreadable, newer, damaged or failed to write. Retry and copy-details controls make recovery and support reports possible. The implementation adds one localized view, a classification test covering every diagnostic code the notice distinguishes, a test that a `zh-CN` device reads the notice in Simplified Chinese, and a test that Retry clears the notice after a successful save. Other templates and tutorial examples still have separate save handling and remain outside this slice.
