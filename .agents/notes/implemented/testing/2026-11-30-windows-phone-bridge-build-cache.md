# Agent Note: Windows phone bridge fixture build cache

Status: implemented

## Problem

The phone bridge integration test intermittently fails on Depot Windows runners when the external Go cache receives access denied while renaming one of its entries. The NSGo command reports a successful WASM build and still exits unsuccessfully. The build and browser also share a two-minute deadline, so a cold build can consume the browser's time before Chromium starts. A Chromium child can also keep a profile journal open briefly after its parent exits on Windows.

## Decision

The Windows fixture build uses Go's native disk cache by clearing the runner's `GOCACHEPROG` setting in the build subprocess. The build has a five-minute deadline. Chromium has its own two-minute deadline starting at launch, with the existing 30-second wait for the bridge registration. The test reaps Chromium before removing its dedicated profile directory and retries removal briefly on Windows sharing and lock violations. Closing the completion channel lets both the test and its cleanup observe process exit.

## Alternatives considered

- Keep the external cache for the fixture and retry the build. A retry preserves warm cache hits, but it repeats an expensive build and can encounter the same rename failure.
- Give the entire integration test a longer deadline. That helps cold builds but leaves the build and browser competing for the same time and does not address the cache error.
- Use the test runner’s default temporary directory cleanup for Chrome. It reports a failure on a transient Windows sharing violation after the browser exits. A bounded, profile-specific retry handles that case and still reports permanent failures.

## Consequences

Windows CI still exercises a real web build and browser session. The fixture can take longer when the native cache is cold. The subprocess setting leaves cache configuration in the other Windows jobs and tests intact.
