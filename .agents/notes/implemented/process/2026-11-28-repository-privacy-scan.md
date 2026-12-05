# Agent Note: Repository privacy scan

Status: implemented

## Problem

Most commits here are written by coding agents in local checkouts, the setting in which a home-directory path, a pasted token or a stray `.env` most easily lands in a fixture, a note or a doc. Nothing in the repository looked for them: `codeql.yml` looks for code flaws, and the only guard was a sentence in the issue greeting. Before this change seven notes under `.agents/notes` named a maintainer's local worktree path.

## Decision

- `TestNoPrivateFindings` in `internal/repocheck/privacy_test.go` lists the tracked files with `git ls-files` and fails on three kinds of finding: a credential file by base name (`.env*`, `.npmrc`, `.netrc`, `id_rsa` and its kin, `.pem`, `.key`, `.p8`, `.p12`, `.pfx`, keystores, provisioning profiles, `.DS_Store`); a personal home directory (`/Users/<name>/`, `/home/<name>/`, `C:\Users\<name>\`, unless the name is a placeholder such as `you`, `user`, `me`, `test` or `example`); and a credential with a recognisable shape (AWS, GitHub, Anthropic, OpenAI, Slack, Google and Stripe keys, a private key block with a base64 body, a quoted value of 32 or more key characters assigned to `secret`, `token`, `password` or an API key). Binary files (any NUL byte), symbolic links and submodules are skipped.
- The rules aim at real credentials rather than the word "secret": test code that builds `BEGIN PRIVATE KEY` around a short fake body, or passes `sk-ant-…-test` strings to the redaction tests, does not fire, so the exemption list stays short enough to review.
- Exemptions live in `internal/repocheck/testdata/privacy-exemptions.yaml`: `version: 1` and a list of entries with `path` (exact, repository-relative), an optional `pattern` and a required `reason`, unknown fields refused, sorted by path then pattern with no duplicates, and a parse and encode round trip that reproduces the file. An entry with a pattern exempts only the findings in that file whose matched text contains it, so a second value beside an approved one still fails; an entry without a pattern exempts the whole file and is for files that are fixtures by design. An entry that matches nothing fails the test, so the list shrinks when the fixture does.
- CI runs the scan as its own `Secrets and private path scan` job in `check.yml` on `ubuntu-24.04`, so a finding fails fast and is named in the check list; the full `go tool nsgo test ./...` in `test.yml` runs it too.
- The scanner's own tests assemble their fixtures from pieces, so `privacy_test.go` does not contain the values it looks for and needs no exemption.

## Alternatives considered

- **gitleaks as a pinned tool in `tools/go.mod`**, as #1951 proposes: it has hundreds of maintained rules and scans commit history, not only the tree. It adds a dependency that needs a maintainer's approval, and it does not know this repository's own rules (private file names, home paths), so it would complement this test, not replace it. It is left for a follow-up pull request on #1951.
- **A broad generic rule (any `token:` or `secret=` followed by 20 characters)**, which the first version of this change used: it fired on dozens of test constants and generated wire vectors, which would have needed file-wide exemptions that also hide a real key added beside them.
- **Scanning the working tree with `fs.WalkDir`**: it reads ignored build output and caches, which never reach the repository, and misses nothing that `git ls-files` lists.

## Consequences

- A leaked credential or home path in a pull request fails CI before review, with the file, line, rule and value in the message; a real credential still has to be rotated, since removing it does not remove it from history.
- The shape-based rules miss credentials with no recognisable prefix that are not assigned to an obvious name; gitleaks would narrow that gap.
## Second slice: the release packages (#1951)

### Problem

The tree scan does not cover the second route a credential can take out of the repository: a build step that picks up a local file ships it inside an editor package to every user.

### Decision

The link refusal, the skipped formats and the binary handling below were revised once the scan met the packages nsgo build really writes: see [Package scan against the packages nsgo build really writes](../bug-fix/2026-11-29-pkgscan-real-packages.md).

- `internal/pkgscan` unpacks a package into a temporary directory and runs `repocheck.ScanPrivacy` — the same exported rule set the repository scan uses — over every file in it. The rules live in `internal/repocheck/privacy.go` next to the test that keeps them honest.
- It unpacks what `archive/zip` and `archive/tar` can: `.zip`, `.tar` (`.tar.gz`, `.tgz`, and the `.pkg.tar.gz` the Linux packages use), and `.deb` (its ar container is parsed in Go; nsgo build always writes a gzip-compressed `data.tar.gz`, and a non-gzip data member is reported as unscannable rather than silently passed).
- `.dmg`, `.exe` installers and `.AppImage` are reported as skipped, not failures: the standard library cannot unpack them, and pulling in a disk-image or squashfs reader for a scan is out of scale. The files beside the packages (`.sha256`, `install.sh`, `install.ps1`, the appcast `.xml`) are scanned as loose files.
- The unpacker refuses absolute paths, `..` segments, backslashes, control characters, symbolic and hard links, special file types, entries over 256 MiB and packages unpacking to over 1 GiB, and rejects entries whose content is longer than their header declares.
- No exemptions apply inside packages: a package is a shipped artifact, not a fixture, so any finding fails.
- The scan runs twice: in the editor matrix after the packages are collected and before they are uploaded as artifacts, and again in the publish job after the checksums are verified and before anything is uploaded. The publish job therefore grows a checkout and a Go setup, because `go run ./internal/pkgscan` is the scanner.
- Its tests assemble `.zip`, `.tar.gz` and `.deb` fixtures from pieces (a `..` entry, a symlink, a control-character name, an undersized entry, a fake cloud key, clean packages, and the unscannable formats), so the test file does not contain the values it looks for.

### Alternatives considered

- **A shell unpacker (`bsdtar`, `7z`, `dpkg-deb`)**, as the issue's first draft feared: the unpacker is the security boundary here, and a Go refusal of `..` entries is auditable in one file.
- **Skipping the publish-job scan because the editor matrix already scanned the same bytes**: the two scans sit on either side of artifact upload and checksum verification; the second one covers an artifact that changed in between, and the issue's acceptance asks for the scan before publishing.
- A new placeholder user name or a new synthetic fixture needs either a name that is already a placeholder or an exemption with a reason, which is the review step the list exists for.
