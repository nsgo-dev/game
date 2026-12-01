# Agent Note: Built-in evaluation agent MCP client

Status: implemented

## Problem

The built-in `tools/agenteval -mode=agent` runner staged an MCP configuration for external command agents but exposed only file and shell tools to its own model loop. A model could read the MCP instructions yet could not inspect or drive the editor or running game through the configured server.

## Decision

Add two model tools, `mcp_list_tools` and `mcp_call`, backed by the official MCP Go SDK already used by the repository. The client starts `go tool nsgo mcp` in the isolated task workspace on the first MCP request, uses the same cleaned environment as `run_command`, and closes the session after the task. The connection is lazy so file-only tasks and reference mode do not start a server.

The MCP result is rendered as bounded text for the model. Tool schemas are returned with names and descriptions so the model can choose calls without a second configuration format. A small client interface keeps the execution path testable with an in-memory fake.

## Alternatives considered

Starting the MCP process for every task would add process startup and endpoint failures to tasks that do not use MCP. Passing the raw `mcp.json` to the model would still require an external client implementation and would leave built-in mode unable to call tools. Reimplementing JSON-RPC would duplicate the official SDK and diverge from editor clients.

## Consequences

Built-in agent runs now exercise the same staged MCP entry point available to command-mode agents. A server that is unavailable returns a model-visible tool error and leaves the agent free to continue with file tools. Multi-server routing, in-memory `editormcp` attachment in `-mode=editor`, and direct exposure of connected MCP server tools next to workspace file tools are documented in [2026-12-01-agent-eval-editor-mode-and-task-v2.md](../feature/2026-12-01-agent-eval-editor-mode-and-task-v2.md).

## Verification

`go tool nsgo test ./tools/agenteval -- -run 'TestExecuteAgentTool'` and `go tool nsgo check ./tools/agenteval` pass.
