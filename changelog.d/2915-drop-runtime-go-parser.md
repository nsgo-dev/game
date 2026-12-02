### Changed

- `game/pkg/jsonschema`: moved `PackageDocs` to the new tooling subpackage `game/pkg/jsonschema/sourcedocs` so runtime game builds importing `pkg/jsonschema` no longer link `go/parser`, `go/ast`, `go/scanner`, or `go/token` (#2915).
- `game/pkg/postfx`: pre-parsed built-in Kage effects at `go generate` time into generated templates (`effects_gen.go`) and replaced runtime `go/parser` analysis of custom effect sources with a self-contained pure-Go Kage scanner and scope renamer, keeping `postfx.Compile` API-compatible while dropping `go/parser`, `go/ast`, `go/scanner`, and `go/token` from `pkg/postfx` (#2915).
