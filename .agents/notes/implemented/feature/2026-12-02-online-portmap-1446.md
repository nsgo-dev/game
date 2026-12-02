# Agent Note: Native portmap provider (PCP, NAT-PMP, UPnP IGD) and relay fallback

Status: implemented

## Problem

With only the abstract contract in [portmap-contract](./2026-11-29-portmap-contract.md), player-hosted servers (`netplay.NewListenHost`, `UDPServer`, `WebSocketServer`) had no built-in way to open a router port on desktop or mobile. Hosts either had to pay for relay bandwidth for every session or ask players to forward ports by hand. At the same time, web builds (`js/wasm`) cannot speak to LAN routers and must not carry UPnP/SOAP dependencies, and many players sit behind carrier-grade NAT (CGNAT) or corporate firewalls where router port mapping cannot work.

## Decision

`pkg/online/portmap` ships a pure-Go native default provider (`//go:build !js`) installed automatically on non-web targets while `//go:build js` keeps the zero-dependency `ErrUnsupported` stub:

- **Protocol order and bounded timeout**: `Open` applies `DefaultTimeout` (5s) when `ctx` has no deadline and tries **PCP** (RFC 6887), then **NAT-PMP** (RFC 6886), then **UPnP IGD v2/v1** (`WANIPConnection:2`, `WANIPConnection:1`, `WANPPPConnection:1`). A version-0 NAT-PMP answer to PCP or ICMP port-unreachable fails fast into the next protocol; `ErrDoubleNAT` stops immediately; `ErrRefused` is remembered while trying remaining protocols and surfaced over `ErrNoGateway` if none succeed.
- **Dependency split**:
  - **UPnP IGD** uses the maintainer-approved `github.com/huin/goupnp` (`v1.3.1`, BSD-2-Clause, zero new transitive dependencies) in `!js` files only, avoiding a hand-written SSDP/XML/SOAP stack.
  - **PCP and NAT-PMP** are implemented directly in pure Go (`pcp.go`, `natpmp.go`) because each is a tiny fixed-layout UDP wire protocol (~200 LOC total) and keeping them in-tree avoids adding unvetted third-party modules.
  - **Default gateway discovery** is pure Go with zero C: `golang.org/x/net/route` on macOS/iOS/BSD, `/proc/net/route` on Linux, and `iphlpapi.dll` `GetIpForwardTable` via `syscall` on Windows.
- **Double-NAT / CGNAT detection**: External addresses are validated with `isPublicExternalAddr` (rejecting RFC 1918 private, RFC 6598 `100.64.0.0/10` CGNAT, IPv6 ULA, loopback, link-local, multicast, unspecified, and reserved ranges). For NAT-PMP and UPnP IGD the check runs before creating a mapping; for PCP (which returns the external address in the MAP response) a private/CGNAT mapping is immediately deleted with lifetime `0` before returning `ErrDoubleNAT`.
- **Background renewal and cleanup**: Native mappings run a background renewal goroutine at half the granted lease lifetime (with exponential retry backoff on transient errors), serialize `Renew` and `Close` so a concurrent renewal can never recreate a closed mapping, delete the mapping idempotently on `Close`, and register active mappings for `CloseAll()` during graceful shutdown (while router lease lifetimes bound leaked mappings on abrupt exit).
- **Relay stays the default fallback**: `netplay.RelayTransport` remains the documented default connectivity path for peer-to-peer and browser sessions. `portmap` is an opportunistic direct-path optimization for native player-hosted servers; every failure mode (`ErrNoGateway`, `ErrRefused`, `ErrDoubleNAT`, `ErrUnsupported`) routes cleanly back to `RelayTransport`.

## Alternatives considered

- **Hand-writing UPnP SSDP and SOAP XML parsing**: avoids a third-party dependency, but UPnP IGD has numerous router quirks (nested WAN devices, XML namespaces, SOAP fault formats, IGD v1/v2/PPP variants) that `github.com/huin/goupnp` already handles under BSD-2-Clause with no extra transitive modules.
- **Adding third-party NAT-PMP / PCP libraries**: saves a few hundred lines of binary encoding, but existing Go libraries either lack PCP (RFC 6887), lack `context.Context` cancellation, or bring unmaintained dependencies. Writing the small RFC 6886 / RFC 6887 UDP encoders directly gives full control over nonce tracking, version-0 fallback, timeout budgets, and loopback testing.
- **Making direct port-mapped hosting the sole connection path (or building WebRTC/STUN)**: eliminates relay infrastructure for some hosts, but fails behind symmetric NATs, mobile CGNAT (`100.64.0.0/10`), locked-down routers, and browser targets. Keeping `RelayTransport` as the reliable default ensures every player can still connect.
- **Installing a global `signal.Notify` handler in `init()` for process-exit cleanup**: would automatically trap `SIGINT`/`SIGTERM`, but hijacks signal handling from `gameserver.Drain` and user shutdown loops. Providing `CloseAll()` plus bounded lease lifetimes avoids hidden global side effects.

## Consequences

- **Benefits**: Desktop and mobile player-hosted servers can accept direct internet connections without manual router configuration, saving relay bandwidth whenever the host's router allows mapping and has a public WAN IP; web builds stay slim with zero `goupnp` or socket imports.
- **Costs**: Adds `github.com/huin/goupnp v1.3.1` to `go.mod` for native builds; mobile apps must request `core.PermissionLocalNetwork` on iOS/Android for LAN gateway access; callers that want process-exit cleanup beyond `defer m.Close()` must call `portmap.CloseAll()` in their shutdown path.
- **Verification**: Loopback UDP and HTTP tests under `-race` cover fake PCP, NAT-PMP, and UPnP IGD v2/v1/PPP gateways (map, manual and background renew, idempotent close, `CloseAll`, refused, CGNAT/private double-NAT cleanup, protocol fallback order, bounded timeout, and concurrent renew/close); `go tool nsgo check -target web` and `GOOS=js GOARCH=wasm go list -deps` verify `goupnp` is excluded from web builds.
