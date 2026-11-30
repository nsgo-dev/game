# Agent Note: MCP skill resource contract coverage

Status: implemented

## Problem

The editor and proxy already served the embedded `nsgo-game` skill, but the tests primarily checked URI presence and selected reads. A future change could reorder or duplicate the embedded inventory, drift resource metadata between servers, or return different bytes while those tests still passed.

## Decision

The embedded skill inventory is treated as a deterministic contract. `skills.Files` must return unique, sorted, clean relative paths, and `skills.ReadFile` must refuse traversal and absolute paths while returning stable bytes. Editor and proxy tests inspect the metadata and read every listed skill URI against the embedded bytes.

## Alternatives considered

Testing only the public URI list was smaller, but it would miss metadata and byte drift. Adding a second resource registry for tests would duplicate the serving implementation, so the tests compare both servers against `skills.Files` and `skills.ReadFile`.

## Consequences

Resource additions update one embedded tree and are covered automatically by both MCP servers. The tests perform one read per file, so the contract scales with the skill inventory and catches a malformed path before release.

## Verification

`go tool nsgo test ./skills ./pkg/editor/editormcp` covers the inventory, editor and proxy contracts. Repository checks and note validation run before the pull request is opened.
