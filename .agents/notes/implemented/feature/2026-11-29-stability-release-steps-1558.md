# Agent Note: Stability and release documentation

Status: implemented

## Problem

Package moves, NSGo types in stable signatures, and release version updates lacked a single documented policy.

## Decision

Extend bilingual stability policy with package move and NSGo compatibility rules and add dedicated releasing pages describing version pins, checks, changelog and tagging steps.

## Alternatives considered

- Leaving release knowledge in issue history makes it easy to miss version references.
- Treating NSGo type changes as ordinary dependency updates hides stable API compatibility impact.

## Consequences

Maintainers have a reviewable release checklist and explicit package compatibility rules. Automated version bump tooling and package-doc enforcement remain follow-up work.
