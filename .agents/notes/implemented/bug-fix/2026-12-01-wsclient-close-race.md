# Agent Note: WebSocket client Close after the read loop closed the connection

Status: implemented

## Problem

`TestClientCloseCarriesCodeAndReason` failed on Windows CI with `Close: close tcp ...: use of closed network connection` (#2729). On native targets `Client.Close` writes its close frame and then closes the socket, but the read loop (`readLoop` in `pkg/online/wsclient/ws_native.go`) closes the same socket when the server answers the close frame or drops the connection. When the read loop gets there first, `Close`'s own `net.Conn.Close` returns `net.ErrClosed`, and `Close` reported a completed close as a failure. The race exists on every native platform; Windows' socket timing made it show up in CI, and a connection wrapper that closes itself right after the close frame is written reproduces it on macOS.

## Decision

`Client.Close` closes the socket through `closeConn`, which treats `net.ErrClosed` as success, because the socket is closed as `Close` wants, and still returns every other error from closing it. This is the same rule `netplay.WebSocketTransport.Close` adopted for the same race in 40731c14d. `TestCloseAfterReadLoopClosedTheConnection` drives `Client.Close` over a real TCP connection that is closed as soon as the close frame is written, so it fails deterministically without the fix; `TestCloseConnReportsOtherErrors` pins that other errors still surface. The `Close` behavior of the client as a whole is described in [the wsclient feature note](../feature/2026-11-27-wsclient-plain-websocket.md).

## Alternatives considered

- Make the test wait for the server's close reply before asserting: it would hide the race in one test while callers of `Close` keep seeing a spurious error whenever the server answers quickly, which is the normal RFC 6455 closing handshake.
- Have `Close` and the read loop agree on who closes the socket (a shared `sync.Once` or a flag under the mutex): it removes the double close, but adds coordination between the two paths for an outcome that `net.ErrClosed` already identifies exactly, and diverges from how netplay handles the same race.
- Ignore every error from closing the socket: this would also hide genuine transport failures, so only `net.ErrClosed` is treated as success.

## Consequences

`Close` returns nil after a completed closing handshake regardless of which side closed the socket first, on every native platform. Other errors from closing the socket remain visible to callers. The web build is unaffected: the browser owns the socket there.
