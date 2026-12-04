# Agent Note: Windows headless browser job object

Status: implemented

## Problem

`TestPhoneWebBuildPlayModeBridgeHeadlessBrowserIntegration` failed on a Depot Windows runner on 2026-12-04 with `end headless browser: browser process 5044 did not exit: event 0x102`. Its teardown found Chromium's processes by their parent's ID and creation time in a process snapshot, terminated each, and failed the test unless every one exited within 30 seconds. The profile was then removed without error, so the process that stayed held none of its files.

Finding a process tree by snapshot races with the tree: a process can start, exit, or have its ID reused between the snapshot and opening it, so the tracked set is a guess. And a process the kernel has been told to terminate runs no more user code, but a thread blocked in a driver can hold its exit back. The log does not say which process 5044 was or which of the two happened; failing the test for that reports nothing about the bridge under test.

## Decision

On Windows the test starts Chromium suspended (`CREATE_SUSPENDED`), puts it in a new job object with `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`, and only then resumes it, so every process it starts, directly or not, is in the job from its first instruction. The job does not allow breaking away, so no member can leave it. Teardown calls `TerminateJobObject` and polls the job's active process count until it reaches zero. If a member is still exiting after 30 seconds, the test logs the job's remaining process IDs and image names and goes on; removing the profile, which retries sharing and lock violations for six seconds, still fails the test if a process holds files there. Closing the job in a cleanup kills anything left in it, so no browser process outlives the test even when it fails or is killed. The job and thread calls go through `syscall.NewLazyDLL("kernel32.dll")` (`pkg/editor/editormcp/phone_browser_windows_test.go`).

Outside Windows nothing changes: the test stops Chromium with SIGTERM, Chromium shuts its own processes down, and it kills `chrome` if it has not exited six seconds later.

This takes over the browser teardown from [Windows phone bridge fixture build cache](2026-11-30-windows-phone-bridge-build-cache.md), which keeps the build cache and deadline decisions.

## Alternatives considered

- Keep the snapshot walk and lengthen its 30-second wait. That keeps the race on the tracked set and turns a stuck but harmless exit into a slower failure.
- Assign Chromium to the job after starting it normally. That needs no thread resume, but `chrome.exe` can start its crashpad handler and other children before the assignment, and those stay outside the job.
- Close Chromium through the DevTools protocol (`Browser.close`) before terminating it. A graceful shutdown lets its processes close their files themselves, but the module has no WebSocket client and the protocol is not something to write by hand; adding a dependency for one test's teardown was not worth it while the job ends every process anyway.
- Use `golang.org/x/sys/windows`, which wraps the job calls. It is only an indirect requirement of the module; the handful of calls through package syscall keep the test's imports as they are.

## Consequences

The tracked processes are exactly Chromium's, and none survives the test process. A Chromium process stuck in its exit no longer fails the test unless it keeps the profile from being removed, and the log names it when it happens. The Windows helper is longer than the snapshot walk, with job and thread structures declared in the test; a future Chromium that needs to break away from jobs would fail to start its children in this test rather than escape it.
