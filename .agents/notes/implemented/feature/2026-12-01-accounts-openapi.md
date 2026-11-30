# Agent Note: Accounts OpenAPI contract

Status: implemented

## Problem

The accounts service exposed player and operator HTTP routes without a machine-readable contract. The cloud save and leaderboard services already publish OpenAPI descriptions, but accounts clients had to infer request and response shapes from Go handlers and prose.

## Decision

The accounts package embeds one OpenAPI 3.1 document and serves it at `GET /v1/openapi.yaml` without authentication. The document describes every player and operator route, its request and response schemas, bearer security schemes, and the service's error-code vocabulary. A recorded mux route list is compared with the document in tests, and the published website copy is checked byte-for-byte by `internal/repocheck`.

## Verification

The document is parsed and validated with libopenapi, its route list is compared with `Handler` and `AdminRoutes`, the embedded endpoint is checked byte-for-byte, and a live guest/refresh/profile request sequence validates the player contract. Accounts and repocheck tests, `go tool nsgo check`, notes, and changelog checks pass.

## Alternatives considered

Keeping the route descriptions only in Go comments would preserve the existing implementation surface but would not give clients a versioned schema or drift detection. Publishing a copy without embedding and serving the source would allow the website contract to diverge from the running service.

## Consequences

Clients can fetch or publish one versioned contract for both account audiences. Adding a route now requires updating the OpenAPI document and route-parity test. The current contract tests cover route shape and representative live requests, while exhaustive per-operation response validation can extend the same pattern as the service evolves.
