# Agent Note: anti-addiction age and spending rules

Status: implemented

## Problem

Games targeting mainland China had no shared implementation for minor play windows or age-band spending caps.

## Decision

Add a core-free `antiaddiction` package. `Window` evaluates the Friday-to-Sunday 20:00–21:00 Asia/Shanghai window with a server clock and holiday date set. `SpendLimit` and `SpendAllowed` enforce the statutory age bands and monthly totals.

## Consequences

Account and purchase services can apply deterministic rules without trusting a client clock. Full NPPA real-name verification, YAML holiday/workday calendar loading, `accounts` schema v4 persistence and `Refresh` gating, `liveops.Purchases` pre-checks, and the `gameui` health advisory screen are documented in [China NPPA real-name compliance, holiday calendar, and PII redaction](../feature/2026-12-01-china-anti-addiction-compliance-1649.md).

## Alternatives considered

Using local time from a game client was rejected because it is trivially changed. Embedding a fixed holiday list was rejected because statutory calendars change and need server deployment updates.
