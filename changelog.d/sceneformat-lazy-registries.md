### Changed

- `pkg/sceneformat`: initialize built-in component registries lazily via `sync.Once` getters instead of package-level variables so Go's linker can dead-code-eliminate unused component schemas from game binaries.
