# startupcheck

`tools/startupcheck` measures web startup timings for a built NSGo game bundle in headless Chromium under throttled network conditions and evaluates the result against a JSON startup budget (such as `benchmarks/startup-budget.json`).

## Usage

Run from the repository root:

```sh
# 1. Build Starburst for the web
go run ./cmd/game release -target web -output examples/starburst/.startupcheck-web examples/starburst
web_dir=$(find examples/starburst/.startupcheck-web -maxdepth 1 -type d -name '*-web' -print -quit)

# 2. Measure first frame and first playable under the budget's network profile
bunx --bun --package=playwright@1.65.1 node tools/startupcheck/measure-web.mjs "$web_dir" benchmarks/startup-budget.json \
  | go run ./tools/startupcheck -budget benchmarks/startup-budget.json -markdown
```

Set `CHROMIUM_EXECUTABLE_PATH` when running locally against an existing Chrome or Chromium binary instead of Playwright's downloaded browser.

## Flags (`go run ./tools/startupcheck`)

- `-serve <dir>`: serve a web bundle directory on `127.0.0.1:0` with `application/wasm` and `.br`/`.gz` content-encoding negotiation, printing `{"url":"..."}` on stdout.
- `-budget <path>`: startup budget JSON file (default `benchmarks/startup-budget.json`).
- `-measured <path>`: measurement JSON file, or `-` to read from stdin (default `-`).
- `-markdown`: print a GitHub-flavored Markdown report for `$GITHUB_STEP_SUMMARY`.
- `-json`: print the structured report as JSON.

Exit codes: `0` when all limits pass, `1` when over budget or on invalid input/runtime error, `2` on invalid flags.
