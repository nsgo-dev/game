# Agent Note: The website names the latest release from the repository's tags at build time

Status: implemented

## Problem

The home page of nsgo.games showed `v0.1.0` in its eyebrow and final title in all ten languages after v0.2.0 through v0.3.0 shipped. The number was written into every `website/src/copy/pages/<lang>.ts`, and `go run ./tools/changelog bump X.Y.Z` was the only thing that changed it, so any release cut without that step left the site naming an old release. The Website workflow also ran only on pushes that touched the site, so even a bumped number waited for the next website change to deploy.

## Decision

- The copy holds `{version}` in `home.eyebrow` and `home.finalTitle`; `release()` in `website/src/copy.ts` fills it from `__RELEASE_VERSION__`, the same placeholder pattern `count()` uses for `{n}`. No language's words hold this repository's version.
- `website/plugins/release.ts` defines `__RELEASE_VERSION__` as the highest `vX.Y.Z` tag by version, from `git tag --list 'v*'` at the repository root. Prerelease tags (`vX.Y.Z-rc.N` and any other suffix) are skipped.
- `vite build` fails when no release tag is visible, since a production page with a wrong or missing number is worse than a failed deploy. `vite dev` falls back to `vX.Y.Z`, which is plainly not a version.
- The Website workflow's checkout sets `fetch-tags: true`, and `bun run test` (`website/plugins/release.spec.ts`) asserts that the checked-out repository's tags name a release, so a checkout that loses the tags fails before the build.
- `release.yml` gets a `website` job that runs after a non-prerelease release is published and dispatches `website.yml` on `main` (`gh workflow run`, `actions: write`). A release created with `GITHUB_TOKEN` starts no `release`-event workflow, but `workflow_dispatch` is exempt from that rule, and running on `main` keeps the deploy inside the `github-pages` environment's branch policy, which allows only `main`.
- `tools/changelog bump` no longer rewrites `website/src/copy/pages`, which hold no version.
- `website/plugins/release.spec.ts` fails if any language's copy holds a literal `vX.Y` or `vX.Y.Z`, except NSGo's own minimum version (`NSGo v0.4.0+`), which is another module's requirement.
- The Vite plugin converts its repository URL with `fileURLToPath` before passing it to `git`, so local builds use a native Windows drive path instead of the URL pathname form (`/C:/...`).

## Alternatives considered

- **Keep the literal and rely on `changelog bump`**: no build-time logic and no dependency on tags. Rejected because it is the mechanism that left `v0.1.0` live through three releases; it also needs a website commit to redeploy.
- **Read the latest release from the GitHub API at build time**: names exactly what is published, including that a tag's release workflow succeeded. Rejected because a local build would need the network and a token for rate limits, and the tag is already the release's identity in this repository (`release.yml` publishes on the tag).
- **Fetch the version in the browser from the GitHub API**: always current with no redeploy. Rejected because the prerendered HTML would hold no version, the page would flash, and every visitor would spend GitHub's unauthenticated rate limit.
- **Trigger the Website workflow on `push: tags` or `release: published`**: no change to `release.yml`. Rejected because a tag-push run has `refs/tags/...` as its ref, which the `github-pages` environment refuses and which would build the tag's tree rather than `main`'s; and `release: published` never fires for a release created with `GITHUB_TOKEN`.
- **`fetch-depth: 0` in the Website checkout**: guarantees every tag with full history. Rejected because the site needs only the tag names, and the full history of this repository is far larger than one commit.

## Consequences

- **Benefits**: a release changes the site's number with no copy edit and redeploys it once published; a missing tag fails CI instead of publishing a wrong number.
- **Costs**: the build shells out to `git`, so building from a source archive without `.git` fails; build from a clone. A tag pushed without a published release (its release workflow failed) is still named, since the build reads tags rather than releases. The redeploy depends on the release workflow's `website` job; a release published by hand from the GitHub UI redeploys only with the next website push or a manual dispatch.
- **Cross-platform**: the repository path is decoded from the file URL before invoking `git`, so the tag lookup works on Windows as well as Unix.
