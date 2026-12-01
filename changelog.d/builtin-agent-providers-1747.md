### Added

- `game/editor`: added the built-in model connection form in Settings › Models and connections with API format (`anthropic` / `openai`), endpoint, model/fast-model fields, **Test connection** (listing server models via `GET …/models`), a keyless **Local model** loopback preset, per-endpoint keychain accounts, loopback privacy defaults and **Local** status chip, per-model image/tool-call capability toggles that grey out unsupported viewport image chips and ⌘L routes, and a shared `internal/modelclient` HTTP client used by both the editor and `tools/agenteval` (#1747).
