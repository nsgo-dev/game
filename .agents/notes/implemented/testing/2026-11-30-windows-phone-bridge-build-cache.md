# Agent Note: Windows phone bridge fixture build cache

Status: implemented

## Problem

The phone bridge integration test intermittently fails on Depot Windows runners when the external Go cache receives access denied while renaming one of its entries. The NSGo command reports a successful WASM build and still exits unsuccessfully. The build and browser also share a two-minute deadline, so a cold build can consume the browser's time before Chromium starts. A Chromium child can also keep a profile journal open briefly after its parent exits on Windows.

The six-second retry was still not enough on a later Windows run: the profile's `No_Vary_Search` journal stayed open for the whole window. On Windows the test stopped Chromium with `Process.Kill`, which ends only `chrome.exe`; its network and GPU processes are separate processes that keep running with the profile's files open, so no retry window is reliably long enough.

## Decision

The Windows fixture build uses Go's native disk cache by clearing the runner's `GOCACHEPROG` setting in the build subprocess. The build has a five-minute deadline. Chromium has its own two-minute deadline starting at launch, with the existing 30-second wait for the bridge registration. On Windows the test stops Chromium with `taskkill /T /F`, which ends `chrome.exe` and every process it started, falling back to `Process.Kill` if taskkill fails. The test reaps Chromium before removing its dedicated profile directory and retries removal briefly on Windows sharing and lock violations. Closing the completion channel lets both the test and its cleanup observe process exit.

## Alternatives considered

- Keep the external cache for the fixture and retry the build. A retry preserves warm cache hits, but it repeats an expensive build and can encounter the same rename failure.
- Give the entire integration test a longer deadline. That helps cold builds but leaves the build and browser competing for the same time and does not address the cache error.
- Lengthen the removal retry. Chromium's child processes do not exit on their own when their parent is killed, so a longer wait only delays the same failure.
- Put Chromium in a Windows job object that kills its members on close. That needs job object calls through syscall in the test for what one taskkill call already does.
- Use the test runner’s default temporary directory cleanup for Chrome. It reports a failure on a transient Windows sharing violation after the browser exits. A bounded, profile-specific retry handles that case and still reports permanent failures.

## Consequences

Windows CI still exercises a real web build and browser session. The fixture can take longer when the native cache is cold. The subprocess setting leaves cache configuration in the other Windows jobs and tests intact.
