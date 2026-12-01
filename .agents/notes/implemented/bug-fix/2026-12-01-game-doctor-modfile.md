# Agent Note: game doctor parses module declarations

Status: implemented

## Problem

`game doctor` used substring checks for `go.mod`, which missed tools declared in a `tool (...)` block and could treat a module named only by a replacement as required. Malformed files also produced misleading follow-on findings.

## Decision

Parse `go.mod` with `golang.org/x/mod/modfile`. Match tool paths from `File.Tool` and required module paths from `File.Require`. A parse failure emits one module-file finding and stops module-dependent checks.

## Consequences

Block and single-line tool declarations are handled consistently, and replacement-only paths do not satisfy required-module checks. The parser dependency is already present in the module graph. A malformed module reports its syntax error without unrelated project findings.

## Alternatives considered

Keeping substring checks was rejected because Go's block syntax and replacement directives cannot be distinguished reliably from text.
