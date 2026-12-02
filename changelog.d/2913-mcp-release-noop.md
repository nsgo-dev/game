### Changed

- `pkg/mcp`: `-tags release` builds now compile `Attach`, `New`, `Bridge`, `LogBuffer`, and `ReplayController` to lightweight no-op/pass-through stubs without linking tool implementations or `internal/webmcpbridge`, and all project templates and `examples/caverun` declare `build.release_tags: [release]` in `nsgo.yaml` so both `game release` and `nsgo build -release` strip the agent bridge automatically (#2913).
