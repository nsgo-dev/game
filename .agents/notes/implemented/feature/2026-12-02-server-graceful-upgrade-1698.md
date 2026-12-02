# Agent Note: Zero-downtime dedicated server restarts via inherited listeners and ready pipe

Status: implemented

## Problem

Single-host and bare-metal dedicated servers need to deploy a new binary without refusing incoming WebSocket players during a port-rebinding gap and without kicking players whose matches are still running (#1698). The earlier transport slice ([Serve WebSocket sessions on caller-owned listeners](2026-11-28-netplay-inherited-listener.md)) added `netplay.ServeWebSocket` and `WebSocketServer.StopAccepting`, but left TLS/Origin options on caller-owned listeners, caller-owned UDP `net.PacketConn` construction, descriptor inheritance (parent-to-child and systemd `LISTEN_FDS`), child readiness signaling, and `SIGUSR2` wiring in `examples/dedicatedserver` unimplemented.

## Decision

Complete #1698 across `pkg/online/netplay`, `pkg/online/gameserver`, and `examples/dedicatedserver` without breaking any existing exported signature:

- **`pkg/online/netplay`**:
  - Keep `ServeWebSocket(ln, serverID, auth)` unchanged and add `WebSocketOptions{TLS, AllowedOrigins}` plus `ServeWebSocketWith(ln, serverID, auth, opt)` so callers can serve `wss://` and Origin allow-lists while holding the underlying `*net.TCPListener` for descriptor handoff.
  - Add `NewUDPServer(conn net.PacketConn, serverID PeerID, auth Auth) (*UDPServer, error)` for caller-owned UDP sockets (taking ownership of `conn` and defaulting `serverID == 0` to `1`), while keeping UDP out of cross-process socket handoff.
- **`pkg/online/gameserver`**:
  - Add `Handoff{Listeners, Ready, Executable, Args, Env, Dir}`, `Inherited(name) (net.Listener, bool)`, `(*Handoff).SignalReady(ctx)`, `(*Handoff).Upgrade(ctx)`, `ErrUpgradeUnsupported`, and `ErrUpgradeInProgress`.
  - Keep Unix implementation in `handoff_unix.go` (`//go:build unix`) using pure Go (`syscall`, `os`, `net`) with zero CGo and zero `init()` hooks, and a stub in `handoff_other.go` (`//go:build !unix`) where `Inherited` returns `(nil, false)` and `Upgrade` returns `ErrUpgradeUnsupported`.
- **`examples/dedicatedserver`**:
  - Claim `"ws"` (falling back to unnamed `""` for simple systemd `.socket` units) and `"health"` via `gameserver.Inherited` before falling back to `net.Listen`.
  - Signal readiness via `handoff.SignalReady` after listeners, health, admin, and `Runner` have started.
  - Handle `SIGUSR2` on Unix (`upgrade_unix.go` / `upgrade_other.go`): run `handoff.Upgrade(upCtx)`; on error, log and keep serving untouched; on success, call `wsSrv.StopAccepting()`, close the old process's `healthServer` so probes hit only the replacement, and run `gameserver.Drain.Run` so live WebSocket clients finish their rooms before the old process exits.

## Handoff protocol

- **Descriptor layout**: `Upgrade` sorts `Handoff.Listeners` keys deterministically, duplicates each listener via `File() (*os.File, error)`, creates a ready pipe (`os.Pipe`), and passes fds starting at fd 3: `3 .. 3+N-1` are the sorted listeners and `3+N` is the write end of the ready pipe.
- **Preserving `O_NONBLOCK`**: `Upgrade` starts the child with `syscall.StartProcess` and reads each duplicated `*os.File`'s fd through `SyscallConn().Control` rather than `exec.Cmd.ExtraFiles` / `os.StartProcess`. `os.StartProcess` calls `(*os.File).Fd()`, which clears `O_NONBLOCK` on the shared kernel open file description and can deadlock an active `Accept` / `Close` on the parent's `*net.TCPListener` (observed directly on Darwin when a failed child left the parent closing or accepting).
- **Environment variables**: `Upgrade` strips any stale `NSGO_HANDOFF_*` and `LISTEN_*` variables from the child environment and sets:
  - `NSGO_HANDOFF_PPID`: decimal parent PID, checked against `os.Getppid()` in the child so leaked env vars never confuse unrelated descendants.
  - `NSGO_HANDOFF_FDS`: comma-separated sorted listener names matching fds `3 .. 3+N-1` (names must be non-empty and must not contain `,`, `:`, `=`, `\r`, `\n`, or NUL).
  - `NSGO_HANDOFF_READY_FD`: decimal fd number (`3+N`) of the ready pipe's write end.
- **Systemd socket activation**: when `NSGO_HANDOFF_PPID` is absent or does not match `os.Getppid()`, `Inherited` checks `LISTEN_PID == os.Getpid()`, `LISTEN_FDS` (`1..1024`), and `LISTEN_FDNAMES` (colon-separated names for fds `3 .. 3+N-1`; when `LISTEN_FDS == 1` and `LISTEN_FDNAMES` is empty, `Inherited("")` claims fd 3).
- **FD hygiene**: on first lazy initialization (inside `Inherited` or `SignalReady`), every inherited descriptor gets `FD_CLOEXEC` via `syscall.CloseOnExec`, and the protocol env vars are unset. `Inherited(name)` removes the entry on first claim, wraps it with `net.FileListener`, and closes the original raw fd so each descriptor is claimed at most once. `SignalReady` closes any remaining unclaimed inherited fds before writing `"ready\n"` to `NSGO_HANDOFF_READY_FD` and closing it.
- **Failure handling**: if the child exits before writing `"ready\n"`, closes the ready pipe without sending `"ready\n"`, or fails to signal ready before `ctx` expires, `Upgrade` closes the read end, kills and reaps the child if still alive, and returns an error while leaving all parent listeners untouched and serving.

## Alternatives considered

- **Use `exec.Cmd` with `ExtraFiles`**: simpler than `syscall.StartProcess`, but `os.StartProcess` calls `(*os.File).Fd()` on every `ExtraFile`, clearing `O_NONBLOCK` on the shared socket description and deadlocking `(*net.TCPListener).Close()` against an active `Accept()` goroutine. Rejected because parent listeners must stay non-blocking throughout both successful and failed upgrades.
- **Change `ServeWebSocket` in place to take `WebSocketOptions`**: matches the original issue sketch, but `ServeWebSocket(ln, serverID, auth)` was already shipped in `pkg/online/netplay` and changing its signature breaks `apidiffcheck`. Adding `ServeWebSocketWith` preserves backward compatibility and matches `DialWebSocketWith` / `DialUDPWith`.
- **Share UDP sockets via `SO_REUSEPORT` or descriptor handoff**: two processes reading one UDP socket split incoming datagrams at random, breaking Noise NK handshakes and AEAD session state. Rejected; UDP servers start on a fresh port and route new rooms through the matchmaker or server directory while the old process drains.
- **Parse inherited descriptors in `init()`**: eager parsing would mutate process environment variables and close/configure fds merely by importing `gameserver`. Rejected in favor of lazy initialization on the first call to `Inherited` or `SignalReady`.

## Consequences

- **Benefits**: Unix dedicated servers can roll out new binaries on bare metal or single VMs with zero refused WebSocket connections, existing rooms finish cleanly on the old process, failed children never disrupt live traffic, systemd socket activation works out of the box, and `apidiffcheck` stays free of breaking changes.
- **Costs**: Session resume secrets remain in process memory so clients of the old process cannot resume into the new one (they play out their room on the old process or reconnect as new peers); UDP deployments still require multi-port routing; Windows and WebAssembly do not support in-place descriptor upgrades (`ErrUpgradeUnsupported`).

## Verification

- `pkg/online/netplay/ws_handoff_test.go`: tests `ServeWebSocketWith` (TLS, allowed/disallowed/malformed origins, `StopAccepting`, `Close`) and `NewUDPServer` (caller `PacketConn`, default server ID, nil/invalid key rejection, bidirectional traffic, `Close` ownership).
- `pkg/online/gameserver/handoff_unix_internal_test.go` and `handoff_unix_test.go`: tests env parsing, systemd named and unnamed activation via real subprocesses, continuous WebSocket dialing with zero refusals across `Upgrade` + `StopAccepting` + `Drain.Run` while an old client finishes its room, failed child exit/timeout/closed-pipe recovery leaving parent serving, validation, and concurrent `ErrUpgradeInProgress`.
- `examples/dedicatedserver/upgrade_unix_test.go`: sends real `SIGUSR2` to `dedicatedserver`, verifies zero-downtime WebSocket and health handoff while an old room drains to exit, and verifies a failed upgrade keeps serving.
- Cross-target checks: native + `-target web` via `go tool nsgo check`, Windows cross-build via `GOOS=windows`, race tests (`GOFLAGS=-race`), `staticcheck`, `apidiffcheck`, `changelog check`, `verify-notes`, and `internal/repocheck`.
