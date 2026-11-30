# Agent Note: Shared ACP transport and permission boundary

Status: implemented

## Problem

Each local agent CLI currently has its own process protocol and parser. Adding Agent Client Protocol agents would otherwise duplicate JSON-RPC framing and risk allowing a new adapter to bypass the editor's review boundary.

## Decision

`pkg/editor/internal/acp` owns newline-delimited JSON-RPC framing over an `io.Reader` and `io.Writer`. A `Call` sends one request and reads until its response, delivering interleaved notifications and agent requests to a callback; one `Call` runs at a time and is the only reader. Writes take a separate lock, so `Notify` (and with it `session/cancel`) and `Respond` work while a `Call` waits, and a read a cancelled context interrupted stays pending for the next `Call` instead of leaving two readers on the stream. Request IDs from the agent are kept as raw JSON, since JSON-RPC allows strings; an agent request nobody handles gets method-not-found. Convenience methods cover initialization, `session/new`, `session/load`, `session/resume`, `session/set_config_option`, `session/set_model`, prompt and cancellation.

Permission selection is centralized in `ChoosePermission` and fails closed. It reads the ACP shape (`toolCall` with `name`, `kind`, `title` and `_meta`). `allow_once` is given only to a tool that `IsServerTool` places on the editor's MCP server and whose kind is not `edit`, `delete`, `move` or `execute`; every other request gets `reject_once`, and a request without the needed option is an error. The runner that uses this transport is described in [the ACP runner note](../bug-fix/2026-11-30-editor-acp-runner-end-to-end.md).

## Alternatives considered

Putting framing in each future agent adapter would keep adapters self-contained but repeats response matching and cancellation edge cases. Reusing a third-party ACP dependency was considered, but the repository needs a small transport surface and no dependency was required for JSON-RPC framing.

A single mutex over reads and writes is simpler and was the first version, but it held the lock for the whole wait on `session/prompt`, so `session/cancel` could not be written until the prompt ended, which is the moment cancelling no longer matters.

## Consequences

ACP runners map protocol messages to existing editor events without another transport implementation. Callers must not run two `Call`s concurrently on one client; the second waits for the first.

## Verification

Tests use loopback pipes to verify notification delivery before a matching response, that `session/cancel` is written while `session/prompt` waits, that a string request ID is echoed and an unhandled request gets method-not-found, and the permission policy for each identification form and each refused kind. `go tool nsgo test` and `go tool nsgo check` pass for the package.
