# Agent Note: Serve WebSocket sessions on caller-owned listeners

Status: implemented

## Problem

Dedicated servers could only bind WebSockets by address, so a replacement process could not serve on a listener inherited from a parent process or systemd while the old process drained its existing sessions, and every deploy on a single host refused new players for the time between the old process closing its port and the new one binding it (#1698).

## Decision

`netplay.ServeWebSocket` takes a caller-opened `net.Listener` and starts the same session machinery as `ListenWebSocket`; the server takes ownership of the listener, and wss:// is the caller wrapping it with `tls.NewListener`. `WebSocketServer.StopAccepting` closes only the listener, leaving connected sessions, their inbox and their outboxes alive until `Close`. The listener is closed once through a `sync.Once`, so `Close` after `StopAccepting` does not report the second close's "use of closed network connection". UDP stays address-owned because two readers cannot safely share one datagram socket.

This is the transport slice of #1698. Inheriting descriptors (parent fd passing, systemd `LISTEN_FDS`), the child's ready signal, `SIGUSR2` handling in `examples/dedicatedserver`, `ServeWebSocketWith`, and caller-supplied `net.PacketConn` via `NewUDPServer` are implemented in [Zero-downtime dedicated server restarts via inherited listeners and ready pipe](2026-12-02-server-graceful-upgrade-1698.md).

## Alternatives considered

- Add `SO_REUSEPORT` and let both processes bind: rejected because UDP delivery would split datagrams and TCP behavior differs by platform.
- Close the whole server on handoff: rejected because it drops existing sessions instead of allowing a drain.
- Leave the listener owned by the caller and never close it in `Close`: rejected because every other constructor's `Close` frees the port, and a caller that keeps a copy of the descriptor (`(*net.TCPListener).File`) still has its own.

## Consequences

Systemd socket activation and parent/child file-descriptor handoff can use the WebSocket transport without a rebinding gap. Clients of the old process cannot resume into the new one, because session secrets live in process memory; they reconnect as new peers.

## Verification

`pkg/online/netplay/ws_handoff_test.go` connects a client to a server on a caller-opened listener, calls `StopAccepting`, and checks that a new dial is refused, that the connected client still exchanges packets both ways, that the server ID defaults to 1, and that `Close` afterwards returns nil.
