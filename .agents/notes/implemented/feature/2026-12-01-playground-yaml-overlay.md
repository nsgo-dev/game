# Agent Note: Website playground editable YAML overlay and share-link contract

Status: implemented

## Problem

The website playground served prebuilt WebAssembly examples from `website/public/play/<id>/` with read-only source tabs, so visitors could not edit an example and reload it in the browser (#1511). The four playground examples (`caverun`, `slidegem`, `cryptquest`, `starburst`) also kept most gameplay tuning constants hardcoded in Go rather than in plain-text YAML data files, and had no mechanism for the host page to supply edited files to a prebuilt web build before startup or carry edits in a shareable URL.

## Decision

The playground keeps static prebuilt WebAssembly builds and adds a versioned, same-origin YAML overlay contract between the page and each example build, paired with client-side schema validation and compressed URL-fragment sharing (extending the reload/share-state contract in `.agents/notes/implemented/feature/2026-11-29-playground-reload-1511.md`):

- **Editable YAML tuning files**: Each of the four playground examples (`caverun`, `slidegem`, `cryptquest`, `starburst`) moves its gameplay tuning values into a canonical version-1 `vars.yaml` (`https://nsgo.games/schemas/vars.v1.json`) parsed by `pkg/flow.ParseVars` + `pkg/flow.NewVars`, alongside `game.yaml` (`game.v1.json`) and (where present) `controls.touch.yaml` (`touchlayout.v1.json`). `website/plugins/content.ts` exposes those editable YAML tabs first with their raw text and schema IDs, while Go files and `nsgo.yaml` remain read-only with an explicit note that Go edits require `go tool nsgo dev -target web`.
- **Race-free overlay delivery (`pkg/assets` + `website/src/pages/playgroundOverlay.ts`)**:
  - Before mounting `<iframe key={run} src="/play/<id>/?overlay=<token>">`, the page registers `{ version: 1, example, files }` under an opaque token (`ov-<run>-<seq>`) in `window.__nsgoPlaygroundOverlays` and mirrors it to `sessionStorage` (`nsgo-playground-overlay:<token>`) so **Open in a new tab** inherits active edits. On `iframe.onLoad`, the page also posts `{ type: "nsgo:playground-overlay", version: 1, token, example, files }` to `window.location.origin`.
  - On `js && wasm`, `assets.WebOverlay(app)` synchronously reads the overlay before the game parses its YAML (checking `globalThis.__nsgoPlaygroundOverlay`, `window.parent.__nsgoPlaygroundOverlays[token]`, then `sessionStorage`), enforces `version === 1`, matching `example`, safe relative `fs.ValidPath` paths, and size caps (64 files, 512 KiB/file, 2 MiB total), and returns an immutable in-memory `fs.FS` (nil on non-web targets).
  - Examples read `game.yaml`, `controls.touch.yaml`, and `vars.yaml` through `assets.ReadOverlayFile` and pass the overlay to `assets.WithOverlay` on `assets.Manager` so `asset:` resources check the overlay first.
  - After loading, each example calls `assets.ReportWebOverlay(app, applied, loadErr)`, which writes `{ type: "nsgo:playground-status", version: 1, example, token, applied, error }` to `window.__nsgoPlaygroundStatus` and posts it to `window.parent` (same origin). If a Go-side `*loaderr.Error` occurs on an overlay file, the build reports its structured `file`/`line`/`column`/`field`/`problem`/`expected`/`fix` and falls back to embedded defaults instead of panicking.
- **Browser validation and last-good-run preservation (`website/src/pages/playgroundValidate.ts`)**: Pressing **Run** validates every editable YAML file with a line/column-tracking YAML parser against the exact published schemas (`website/public/schemas/{vars,game,touchlayout}.v1.json`) plus `vars.yaml` semantic rules (`kind`/`default`/`min`/`max`/duplicate names). Validation errors format identically to `pkg/loaderr` (`file:line:column: field: problem; expected E; fix: F`), jump focus to the offending file/line, and leave `run` and the running iframe untouched.
- **Compressed shareable links (`website/src/pages/playgroundShare.ts`)**: Only modified editable files are serialized as canonical JSON (`{ v: 1, f: { ... } }`), compressed with `CompressionStream('deflate-raw')`, base64url-encoded, and stored in `#file=<tab>&edit=v1.<payload>` (keeping `#<filename>` backwards-compatible when no files are edited). Decoding enforces strict caps (32 KiB hash, 24 KiB compressed, streaming 128 KiB decompression cap to stop deflate bombs, and an allowlist of the example's editable filenames) and never passes user input to `innerHTML`.

## Alternatives considered

- **Deliver edited files only via `postMessage` after `iframe.onLoad`**: Simpler on the host side, but Go's `init()`/`main()` can execute before `onLoad` fires when the WebAssembly module is cached, creating a startup race condition where the game reads embedded defaults instead of the user's edits. Pre-registering the overlay under `?overlay=<token>` on the same-origin parent registry (plus `sessionStorage`) eliminates the race completely while still posting on `onLoad` and reporting status via `postMessage`.
- **Compile Go in the browser (hosted compiler service or WASM Go toolchain)**: Would allow editing `.go` files directly in the page, but requires server infrastructure or tens of megabytes of toolchain download and is explicitly out of scope for #1511.
- **Invent a bespoke per-example tuning YAML schema**: Would require four new documented formats and schemas. Reusing the already-published `vars.v1.json` (`pkg/flow.ParseVars`) gives typed defaults, bounds (`min`/`max`), inline `doc` descriptions, canonical encoding, and `loaderr` diagnostics with zero new format proliferation.

## Consequences

- Visitors can edit YAML tuning values, project display settings, and touch layouts in any playground example, see structured `file:line` + fix errors without losing a running game, reload with their changes, and share self-contained links with no backend.
- The overlay contract relies on `/play/<id>/` being same-origin with the playground page; cross-origin embeds fall back to `globalThis.__nsgoPlaygroundOverlay` or defaults.
- Verified with `go tool nsgo check` (native + `-target web`), `GOFLAGS=-race go tool nsgo test` across `pkg/assets` and all four playground examples, `bun test` and `bun run build` in `website/`, and Playwright end-to-end checks on the built site.
