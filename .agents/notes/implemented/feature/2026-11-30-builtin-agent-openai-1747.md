# Agent Note: Built-in agent provider formats, shared client, and local models

Status: implemented

## Problem

The editor's built-in agent previously spoke only Anthropic Messages to a single hardcoded endpoint and model pair, stored a single global keychain account, offered no UI to configure or test custom/local endpoints, and duplicated its HTTP wire types from `tools/agenteval`. Game authors needed to point the built-in agent at OpenAI-compatible gateways or local loopback model servers for offline work, test connections and discover models from Settings › Models and connections, keep keys isolated per endpoint, and prevent sending images or ⌘L tool-calling requests to models that lack those capabilities.

## Decision

Share one small stdlib-only HTTP client (`internal/modelclient`) between `pkg/editor` and `tools/agenteval` for both Anthropic Messages (`anthropic`) and OpenAI-compatible Chat Completions (`openai`) wire formats, endpoint validation/resolution, safe redirect checks, and `GET …/models` discovery.

Persist the built-in provider configuration as You-only per-user settings under `agent` in `editor.yaml`:

- `builtInProvider`, `builtInFormat` (`anthropic` or `openai`), `builtInEndpoint` (`https://` or loopback `http://`), `builtInModel`, `builtInFastModel`, and `builtInCapabilities` (map of model ID to `{images, toolCalls}`, defaulting to supported when omitted).
- Store API keys strictly in the system keychain (`core.Secrets` / `keychain.Store`), scoped per endpoint via `AgentAPIKeyAccountForEndpoint` while keeping `DefaultAgentAPIKeyAccount` (`"anthropic"`) for Anthropic's default endpoint so existing installations and tests remain compatible without cross-endpoint key leakage.
- Detect user-configured loopback endpoints solely from `agent.builtInEndpoint` in `editor.yaml` (never from the test-only Go override `Editor.BuiltInAgentEndpoint`): when loopback is active with no external MCP client attached, no API key is required, omitted privacy switches default to on (`LocalAgentPrivacyPolicy`, while `PrivacySecrets` remains permanently refused), and the Agent panel status chip displays `Local`.
- Expose a Built-in model connection card in Settings › Models and connections with a **Local model** preset (`http://127.0.0.1:11434/v1`), **Test connection** (listing models via `GET …/models` with a 1-token completion fallback on 404/405/501), clickable discovered-model chips, and per-model image/tool-call capability switches.
- Grey out and disable the composer's Viewport image chip when the active model has `images: false`, and grey out incompatible **Ask in place (⌘L)** route choices and disable ⌘L submission when the routed model has `toolCalls: false`.

## Alternatives considered

- **Sending Anthropic payloads to OpenAI endpoints**: fails against OpenAI-compatible gateways and local model servers (Ollama, LM Studio, llama.cpp) and loses function-calling semantics.
- **Keeping separate wire clients in `pkg/editor` and `tools/agenteval`**: causes subtle drift in `/v1` path resolution, error parsing, and tool-call encoding between the editor and the eval harness.
- **Reusing the single `"anthropic"` keychain account for custom endpoints**: would risk forwarding a user's Anthropic API key to a third-party or local endpoint when switching URLs.
- **Treating `Editor.BuiltInAgentEndpoint` (the Go test field) as a loopback user preset**: would silently flip privacy defaults and status chip labels in existing tests that point `BuiltInAgentEndpoint` at `httptest.NewServer`.

## Consequences

- **Benefits**: Both the editor and `tools/agenteval` speak the same two wire formats via `internal/modelclient`; authors can run offline against local loopback servers with zero API key setup, inspect models via Test connection, isolate credentials per endpoint, and get clear UI feedback when a model lacks image or tool-call support.
- **Costs**: `editor.yaml` gains `agent.builtInCapabilities` (schema `editor-settings.v1.json` updated to match); capability flags are user-declared per model ID because `/v1/models` responses across servers do not report vision or tool-calling support in a standard field.

## Verification

- `go tool nsgo test ./internal/modelclient`: endpoint validation, `/v1` and `/models` URL resolution, OpenAI retry, Anthropic request, and model listing.
- `cd tools && go tool nsgo test ./agenteval`: full eval harness suite (28 tests) using `internal/modelclient`.
- `go tool nsgo test ./pkg/editor`: settings round-trip and You-only refusal, OpenAI tool calls with HTTP 503 retry, per-endpoint keychain isolation, loopback preset privacy defaults and `Local` status chip without an API key, Settings › Models and connections UI test-connection/model discovery, and viewport image chip / ⌘L capability gating.
- `go tool nsgo test -target macos -run TestSettingsAgentPagesMacOSScreenshots ./pkg/editor`: before and after native macOS screenshots of Settings › Models and connections in Dark and Light appearances.
