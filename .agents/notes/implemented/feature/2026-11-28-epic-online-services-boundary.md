# Agent Note: Epic Online Services boundary

Status: implemented

## Problem

Games need one asynchronous contract for Epic login, achievements, leaderboards and presence, but EOS is a platform-specific C SDK that is unavailable on most test and non-desktop targets. EOS operations are asynchronous: each call starts a request and its callback fires later from inside `EOS_Platform_Tick`, on the thread that ticks.

## Decision

`pkg/online/eos` exposes a callback-style `Driver` interface and an engine-goroutine `Platform`. Each driver method starts a request and calls its `done` exactly once, normally from `Tick`. `Platform` validates product identifiers and arguments, refuses reporting before login and after `Close`, calls the driver only on the engine goroutine, posts every result to its core scope, and drops results that arrive after `Close`. `ExchangeCodeFromArgs` reads the launcher's `-AUTH_PASSWORD` when `-AUTH_TYPE=exchangecode`. A nil driver yields `ErrUnavailable`. Tests inject a fake that completes requests only from `Tick`, as the SDK does.

## Alternatives considered

Synchronous driver methods taking a `context.Context`, as the first version of this package had, were rejected: a native adapter would have to block the engine goroutine until a callback that only fires from the `Tick` the same goroutine has to call, which deadlocks or forces the adapter to tick on another thread, which the EOS SDK does not allow. Binding the EOS C SDK directly in the shared package was rejected because it would make pure-Go tests and unsupported targets depend on native headers and shared libraries. Reusing `gameservices` was rejected because EOS has exchange-code login and richer leaderboard and presence operations that the generic service cannot represent.

## Consequences

Games can integrate EOS without changing gameplay code when a native adapter is added, and CI can cover login and reporting with a fake. [Epic Online Services purego binding, v3 catalogs and adapters](2026-12-02-epic-online-services-eos.md) builds on this boundary with the desktop purego EOS SDK driver, Developer Authentication Tool login, `FakeDriver`, `game.yaml` config, v3 `epic` catalog keys, and the `achievements`, `leaderboard` and `presence` adapters.
