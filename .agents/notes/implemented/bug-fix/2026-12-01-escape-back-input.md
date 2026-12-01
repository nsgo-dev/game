# Agent Note: document Escape and back handling

Status: implemented

## Problem

Escape is delivered to `WatchKeys` while NSGo also treats it as the back key. A project that binds Escape to pause and handles `Scope.OnBackPress` can therefore pause and navigate away from the same press.

## Decision

Document the interaction in the input API comment, the input guide, and the `game.yaml` input field reference. Recommend leaving Escape unbound for pause and menu actions and handling back through `OnBackPress`.

## Consequences

Games can avoid the double handling without changing input behavior or adding a project-check warning that would need to reason about runtime back handlers.

## Alternatives considered

Adding a `game check` warning was rejected because the static project file cannot know whether a runtime scope installs an `OnBackPress` handler; the documentation applies to both cases without a false positive.
