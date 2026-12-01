# Agent Note: Browser smoke test for the operator console

Status: implemented

## Problem

The operator console had a headless in-process smoke test, but no real browser exercised its CSP, credentialed cross-origin fetches, or session cookies on the configured admin origins.

## Decision

The CI workflow starts a small Go fixture with three admin listeners on separate loopback origins, then runs Chromium through Playwright. The browser loads the embedded console, checks the CSP's script and connect sources, signs in through a cross-origin admin listener with `credentials: include`, and verifies `whoami`. The fixture uses the real admin server and console handler while keeping service data deterministic and local.

## Alternatives considered

Extending the in-process Go smoke test would retain deterministic HTTP coverage but could not execute browser CORS, cookie, CSP, or WebAssembly behavior. A hosted staging service would exercise more production infrastructure but would introduce credentials, network state, and nondeterministic cleanup into CI.

## Consequences

The browser check catches CSP, cross-origin session, cookie, WebAssembly, and service-flow regressions on every relevant change. Its local fixture seeds an account, two cloud-save versions, and a leaderboard entry, then drives suspension, cloud-save restore, leaderboard, and audit pages. Audit files and the helper process are cleaned up when the browser exits.
