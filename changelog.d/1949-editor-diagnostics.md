### Added

- `game/pkg/editor`: Help → Export Diagnostics saves `nsgo-game-editor-diagnostics-<UTC date and time>.zip` through the system's save dialog, holding the redacted diagnostics logs from `<UserCacheDir>/nsgo-game-editor/logs` and a versioned `manifest.yaml`; nothing is uploaded (#1949).
- `game/pkg/editor/diaglog`: size-rotated, redacted JSON-line log streams (`Writer`, also an `io.Writer` that splits child-process output into lines capped at 64 KiB), the `Redactor` for home, project and data paths, stored secrets, bearer tokens, auth and cookie headers, PEM keys, secret environment values, API-key prefixes, URLs and email addresses, and `Export` with `ParseManifest` and `EncodeManifest` for the diagnostics zip (#1949).
