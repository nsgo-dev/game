# Agent Note: Agent-eval tests' Go cache on Windows

Status: implemented

## Problem

The command fallback fixture timed out on Depot Windows runners while grading the generated project. In a failing run, the vet subprocess reports access denied replacing a file in the external Go cache. A two-minute context also bounded workspace staging, the command, vet, and the headless MCP test together, so the final check could exhaust the remaining time before its test ran.

Clearing `GOCACHEPROG` in that one test then split the package across two cache backends. Every agent-eval test that grades a workspace builds the same `add-menu` fixture, and until then the command fallback test was the first to build it through the external cache, warming it for the tests after it. With that test on the native cache, `TestAgentModeAnthropicEndToEnd` became the first to build the fixture through the external cache, and it builds inside its agent's two-minute budget, because its mock agent runs `go tool nsgo check` with `run_command`. In run 46654043881 the fallback test took 1m53s on the cold native cache, and the Anthropic test failed after 2m46s with "run_command tool did not scrub secrets or pass nsgo check": the two-minute agent budget plus grading, so the command was cut off before it printed its success marker. In the pull request's next run the Anthropic test passed in 38s on Windows against about 4s on Linux and macOS, where both tests share one cache.

## Decision

`TestMain` in the agent-eval package clears `GOCACHEPROG` on Windows before any test runs, so every fixture subprocess (the agent's `run_command`, the grader's vet, and the MCP verification test) uses Go's native disk cache, as the [phone bridge fixture](2026-11-30-windows-phone-bridge-build-cache.md) does. The first test that grades a workspace pays the cold build, and the tests after it, including the agent-mode tests that build inside their agent budget, reuse it. The command fallback test passes its own context to `RunSuite` and sets the agent command budget to two minutes; grading uses the [evaluation suite's](../feature/2026-11-24-agents-eval-suite.md) default five-minute budget after the command finishes.

When the Anthropic end-to-end test's command does not report success, its failure message includes the last tool results the mock agent received, so a timeout and a failed check can be told apart from the log.

## Alternatives considered

- Extend the agent budgets. A cold build would have more time, but a denied external cache write would still fail vet, and the tests would keep depending on which of them reaches each cache first.
- Clear the external cache only in each test that builds the fixture. That is the same behavior with the setting repeated in every such test, and a new test that forgets it splits the cache again.
- Disable the external cache for all Windows tests. That would address a wider class of cache failures but discard warm cache hits in jobs outside the fixture that reproduced the failure.

## Consequences

The fixtures still execute the agent's commands, vet the generated project, and run the real MCP checks for a full score. Windows uses its local cache for this package, so its first grading test can take longer the first time it compiles a dependency; the agent-mode tests no longer pay that cost inside their agent budget when the whole package runs. Running one agent-mode test alone on a cold Windows cache still builds inside its agent budget. Other packages, tests, and CLI runs continue to take cache settings from their environment.
