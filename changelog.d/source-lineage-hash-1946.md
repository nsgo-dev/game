### Added

- `pkg/importsettings`, `pkg/editor`: Pick records the picked bytes' `sha256`, the generation `parameters`, the SHA-256 of each readable reference (`referenceHashes`), and after Vary this or Refine the parent candidate (`derivedFrom`) in the generated asset's version 1 `.source.yaml` sidecar; the fields are optional, so existing sidecars stay valid (#1946).
