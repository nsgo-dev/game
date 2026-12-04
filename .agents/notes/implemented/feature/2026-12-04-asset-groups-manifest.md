# Agent Note: Asset groups manifest

Status: implemented

## Problem

Asset groups are currently assembled through Go calls, so a project cannot declare reusable include and exclude globs or labels in a reviewable text file.

## Decision

Add a strict version 1 `assets/groups.yaml` parser and canonical encoder. A manifest declares named groups, relative include and exclude globs, and optional labels. Validation rejects unknown fields, duplicate names or labels, malformed globs and absolute or parent-traversing paths before any filesystem is mounted.

## Alternatives considered

Parsing directly into manager state would couple a file format to the current per-group loading implementation and make future shared reference counting harder to evolve. This slice keeps the document contract independent so matching and cache lifetime can build on it.

## Consequences

Tools and editors can validate and round-trip group declarations now. The manager still loads groups through its existing API until the reference-counted cache work lands.

## Verification

`go tool nsgo test ./pkg/assets -run TestGroups` and `go tool nsgo check ./pkg/assets` cover the parser, canonical round trip and invalid field paths.
