# Agent Note: Self-hosted leaderboard client

Status: implemented

## Problem

Games using the self-hosted leaderboard service had to duplicate token handling, request encoding, response decoding and error mapping. A shared client also needs to work in browser builds without pulling `net/http` into wasm.

## Decision

The `pkg/online/leaderboard/selfhost/client` package exposes board listing, score submission, top, around and friends operations through a token callback. The common client contains only URL, JSON and API contract code. Native builds use a small `net/http` transport file, while `js/wasm` builds use the browser `fetch` API in a build-tagged file. HTTP error codes map to exported sentinel errors and context cancellation is preserved.

## Alternatives considered

A single implementation based on `net/http` would reuse the standard client, but it links the HTTP stack into web builds and violates the issue's wasm size constraint. A generated OpenAPI client would add generation and dependency overhead for a small stable API, so the hand-written contract stays reviewable.

## Consequences

Games can call the self-hosted API with the same package on native and browser targets and supply tokens refreshed by the accounts client. The browser transport depends on the page's fetch and CORS configuration, and the package intentionally leaves token refresh policy to the caller.
