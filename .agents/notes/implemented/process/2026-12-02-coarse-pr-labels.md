# Agent Note: Pull requests get coarse area labels only

Status: implemented

## Problem

`.github/labeler.yml` gave every flat package under `pkg/` its own `pkg/<name>` label, about 100 rules in all, and `TestLabelerCoversEveryPackage` required one for each new package. It also applied `documentation`, `area/agents` and `area/skill`.

A wide pull request therefore carried a dozen or more labels, and the list of open pull requests was hard to read. The repository's rules require every change to update docs, notes and the skill, so the last three labels told pull requests apart from nothing. On 2026-12-02, `documentation` was on 62 and `area/agents` on 60 of the 64 open pull requests.

## Decision

The labeler applies six coarse labels: `area/examples`, `area/template`, `area/website`, `area/tools`, `area/ci` and `dependencies`. The title-derived type labels, `breaking` and `size/*` from `pr-triage.yml` are unchanged.

Packages are named by the Conventional Commit scope in the title, which `pr-triage.yml` already enforces. `TestLabelerKeepsCoarseAreas` in `internal/repocheck/catalog_test.go` fails if `.github/labeler.yml` applies any other label, so per-package rules do not grow back one package at a time.

The `pkg/*`, `documentation`, `area/agents` and `area/skill` labels stay in the repository. Issues use the `pkg/*` labels for triage, and `agent-eval.yml` opens issues with `area/agents` and `area/ci`. Open pull requests had the dropped labels removed once when this landed.

## Alternatives considered

- **Keep per-package labels and only drop the noisy ones**: this keeps a filter by package, but a cross-package pull request still gets one label per package. Searching titles by scope (`feat(editor` and similar) gives the same filter.
- **Group packages into a dozen domain labels**: this gives shorter rows than per-package labels. It needs a mapping that every new package has to join, and that mapping is the same upkeep that made the old rules grow.

## Consequences

A pull request's labels say its type, size and which coarse parts of the repository it touches. Filtering pull requests by package works through the title scope instead of a label. Adding a package no longer touches `.github/labeler.yml`.
