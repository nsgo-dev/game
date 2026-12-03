# Agent Note: Self-hosted leaderboard client with fetch transport on js/wasm

Status: implemented

## Problem

`pkg/online/leaderboard/selfhost` shipped the server side (`Service.Handler` and `openapi.yaml`) without a game-side client, forcing every game to hand-write JSON requests, bearer token wiring, path escaping and error decoding. On `js/wasm`, importing `net/http` (or importing `pkg/online/leaderboard/selfhost`, which depends on `net/http`, YAML, `admin` and `authtoken`) pulls the Go HTTP and TLS stack into `.wasm` bundles and adds several MiB to web builds. `pkg/online/leaderboard` also had no provider wired to the self-hosted service.

## Decision

Add a standalone game-side client package at `pkg/online/leaderboard/selfhost/client` that covers the player HTTP API (`Boards`, `Submit` with subscore, metadata and server proof, `Top`, `Around`, `Rank` and `Friends`) without importing `pkg/online/leaderboard/selfhost` or NSGo, and optionally wire it into `pkg/online/leaderboard` via `ProviderSelfHost`, `Board.SelfHost` and `WithSelfHost`.

### Transport split and `js/wasm` contract

- `Transport` (`Do(ctx context.Context, req Request, maxBytes int64) (Response, error)`) uses plain stdlib types (`string`, `[]byte`, `map[string]string`), never `net/http` types.
- Native builds (`//go:build !js || !wasm` in `transport_native.go`) default to `HTTPTransport(nil)` backed by a shallow copy of `http.DefaultClient` with redirects refused (`http.ErrUseLastResponse`) and `io.LimitReader(resp.Body, maxBytes+1)` enforcing `ErrResponseTooLarge`.
- Web builds (`//go:build js && wasm` in `transport_js.go`) default to a browser `fetch` transport over `syscall/js` with **zero `net/http`, `net`, or `crypto/tls` imports**. It sets `redirect: "manual"` and `cache: "no-store"`, wires `AbortController` to `ctx.Done()`, checks `Content-Length`, streams `Response.body.getReader()` with immediate cancellation past `maxBytes` (falling back to `arrayBuffer()` when `body` is absent), and releases every `js.Func` callback once via `sync.Once` on promise settlement (including post-abort rejections) so no callback leaks or fires after release.
- Client requests send only `Authorization: Bearer <token>` (and `Content-Type: application/json` for POST bodies), matching the CORS header allowlist configured in [online accounts/leaderboard CORS](../bug-fix/2026-11-27-online-accounts-leaderboard-cors.md).
- Base URL validation uses `net/netip.ParseAddr` (not `net.ParseIP`) so loopback `http://` checks never pull in `net`; non-loopback plain HTTP URLs are rejected.
- `TestJSWasmDoesNotImportNetHTTP` in `pkg/online/leaderboard/selfhost/client/deps_test.go` enforces in CI that `GOOS=js GOARCH=wasm go list -deps` of `pkg/online/leaderboard/selfhost/client` never contains `net/http`, `net`, or `crypto/tls`. `pkg/online/leaderboard/selfhost/client` is also listed in `headlessPackages` (`internal/repocheck/headless_deps_test.go`) so it remains NSGo-free.

### Token, error and `leaderboard.Service` contract

- `Options.Token` takes `func(ctx context.Context) (string, error)`, matching `liveops.Account.Token` directly (with `StaticToken` for fixed tokens). Empty or CR/LF-containing tokens fail locally with `ErrInvalidToken`.
- Non-2xx responses decode into `*APIError` (`StatusCode`, `Code`, `Message`, `RetryAfter`, `RawRetryAfter`) and unwrap via `Unwrap()` to package sentinels (`ErrInvalidToken`, `ErrProofRequired`, `ErrInvalidProof`, `ErrProofExpired`, `ErrUnknownBoard`, `ErrUnknownPeriod`, `ErrNotRanked`, `ErrBadRequest`, `ErrInvalidAccount`, `ErrScoreOutOfRange`, `ErrInvalidMetadata`, `ErrRequestTooLarge`, `ErrRateLimited`, `ErrUnavailable`, `ErrInternal`). `Retry-After` parses both delta-seconds and RFC 9110 HTTP-dates without importing `net/http`.
- `pkg/online/leaderboard` adds `ProviderSelfHost` at the end of the `Provider` enum (after `ProviderEpic`, so every existing provider keeps its value), an optional `selfHost` YAML field on `Board`, and `WithSelfHost(*client.Client)`. `selfHost` is gated on catalog `version: 4` (`CurrentVersion` moves from 3 to 4, and `Validate` refuses `selfHost` in a `version: 1` to `3` file), following the same pattern as Steam's version 2 fields and Epic's version 3 field, so a binary that only knows version 3 refuses a file using the new key by its version rather than by an unknown field. `SignIn`, `Submit`, and `Scores` run on background goroutines and marshal results back onto the engine goroutine via `cx.Post`; `Show` / `ShowIn` and `Friends` queries report `ErrUnsupported` because selfhost has no native OS overlay sheet and requires caller-supplied friend account IDs. A self-hosted board's time window is fixed by the server's board configuration (`allTime`, `daily` or `weekly`), so `Scores` maps only the default `AllTime` scope (the board's current period) and answers `ErrUnsupported` for `Week` and `Today` instead of silently returning a different window.

## Alternatives considered

1. **Put the client inside `pkg/online/leaderboard/selfhost` or import `selfhost` types from `client`**: reuses `selfhost.Entry`, `selfhost.Page`, `selfhost.Period` and sentinel errors directly. Rejected because `pkg/online/leaderboard/selfhost` imports `net/http`, `yaml/v3`, `accounts/authtoken`, `admin` and `liveops/schedule`, which would force every `js/wasm` build using the client to link `net/http` and server dependencies.
2. **Use Go's `net/http` on `js/wasm` (which already delegates to browser `fetch`)**: avoids writing a `syscall/js` bridge. Rejected because Go's `net/http` package still links HTTP/1.1, HTTP/2, MIME, `crypto/tls` and `net` into the `.wasm` binary, adding several MiB to web builds.
3. **Expose `HTTPClient *http.Client` directly on `client.Options`**: mirrors `liveops.CloudClientOptions`. Rejected because referencing `*http.Client` in the platform-independent `Options` struct forces `net/http` into `js/wasm` builds; putting `HTTPTransport(*http.Client)` in `transport_native.go` behind `//go:build !js || !wasm` preserves ergonomic `*http.Client` / `http.RoundTripper` injection on native targets while keeping `js/wasm` free of `net/http`.

## Consequences

- **Benefits**: Games can call every player endpoint of `leaderboard/selfhost` (directly or through `leaderboard.Service` with `WithSelfHost`) with typed error handling, strict path escaping, bounded reads and `liveops.Account.Token` integration, while `js/wasm` builds stay completely free of `net/http`, `net`, and `crypto/tls`.
- **Costs**: Wire structs and domain types (`Period`, `Entry`, `Board`, `Page`, `Submission`, `SubmitResult`) are maintained alongside `pkg/online/leaderboard/selfhost/http.go` rather than shared via Go import, so future player API schema additions must update both packages (covered by end-to-end tests against `selfhost.Service.Handler`). Browser runtime execution of `transport_js.go` is compile-vetted via `go tool nsgo check -target web`, while end-to-end HTTP integration tests run natively with `-race` against an in-process `selfhost.Service.Handler`.
