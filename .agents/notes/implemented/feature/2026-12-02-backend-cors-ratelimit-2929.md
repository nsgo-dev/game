# Agent Note: CORS and per-client rate limiting for composed backend RPCs

Status: implemented

## Problem

`pkg/online/backend` composes mounted online services and compiled game RPCs (`POST /v1/rpc/{name}`) behind one `http.Handler`, extending [online backend mux](2026-11-28-online-backend-mux.md). While self-hosted services (`accounts`, `cloudsave`, `leaderboard/selfhost`) already enforce `allowedOrigins` CORS via [shared CORS middleware](../bug-fix/2026-11-27-online-accounts-leaderboard-cors.md), `Backend.RPC` routes had no CORS or `OPTIONS` preflight handling, blocking cross-origin web builds from calling game RPCs. In addition, the composed handler had no per-client-address rate limiting or tighter cap on anonymous guest account creation (`POST .../v1/guest`).

## Decision

Add `NewWithOptions(auth, opts Options) (*Backend, error)` alongside the unchanged `New(auth) *Backend` so existing callers remain source- and API-compatible.

### RPC CORS contract

- Register RPCs on an internal `rpcMux` wrapped with `pkg/online/internal/cors.Wrap` (`Methods: POST`, `Headers: Authorization, Content-Type`) and mount that wrapped handler at `/v1/rpc/` on the outer mux.
- Validate `Options.AllowedOrigins` at construction time with `cors.ValidateOrigins` (refusing wildcards, paths, queries, fragments, userinfo, control characters, invalid ports, and duplicates) and clone the slice so post-construction mutation cannot alter policy.
- Mounted service handlers are NOT wrapped by `Backend`'s CORS middleware; each service retains its own CORS headers (`PUT`/`DELETE`/`If-Match`/`ETag` for `cloudsave`, `GET`/`POST`/`DELETE` for `accounts`) with no duplicate `Vary` or `Access-Control-Allow-Origin` headers.
- When a backend rate limiter rejects a request with `429 Too Many Requests` before dispatching to `rpcHandler` or a mounted service, the `429` response sets `Vary: Origin`, and for listed origins sets `Access-Control-Allow-Origin` and `Access-Control-Expose-Headers: Retry-After` so browser `fetch` clients can read both the JSON error body (`{"error":"rate_limited"}`) and `Retry-After`.

### Per-client rate limiting and client IP extraction

- Enforce per-client rate limiting in `Backend.ServeHTTP` using an in-memory GCRA (token-bucket equivalent) limiter backed by a map and `container/heap` min-heap ordered by theoretical arrival time (`tat`), with no background goroutines and `O(log N)` per-request updates.
- CORS preflight requests (`OPTIONS` with non-empty `Origin` and `Access-Control-Request-Method`) bypass rate limiting so browser preflights never consume quota or block the subsequent request.
- `Options.RateLimit` applies to all non-preflight routes. `Options.GuestCreateRateLimit` runs as an independent limiter for guest account creation (`POST` whose cleaned path equals `/v1/guest` or ends with `/v1/guest`, or exact POST paths in `Options.GuestCreatePaths`) so bursts of guest signups can be capped tightly without starving normal RPCs from the same client address.
- Each limiter caps memory at `Options.MaxRateLimitBuckets` (`DefaultMaxRateLimitBuckets = 10_000`). At capacity, expired buckets (`!tat.After(now)`) are popped from the heap first; if still full, the single bucket with the smallest `tat` (closest to refilling) is evicted so random-address floods cannot grow memory unbounded or clear actively exhausted buckets.
- Client addresses default strictly to the canonical peer IP from `r.RemoteAddr` (`net.SplitHostPort` + `netip.Addr.Unmap()`), ignoring `X-Forwarded-For` to prevent spoofing. Only when `Options.TrustedProxies` is configured and the direct peer IP matches a listed IP/CIDR does `clientAddr` walk `X-Forwarded-For` right-to-left, skipping trusted proxy hops and stopping at the rightmost untrusted valid IP (falling back to the peer IP on malformed tokens).
- `Options.Now` injects a clock for deterministic tests; backward wall-clock jumps are clamped to `burst` so a clock step cannot lock out a client longer than `Window`.

## Alternatives considered

1. **Wrap the entire `Backend` mux in one `cors.Wrap`**: simpler wiring. Rejected because mounted services already use `cors.Wrap` with service-specific methods and headers (such as `cloudsave`'s `PUT`, `DELETE`, `If-Match`, `ETag`), so an outer wrapper would intercept preflights with `POST`-only headers and duplicate `Vary` / `Access-Control-Allow-Origin`.
2. **Timestamp-slice sliding window (like `accounts/mail.go`)**: mirrors existing mail rate limiting. Rejected for general HTTP routes because storing `Limit` timestamps per client scales memory linearly with `Limit * MaxRateLimitBuckets`, whereas GCRA stores one `time.Time` per client with `O(log N)` heap eviction.
3. **Trust `X-Forwarded-For` by default**: works out of the box behind proxies. Rejected because any directly reachable server would allow trivial per-request rate-limit bypass by rotating spoofed `X-Forwarded-For` headers.
4. **Charge guest creation against both `GuestCreateRateLimit` and `RateLimit`**: couples both quotas. Rejected because a shared NAT IP hitting the tighter guest-creation cap should not starve authenticated RPCs, and double-checking risks consuming a token from one bucket when the other denies.

## Consequences

- **Benefits**: Web builds on another origin can call composed game RPCs with the exact CORS semantics of the self-hosted services, and self-hosted single-process backends get bounded, race-free, spoofing-resistant per-client rate limiting with tighter guest-creation protection and zero NSGo or goroutine overhead.
- **Costs**: Rate limits are process-local (multi-replica deployments still need shared edge-proxy rate limiting), and deployments behind reverse proxies must explicitly configure `Options.TrustedProxies` to key limits by real client IP rather than proxy IP.
