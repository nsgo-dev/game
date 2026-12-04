# Agent Note: One shared deadline for polled test waits

Status: implemented

## Problem

About 140 waits in the root module's tests (`pkg/assets`, `pkg/assets/remote`, `pkg/hostbridge`, `pkg/datatable/datatablewatch`, `pkg/tooling/hotreload`, `pkg/gameui`, `pkg/mcp`, `pkg/online/liveops`, `pkg/online/achievements`, `pkg/online/leaderboard`), plus five in `examples/slidegem` and four in the `rts2d`, `fps3d` and `rpg2d` project templates, gave nsgotest's `App.WaitUntil`, `App.WaitFor` or `App.WaitForGone` a deadline of one second. The deadline is wall-clock time (`nsgotest.go`, `App.WaitUntil`), and the things these tests wait for run on other goroutines: an asset read, a file watcher's poll, a fake portal SDK, a host bridge message. On a loaded runner under `-race`, or on a slow Windows shard, one second is not always enough, and the waits failed now and then with `nsgotest: the condition did not hold after 1s`.

## Decision

`internal/testwait.Deadline` (five seconds, the bound most of the repository's waits already used as a literal) is the deadline for those waits. Every one of them asserts that something does happen and fails the test when it does not, so a longer deadline changes only how long a broken test takes to fail; a passing wait still returns as soon as its condition holds. `examples/slidegem` and the project templates are modules of their own that stay free of the root module's `internal` packages, the templates because `game new` copies them into users' projects, so each has a package-local `waitDeadline` of the same value; a template's embedded copy under `internal/gamecli/_templates/projects` is updated with it, as `TestTemplatesMatchTemplateModules` requires.

A wait whose bound is what the test asserts keeps its own: `TestSavingAnAtlasUpdatesTheRunningGameWithinASecond` (`pkg/tooling/hotreload/dev_test.go`) is issue #454's acceptance that a saved atlas reaches the running game within a second with the watcher's default timing, so its reload wait stays at `time.Second`.

## Alternatives considered

- **Inject a clock into every watcher-driven test, as `hotreload.WithClock` does**: rejected for these waits. The tests that use real 10 to 25 ms poll and debounce intervals wait on a real poll ticker that `WithClock` does not drive, so they would still need a wall-clock deadline; `WithClock` is for tests whose outcome depends on when the debounce window closes.
- **Replace each `time.Second` with the literal `5*time.Second`**: rejected; a named deadline says why the number is there and leaves one place to change it.

## Consequences

- Projects made from the `rts2d`, `fps3d` and `rpg2d` templates inherit the longer deadline in their quit tests.
- The existing `5*time.Second` literals elsewhere are unchanged; a new polled wait should use `testwait.Deadline`.
- `TestSavingAnAtlasUpdatesTheRunningGameWithinASecond` can still fail on an overloaded runner, by design, since its bound is the requirement.

## Verification

- `go tool nsgo test ./internal/testwait ./pkg/assets/... ./pkg/datatable/datatablewatch ./pkg/gameui ./pkg/hostbridge ./pkg/mcp ./pkg/online/achievements ./pkg/online/leaderboard ./pkg/online/liveops ./pkg/tooling/hotreload -- -race -count=5`
- `go tool nsgo test ./examples/slidegem ./template/rts2d/template ./template/fps3d/template ./template/rpg2d/template -- -race -count=5`
- `go tool nsgo test ./internal/gamecli -- -run '^TestTemplatesMatchTemplateModules$'`
