# Agent Note: Agent-eval command fallback test on Windows

Status: implemented

## Problem

The command fallback fixture times out on Depot Windows runners while grading the generated project. In a failing run, the vet subprocess reports access denied replacing a file in the external Go cache. A two-minute context also bounds workspace staging, the command, vet, and the headless MCP test together, so the final check can exhaust the remaining time before its test runs.

## Decision

`TestCommandModeUsesEnvFallback` clears `GOCACHEPROG` on Windows so the fixture's subprocesses use Go's native disk cache, as the [phone bridge fixture](2026-11-30-windows-phone-bridge-build-cache.md) does. The test passes its own context to `RunSuite` and sets the agent command budget to two minutes. Grading uses the [evaluation suite's](../feature/2026-11-24-agents-eval-suite.md) default five-minute budget after the command finishes.

## Alternatives considered

- Extend the shared timeout. A cold build would have more time, but a denied external cache write would still fail vet.
- Disable the external cache for all Windows tests. That would address a wider class of cache failures but discard warm cache hits in jobs outside the fixture that reproduced the failure.

## Consequences

The fixture still executes the environment-provided command, vets the generated project, and runs the real MCP checks for a full score. Windows uses its local cache for this fixture and can take longer the first time it compiles a dependency. Other tests and CLI runs continue to take cache settings from their environment.
