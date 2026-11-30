# Agent Note: Enforce template pins at release time

Status: implemented

## Problem

The release workflow's template-pin job ran for pull requests in `meta` check mode. Development templates intentionally pin the next game pseudo-version while waiting for its release. The job rejected that expected development state before a release tag could publish the semver version, so every pull request touching the release workflow failed even when the tag-time release gate was correct.

## Decision

The template-pin job runs only for release tags and workflow uploads of an existing tag. It still rejects pseudo-versions, missing game requirements, and versions unavailable through the public proxy and checksum database in both publishing modes. Pull-request dry runs continue to validate the workflow syntax and the other release checks without pretending that development templates are already repinned to a future release.

## Alternatives considered

- Allow the current pseudo-version during every run. This would weaken the release gate and could publish templates that cannot be resolved by a released project.
- Repin templates to the last release before every pull request. This would make development builds use an older game layer and break changes that require the next release.

## Consequences

Pull requests can update release workflow and release-preparation code without a false template-pin failure. A release tag cannot bypass template pin validation, and an upload to an existing tag checks the tag's own commit with the same public-proxy check.

## Verification

`actionlint` validates the workflow condition, and the release workflow’s existing `release` job still requires `template-pins` to succeed whenever mode is `release` or `upload`.
