# Agent Note: Keyed YAML merge registration boundary

Status: implemented

## Problem

The keyed YAML merge implementation is needed by authoring tools, but format packages imported it through `init` registration files. Minimal game targets then linked the complete merge engine, pushing WebAssembly and Android binaries over their budgets.

## Decision

Keep format registration in `internal/yamlmerge/formats`, imported by the merge CLI and editor. Runtime packages expose their existing parse and encode functions but do not import the merge engine solely for registration.

## Alternatives considered

Adding more budget headroom would hide a tool dependency in shipped game binaries and make every target larger. Build tags on individual registrations would duplicate platform rules and leave the dependency boundary unclear.

## Consequences

The merge CLI and editor retain all keyed format registrations, while game runtime dependency graphs no longer include `internal/yamlmerge` unless the game explicitly imports an authoring tool. The sizeprobe WebAssembly build returns to the existing budget range; Android and Cave Run native libraries avoid the same merge-engine expansion.

## Verification

The internal YAML merge tests and game CLI merge tests pass. A release WebAssembly sizeprobe build measures approximately 7.5 MiB, matching the pre-change baseline.
