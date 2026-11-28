# Agent Note: game new -from and the origin it records

Status: implemented

## Problem

`game new` could start a project only from the templates it embeds. Starting from an example such as `examples/caverun` or from an existing game meant copying the directory by hand, which kept the old module path, the old name and id, a `replace github.com/nsgo-dev/game => ../..` that is wrong anywhere else, and whatever machine-local files the source had (signing keys, `.env`, editor state). Nothing recorded which template or project a game started from, which the template residue warnings of #1960 (`internal/gamecli/check_template.go`) need. Issue #1956, part of #1923.

## Decision

- `game new -from <dir> <dir>` copies a game project directory (it must hold `go.mod`, `nsgo.yaml` and `game.yaml`); `-from` and `-template` are mutually exclusive. `createProject` builds the file list from either source, sets `origin` in the in-memory `game.yaml`, and only then calls `writeProject`, so a refused source writes nothing and both paths share the `go get -tool`, `go mod tidy` and Git merge driver steps.
- The copy renders `.tmpl` files as `renderProject` does, sets `name` and `id` with `setYAMLScalar`, rewrites the `module` directive of `go.mod` to the new module, drops `replace` directives whose target is a local directory, and rewrites quoted import paths of the old module (`"old"` and `"old/...`) in `.go` files. A `go.mod` rendered from `go.mod.tmpl` already names the new module, so the source counts as having none.
- `excludedFromCopy` in `internal/gamecli/new.go` is the single deny-list: `.git`, `.nsgo`, `.DS_Store`, `.env*`, `go.work`, `go.work.sum`, `node_modules`, root `dist`, `*.tmp`, `*.local`, and signing material (`*.pem`, `*.key`, `*.p8`, `*.p12`, `*.pfx`, `*.jks`, `*.keystore`, `*.mobileprovision`, `keystore.properties`, `id_rsa*`, `id_ed25519*`), the same key patterns `internal/releaseplan/resources.go` refuses in release resources. Symbolic links and special files stop the copy, since `fs.ReadFile` would follow a link out of the source.
- `origin` keeps the shape #1960 put in `pkg/project` (`kind`, `source`, `path`, `keep`). A template records `kind: template`, its module and its name in `path`. A copy records `kind: pack` when the source has a `pack.yaml`, `example` when its module is under `github.com/nsgo-dev/game/examples`, and `directory` otherwise, with the source's module path (its directory's name when it has none) as `source`. `File.Clone` deep-copies `origin` and its `keep` list.

## Alternatives considered

- Recording the path given to `-from`, as the first version of this PR did: it writes an absolute path of one machine (often a home directory) into a file that is committed and shared, and changes with where the source happens to be checked out. The module path names the same source portably.
- Rendering `main.go`, `nsgo.yaml` and `game.yaml` of a copy with `text/template`, as `renderProject` does for templates: a copied project's files are already rendered, and a `{{` in a Go string or YAML value would fail the copy or be changed. Only `.tmpl` files are rendered.
- Parsing `go.mod` with `golang.org/x/mod/modfile`: correct for every edge, but it adds a module dependency for two line-level edits (the `module` line and local `replace` lines); `go mod tidy`, which `game new` runs next, reports anything the edit misses.
- Resolving `examples/<name>` from the module cache at the CLI's version, `library:<pack>` sources, and an `origin` with `version` and `digest`, as the issue proposes: each needs module fetching or a pack resolver that `game new` does not have yet. They remain open in #1956.

## Consequences

`game new -from examples/caverun mygame` in a checkout gives a project with its own module, name and id that requires a released game module instead of the checkout. Every new project made with `game new` has an `origin`, so `game check` reports template residue without a hand-written record. `game.yaml` of a copy is rewritten in the canonical form `project.Encode` writes, which drops comments in the source's `game.yaml`. Imports are rewritten textually, so a string literal equal to an old import path changes too.
