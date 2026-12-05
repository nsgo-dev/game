# Agent Note: Make the test suite pass on Windows by platform contract, not by skips

Status: implemented

## Problem

The `Test (windows-2025)` job added in [Windows test jobs](2026-11-27-windows-test-jobs.md) has been red on main since it landed: about 50 top-level tests failed. They fall into two kinds. Some are real Windows bugs in shipped code: DLC pack files held open without delete sharing, a leaderboard FileStore whose take-back `Truncate` cannot work on an `O_APPEND` handle, Git stderr warnings parsed as merge state, a disk watcher whose stop does not wait for its scan, extensions on `PATH` named after their `.cmd` suffix, and a smoke playtest that reads a zero frame time under Windows' coarse clock. Others are tests that assert Unix semantics: POSIX permission bits, `chmod 0555` making a folder read-only, Unix error strings, slash-separated paths in messages that print native paths, `file://C:/` URLs, executables without `.exe`, and socket directories under the long `t.TempDir`.

## Decision

Each failure is classified by which layer's contract is authoritative, and the other layer is fixed:

- Where shipped code breaks on Windows, the code is fixed and the test stays as it is: `pkg/assets` opens cache entries with `FILE_SHARE_DELETE` (`dlc_open_windows.go`), `selfhost.FileStore` seeks to the end instead of opening with `O_APPEND`, `runGitExecCtx` returns only stdout from a command that succeeds (both streams on failure, for the message), `stopDiskWatcher` waits for the watch loop to exit, the CLI strips any `PATHEXT` extension when naming a `PATH` extension, and the headless smoke playtest keeps stepping until the clock moves.
- Where a test encodes a Unix-only guarantee, the test asserts what the platform actually promises, with the reason beside the change: mode checks run only off Windows; "read-only folder" save failures make the scene file read-only on Windows, since folders ignore the read-only attribute; missing-file messages come from `os.Stat` of the same path or `errors.Is(err, fs.ErrNotExist)`; path expectations go through `filepath.FromSlash`; file URLs carry a slash before the drive; binaries get `.exe`; socket endpoint directories are made short under `%TEMP%`; process liveness waits on the process handle; tests that delete a project close the editor or stop its watcher first.
- No test is skipped wholesale on Windows. A Windows branch in a test changes how the condition is produced or measured, never whether it is checked.

## Alternatives considered

- **`t.Skip` every failing test on Windows**: gets the job green in one commit, and some of these semantics (POSIX modes) really do not exist there. Rejected because half the failures were real bugs (a mounted DLC pack could never be removed, the Changes panel refused every action, a failed leaderboard save stayed on disk), and a skip would have hidden them along with the Unix-only assertions.
- **Return stderr only when it is not a warning**: keeps `CombinedOutput` for callers that may want stderr. Rejected: Git's warnings are localized and open-ended, and no caller that reads output on success needs stderr.
- **Configure `core.autocrlf=false` in test repositories only**: would silence the line-ending warning in tests while users on Git for Windows, whose installer defaults to `true`, keep hitting the bug.

## Consequences

- **Benefits**: the Windows job tests behavior instead of being ignored as red, and the six production fixes reach Windows users.
- **Costs**: tests carry small `runtime.GOOS == "windows"` branches; each one states why Windows differs, so a reader can tell a platform contract from a workaround.
- **Contract changes callers must keep**: every `runGit` caller gets stdout only on success; `Editor.Close` and `stopDiskWatcher` block until an in-flight project scan finishes (its posts to the scope are non-blocking, so this cannot deadlock).
- **Verification**: the touched packages cross-compile with `GOOS=windows`, pass `go tool nsgo test` on macOS, and the PR's Windows CI run is the proof for Windows itself.
