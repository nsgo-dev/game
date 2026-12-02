# Agent Note: Compose online services and game RPCs

Status: implemented

## Problem

Games had to wrap each online service handler separately and had no standard in-process route for compiled server-side RPCs (#1694).

## Decision

`backend.Backend` mounts existing service handlers and registers authenticated JSON POST RPCs at `/v1/rpc/{name}`. The application supplies authentication and receives a typed Caller, keeping token verification policy outside the mux.

A mount strips its prefix, so each service keeps the routes it already serves (`/accounts/v1/me` reaches the accounts handler as `/v1/me`). Mount prefixes and RPC names are restricted to letters, digits, `-`, `_`, `.` and (for prefixes) `/`, must be clean paths, and are unique, so a registration can never become a `ServeMux` wildcard, panic on a pattern conflict, or silently replace an earlier service or game route. Prefixes under `/v1/rpc/` are refused so a mount cannot shadow the RPC namespace. `AddBeforeHook` runs registered callbacks after auth and JSON decoding, allowing a safe request rewrite or `StatusError` rejection. `AddAfterHook` runs only after a successful RPC and observes the final body and result without changing the response.

An RPC handler returns `StatusError` for an error the client should see, with its 4xx or 5xx code and message. Any other error, a `StatusError` with a code outside 400 to 599, and a result that fails to encode answer 500 with a generic message: handler errors are often store or network errors whose text (hosts, SQL) must not reach players, so only an explicit `StatusError` is client-visible. The body must be exactly one JSON value of at most 1 MiB.

## Alternatives considered

- Parse and rewrite each service's JSON in the backend: rejected because it duplicates service contracts and risks inconsistent validation.
- Load hooks dynamically from configuration: rejected because server rules must be compiled and auditable.
- Answer every handler error with 400 and its message: rejected because it leaks internal error text and tells the client a server fault was its own mistake.

## Consequences

One process can expose enabled services and game RPCs behind one handler. RPC CORS (`AllowedOrigins`) and per-client rate limiting (including tighter guest creation limits) are added via `NewWithOptions` in [backend CORS and rate limiting](2026-12-02-backend-cors-ratelimit-2929.md). Mounted service-specific hooks, a `Caller` with direct service access, the combined YAML configuration and the example server from #1694 remain application-level work.
