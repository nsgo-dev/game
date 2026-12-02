# Agent Note: Optional CI integrations tolerate GitHub API quota outages

Status: implemented

## Problem

The Welcome workflow and CodeQL result upload use the repository's shared GitHub installation API quota. When another workflow exhausts that quota, an optional greeting or a pull request-only CodeQL upload fails and leaves a red check even though no repository check failed.

## Decision

The Welcome workflow treats a failed lookup or comment as a skipped optional greeting and exits successfully. CodeQL allows an Analyze upload failure on pull requests to become non-blocking while keeping pushes to `main` strict, so the default branch still records an API or analysis failure.

## Alternatives considered

- **Keep failing the workflows**: this preserves the raw API error but makes unrelated pull requests red during quota exhaustion.
- **Make CodeQL non-blocking on every event**: this removes the signal from the default branch, where the security record must remain strict.

## Consequences

Pull requests no longer receive false failures from optional API integrations during quota exhaustion. A pull request can temporarily lack an uploaded CodeQL result until a later run succeeds, and a greeting may be skipped. Pushes to `main` continue to expose CodeQL failures.
