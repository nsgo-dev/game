# Agent Note: Accounts OpenAPI contract

Status: implemented

## Problem

The accounts service exposed player and operator HTTP routes without a complete, strict machine-readable contract matching the pattern in [service-openapi-contracts](../process/2026-11-27-service-openapi-contracts.md). Clients had to infer query parameters, response headers, operator error payloads, and per-status error codes from Go handlers and prose, and drift in request/response shapes or handler error mappings was not caught automatically.

## Decision

The accounts package embeds one OpenAPI 3.1 document (`pkg/online/accounts/openapi.yaml`) and serves it at `GET /v1/openapi.yaml` without authentication (inside CORS middleware so allowed browser origins can fetch it). The document describes every player route (`/v1/...`) and operator route (`/admin/v1/accounts...`), including:

- Strict object schemas (`additionalProperties: false`) for every request and response body, distinguishing `AdminAccount` (which carries optional `suspension` in search results) from `Account` (used in `Export`, where `Suspension` is omitted).
- All nine `GET /admin/v1/accounts` search query parameters (`q`, `id`, `email`, `provider`, `subject`, `from`, `to`, `cursor`, `limit`).
- Separate security schemes for player tokens (`bearerAuth` for the `"accounts"` audience) and operator credentials (`adminBearer` for the `"admin"` audience and `adminSession` for the `nsgo_admin_accounts` cookie).
- Explicit response headers (`Cache-Control: no-store` on every response, `WWW-Authenticate` on `invalid_token` responses) and tight per-status error-code enums (`SuspendedError` with `until` and `reason`, `AdminUnauthorizedError`, `AdminForbiddenError` with `permission` and `csrf`, `invalid_suspension`, `last_credential`, `request_too_large`, `unavailable`, `internal`, and so on).

`writeError` reads a package-level `errorMappings` table and `newMux()` registers every player route through a recording helper. Contract tests validate the document with `libopenapi-validator` in strict mode with format assertions, verify 1-to-1 route parity plus an AST check against direct `mux.Handle`/`mux.HandleFunc` calls, verify bidirectional error-code parity across `errorMappings`, `http.go`/`admin_http.go` literals, and `admin.Server`, drive every player and operator operation live with request, response, and header validation, and assert drift detection for undeclared fields, error codes, and headers. `internal/repocheck` checks that `website/public/schemas/accounts-openapi.v1.yaml` matches byte-for-byte and is linked from `docs/en/accounts.md` and `docs/zh/accounts.md`.

## Alternatives considered

- **Keeping a single shared `Error` schema with every error code in one enum** — simpler to write, but allows a handler to return an error code under the wrong HTTP status or on an unrelated route without failing contract validation.
- **Skipping live request validation and header validation** — leaves query parameters, request body schemas, and `Cache-Control`/`WWW-Authenticate` headers unchecked against the running handlers.
- **Publishing a website copy without embedding and serving the source** — allows the published schema to diverge from the running service.

## Consequences

- **Benefits**: Clients and operators have one strict, versioned OpenAPI 3.1 contract at `GET /v1/openapi.yaml` and `https://nsgo.games/schemas/accounts-openapi.v1.yaml`; CI fails immediately if a route, query parameter, JSON field, response header, or error code drifts in either direction.
- **Costs**: Changing any player or operator HTTP route requires updating `pkg/online/accounts/openapi.yaml`, syncing `website/public/schemas/accounts-openapi.v1.yaml`, and keeping the live contract tests in `pkg/online/accounts/openapi_test.go` up to date.
