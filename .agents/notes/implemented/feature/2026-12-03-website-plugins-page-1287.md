# Agent Note: Website plugins page from the library index

Status: implemented

## Problem

The website had no page for browsing the shared library's packs and Go plugins. `game library list` works only for someone who already has the CLI, and a hand-written page would drift from `library/index.yaml`, the index the CLI reads.

## Decision

`website/plugins/library.ts` reads `library/index.yaml` at build time and serves it as `virtual:library`, registered in `website/plugins/content.ts` beside the other virtual modules. It reads the checkout being built (`toolsRoot`), not a release tag's content root, because `game library` reads the index from main.

The loader parses with `js-yaml` (`CORE_SCHEMA`, which refuses duplicate keys and a second document) and then checks the index as `pkg/tooling/library`'s `ParseIndex` does: version 1 or 2, unknown fields refused at every level, required fields, names, kinds, semantic versions, SPDX-like licenses, digests, unique names, tags, authors and screenshots, a pack source inside the library or an https URL, a Go module path, and version 2 fields (`plugins`, `authors`, `homepage`, `icon`, `screenshots`) refused in a version 1 index. Any failure throws with `library/index.yaml: <field path>: <reason>`, which fails `vite build`, so a broken index is never published.

Images come only from the index and must be https (or http to a loopback host, as the Go package accepts), and a homepage must be http or https, so the page never renders a `javascript:` link from the index.

`website/src/content/library.ts` turns the index into one list of entries sorted by name, with a Go plugin's kind as `plugin`, and matches a query the way `Index.Search` does: every word, ignoring case, over name, module, description and tags. A Go plugin installs with `go tool game plugin add <module>` and a pack with `go tool game library install <name>`, as `docs/en/library.md` gives them.

## Header

The header links Plugins after Packages, which makes seven pages. Below 1100px they no longer fit beside the search, the language menu, GitHub and Get started in German or French, so the pages move to the row under the bar there, as they already did below 960px; GitHub and Get started still hide only below 960px. Above 1100px, `.header__nav` scrolls horizontally instead of drawing under the search when a language's names run longer than the bar, as Russian's do up to about 1280px.

## Checks shared with the Go package

The loader also checks what `ValidateIndex` gained when #3059 and its follow-up landed: a plugin's `engine` must parse as `internal/semver`'s `ParseConstraint` reads it, its `version` must belong to its module path's major version as `golang.org/x/mod/module`'s `CheckPathMajor` decides (v0 or v1, or a `+incompatible` build, without a `/vN` suffix; N with one), a module path may not end in `v0`, `v1` or a major version with a leading zero or hold a Windows short name, and a version's numbers must fit in a Go `int`. The checks run in `ValidateIndex`'s order, so an index with several faults names the same field in both.

`pkg/tooling/library/testdata/index-checks.yaml` lists indexes that both readers must accept, or refuse at a named field. `TestParseIndexSharedChecks` runs it through `ParseIndex` and `website/plugins/library.spec.ts` through the loader, so a change to the Go checks that the loader does not follow fails the website's tests once a case covers it.

## Alternatives considered

- Bun's built-in YAML parser: it needs no dependency, but `vite build` runs under Node, where `Bun.YAML` does not exist.
- The `yaml` package: it also refuses duplicate keys, but `js-yaml` 4.3.2 was already in `bun.lock` as a dependency of `xmlbuilder2`, so pinning it directly adds no new code to the install.
- Running the Go package's `ParseIndex` through a small Go tool, as the API reference runs `tools/gameapi`: it would share the exact checks, but a local build without Go would then have no plugins page, and the API reference already shows how that degrades; the index is small enough to check in TypeScript.
- Shortening the nav's gaps instead of moving the pages to the second row: the gaps would have to shrink below what keeps the links apart, and German still overflowed by about 80px at 1000px.
- One static page per entry: the issue keeps it for when the list cannot show screenshots well; the cards show them as a scrolling row.

## Consequences

The plugins page and `game library list` read the same file, so they stay in sync without a hosted service. The TypeScript checks duplicate the Go ones and can drift from them when the index schema changes; a schema change must update `website/plugins/library.ts` and add its cases to `pkg/tooling/library/testdata/index-checks.yaml` in the same change. `website/plugins/library.spec.ts` covers a version 1 and a version 2 index, each refusal, and a build of `virtual:library` that fails on an invalid index.
