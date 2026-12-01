# Agent Note: Every library package is checked for examples

Status: implemented

## Problem

CONTRIBUTING.md and `docs/en/packages.md` promise runnable examples in every library package, but `internal/repocheck/examples_test.go` only checked a hard-coded list of 25 packages (#1559). A new package without examples passed, which is how 57 library packages ended up with none.

## Decision

`TestEveryPackageHasExamples` walks the root module the way `modulePackages` does (skipping `testdata`, `internal`, hidden and underscore directories and nested modules), treats a directory whose non-test files are all `package main` as a command, and fails for every other package whose `_test.go` files declare no top-level `Example` function. `TestPackagesWithoutExamplesFindsANewPackage` runs the same walk over a module made up in a temporary directory, so the walk itself is tested.

`exampleExemptions` lists any package that still has no example, with its reason and follow-up issue. The test fails on a stale exemption, so the list only shrinks: a change that adds a package's examples removes its entry. Being a service client is a reason to defer, never to exempt for good, because such a package still gets a compile-only example without `// Output:`. The first sweep added examples to 29 of the 57 packages, and the follow-up (#2614) added the remaining 28, six of them compile-only because they need a Postgres database or a running app with the Steamworks or EOS SDK; the list is now empty.

## Alternatives considered

- Keep the hand-written list and add the 59 packages to it. It checks today's packages, but the next new package is again unchecked, which is the bug.
- Write examples for all 57 packages in one change. It leaves no exemption list, but the remaining packages need fixtures (SQLite files, JWKS and WebSocket test servers, wasm modules, a running app scope) that make the change too large to review.

## Consequences

A new library package fails CI until it has an `Example`. `exampleExemptions` stays in the test as a place to record a reasoned, temporary deferral, and it is empty since #2614 finished the initial sweep.
