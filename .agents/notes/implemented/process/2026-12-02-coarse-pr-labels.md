# Agent Note: Pull requests get only labels a person acts on

Status: implemented

## Problem

`.github/labeler.yml` gave every flat package under `pkg/` its own `pkg/<name>` label, about 100 rules in all, and `TestLabelerCoversEveryPackage` required one for each new package. It also applied `documentation`, `area/agents` and `area/skill`.

A wide pull request therefore carried a dozen or more labels, and the list of open pull requests was hard to read. The repository's rules require every change to update docs, notes and the skill, so the last three labels told pull requests apart from nothing. On 2026-12-02, `documentation` was on 62 and `area/agents` on 60 of the 64 open pull requests.

## Decision

The labeler applies one path label, `dependencies`, which marks the few pull requests that change a `go.mod`, `go.sum`, `go.work` or `package.json`. The type label from the title (`enhancement`, `bug`), `breaking`, `conflict` and `skip-changelog` are unchanged. `pr-triage.yml` no longer applies `size/*`.

Packages are named by the Conventional Commit scope in the title, which `pr-triage.yml` already enforces. `TestLabelerKeepsCoarseAreas` in `internal/repocheck/catalog_test.go` fails if `.github/labeler.yml` applies any other label, so path rules do not grow back one package at a time.

The `pkg/*`, `area/*`, `documentation` and `size/*` labels stay in the repository. Issues use the `pkg/*` labels for triage, and `agent-eval.yml` opens issues with `area/agents` and `area/ci`. Open pull requests had the dropped labels removed once when this landed.

The first step of this change kept six coarse area labels (`area/examples`, `area/template`, `area/website`, `area/tools`, `area/ci`, `dependencies`) and `size/*`. On the same day, `size/XL` was on 52, `area/tools` on 33 and `area/website` on 32 of the 64 open pull requests: agent pull requests are large and regenerate schemas and budgets. Those labels told as little apart as the per-package ones, so they were dropped too.

## Alternatives considered

- **Keep per-package labels and drop only the noisy ones**: this keeps a filter by package, but a cross-package pull request still gets one label per package. Searching titles by scope (`feat(editor` and similar) gives the same filter.
- **Keep six coarse area labels and `size/*`**: this says roughly where a change lands. In practice about half the open pull requests carried `area/tools`, `area/website` and `size/XL` together, so the row grew back without telling pull requests apart.
- **Group packages into a dozen domain labels**: this gives shorter rows than per-package labels. It needs a mapping that every new package has to join, and that mapping is the same upkeep that made the old rules grow.

## Consequences

A pull request's labels say its type, whether it breaks the API, whether it conflicts, whether it changes dependencies and whether it skips the changelog, usually one to three labels. Filtering by package or area works through the title scope and the changed files instead of labels. Adding a package no longer touches `.github/labeler.yml`.
