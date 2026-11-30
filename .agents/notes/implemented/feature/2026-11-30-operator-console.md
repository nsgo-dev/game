# Agent Note: Operator console, an NSGo web app embedded in package console and served by each admin listener

Status: implemented

## Problem

The self-hosted services have operator APIs (accounts, cloud save, leaderboard, game server inspection, the audit log) but no user interface, so every support or moderation task means calling routes by hand. Issue #2657 asks for a console that ships inside the self-hosted binaries, written with NSGo, served from the admin listener so it shares the session cookie's origin, never from a player listener, and with its download size recorded and budgeted. Several facts constrain how: each daemon has its own admin listener with its own in-memory sessions and cookie name; an operator's TOTP code is accepted once across every listener that shares the operators file; the admin package is linked by game clients through `accounts` and `liveops`; and Go builds may not be run on contributors' machines whose disks are small, so the build must be reproducible elsewhere.

## Decision

- The console is the `package main` NSGo app in `pkg/online/admin/console/internal/web` (its words in `locales/en.yaml`), built with `nsgo build -target web` and `web.base: /admin/`. Package `console` embeds the build in `dist/` with `go:embed` and serves it with `Handler`: the page, nsgo.json and `/admin/console.json` revalidated on every load, content-hashed files cached for a year, every response with `X-Frame-Options: DENY`, a `frame-ancestors 'none'` policy and `nosniff`. The WebAssembly module is embedded only gzipped and sent with `Content-Encoding: gzip`, decompressed for a client that does not accept gzip; the raw and Brotli copies the build writes are dropped (Chrome does not advertise `br` over plain HTTP, which a loopback admin listener uses).
- `internal/consolebuild` (`go generate ./pkg/online/admin/console`) runs the build with `GOFLAGS` cleared, writes `dist/`, and writes `dist.inputs` beside it: the Go version, every module the app links with its version, and the SHA-256 of every non-test file of the repository's packages it links. With `-check` it builds nothing and compares the sources' inputs with `dist.inputs`; the Check workflow runs it, so a change to the console's sources or dependencies without a rebuild fails CI. Comparing inputs rather than rebuilt bytes is forced by the NSGo web build not being reproducible across hosts: the same sources, Go 1.27.4 and NSGo v0.4.0 gave different modules on two Macs, because the linked license notices name the Go standard library's license files by GOROOT-layout paths (a Homebrew Go adds `libexec/`) and the generated notices file's name in the module differs between them.
- `admin.Server` serves `Options.Console` for every path under `/admin/` outside `/admin/v1/`, and nothing there without it. `admin.Listen` takes `ListenOptions.Console`, a constructor the daemon passes (`console.Serve`), rather than importing package console itself: the admin package stays free of the 6 MB embedded build, so a game client that links `accounts` or `liveops` does not grow. `admin.Config.Console` names `console.yaml`; a listener without a `ListenOptions.Console` refuses the field.
- `console.yaml` (format `online/admin/console`, version 1) holds a title and the origin of each other service's admin listener (`accounts`, `cloudsave`, `leaderboard`, `server`). The handler turns it into `/admin/console.json`, with the serving listener's service mapped to its own origin. The console signs in to each service it reaches and keeps one session per listener; a cross-origin call asks the browser to send credentials (`js.fetch:credentials: include`), which works for listeners on the same site because the cookies are `SameSite=Strict`. One sign-in tries every listener with the same code, and a listener that refuses the reused TOTP code stays signed out until the operator signs in to it with the next code.
- Each page asks `whoami` on its service and shows only what the role's permissions allow. A destructive action goes through one confirmation dialog that requires a reason, sent in `admin.ReasonHeader` (`X-Admin-Reason`) percent-encoded, because a browser's fetch refuses header values outside Latin-1. `Server.route` decodes it, refuses with 400 one that is not UTF-8, holds a control character or exceeds 500 bytes, and records it as `reason` unless the route recorded its own.
- Two admin routes serve pages the existing APIs did not cover: `GET /admin/v1/operators` (`operators.read`) lists the operators file in force without password hashes, and `GET /admin/v1/health` (`health.read`) reports `HealthSource` readiness and metrics, the same `servicehealth.Health` the daemons' metrics listeners serve. The viewer role's `*.read` grants both.
- `benchmarks/admin-console-budget.json` budgets the module (23.17 MiB raw, 5.47 MiB gzipped at the baseline, with 5% headroom); `TestBuildWithinBudget` reads the embedded module and fails beyond it. The whole embedded build, what a first load downloads, is 5.84 MiB.

## Pages and their APIs

| Page | Routes |
| --- | --- |
| Sign in | `POST /admin/v1/session`, `GET /admin/v1/whoami` on each service |
| Dashboard | `GET /admin/v1/health`, `GET /admin/v1/cloudsave/stats`, `GET /admin/v1/leaderboard/boards`, `GET /admin/v1/runtime` |
| Players | `/admin/v1/accounts` routes (#2653), each account's slots and per-board entries |
| Cloud save | `/admin/v1/cloudsave/accounts/{id}/slots...` (#2654) |
| Leaderboards | `/admin/v1/leaderboard/boards...` (#2655) |
| Live server | `gameserver.Inspector`'s `/admin/v1/runtime`, `/matches`, `/rooms`, `/peers` (#1699) |
| Audit log | `GET /admin/v1/audit` of the chosen service (#2652) |
| Operators | `GET /admin/v1/operators` |

## Alternatives considered

1. **A TypeScript single-page app like the website**: the web tooling is mature and the bundle would be a few hundred kilobytes. Rejected because #2657 asks for an NSGo app, the repository's UI is NSGo, and the project's rule is Go only.
2. **Build the console at release time and leave `dist/` out of Git**: the repository would not grow by a binary blob on every console change. Rejected because `go install` and `go build` of a daemon from a module download would then serve no console, and `go:embed` fails on an empty pattern; the committed build plus the CI check keeps sources and build in step instead.
3. **Have `admin.Listen` import package console directly**: one less option for daemons to pass. Rejected because `admin` is linked by game clients through `accounts` and `liveops`, which would grow by the embedded module.
4. **One sign-in that mints bearer tokens for the other services**: one TOTP code would cover every service. Rejected for now because tokens are signed only by the account service's key, a browser would have to keep them in script-readable storage, and sessions already give each listener its own HttpOnly cookie and CSRF check.
5. **Send the reason as a query parameter**: no encoding rules to explain. Rejected because some routes already read their query (search, entry deletes), and a header leaves every route's URL and handler untouched.
6. **Rebuild in CI and compare the bytes with `dist/`**: it would prove the committed build is exactly what the sources build. Rejected because the NSGo web build differs between hosts with the same sources and toolchain (see Decision), so the check would fail on CI runners for builds made correctly elsewhere.
7. **Embed the raw module and let a proxy compress it**: simpler serving. Rejected because the admin listener is often reached directly on loopback with no proxy, which would send 23 MiB on every first load.

## Consequences

- Benefits: the console ships in every daemon binary with no separate deployment, CORS-free on its own listener, and its pages follow each operator's role. Every destructive action is confirmed and carries a reason into the audit record, and the size of the build is measured on every test run.
- Costs: each daemon binary grows by about 6 MB, a console change commits a new gzipped module of that size, and the first load downloads 5.84 MiB. Signing in to several services with TOTP takes one code per listener. The smoke test (`TestSmokeSignInSuspendAuditRestore`) drives the console's Go code headless with nsgotest against the real admin, accounts and cloud save handlers through an in-process transport; it does not run inside a browser, because `-target web` has no file system for the audit log it reads back.
- Not covered yet: a match's state dump (the inspector has no such route), remote config, economy and inbox pages (#1645, #1643, #1644), and the combined `backend` (#1694), which has no admin listener to mount the console on.

## Testing

`go tool nsgo test ./pkg/online/admin/...` runs the smoke test, the handler and format conformance tests, `TestAdminListenerServesTheConsole` (served on an admin listener, never under `/admin/v1/`, refused without a console) and the reason, operators and health route tests; `cmd/accountsd`'s `TestServeAdminListenerServesAccountRoutes` checks that the console, its configuration and the health route answer on the admin listener and 404 on the player listener. `go run ./pkg/online/admin/console/internal/consolebuild -check` is the CI step that keeps the embedded build current with its inputs.

Related: [operator identities and the audit trail](2026-11-30-admin-operators.md), [service health and metrics](2026-11-30-service-health-metrics-2656.md).
