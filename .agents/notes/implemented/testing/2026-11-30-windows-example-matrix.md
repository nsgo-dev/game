# Agent Note: Run every example module on Windows

Status: implemented

## Problem

The Windows examples job tested only Cave Run and the tutorial. The dynamic `examples` matrix ran every example module on Linux, while Windows coverage for the other modules stopped at cross-target checking.

## Decision

Reuse `example-list` for the Windows test job, so every `examples/<name>/go.mod` is tested on `depot-windows-2025-4`. The job keeps the Windows line-ending reset and uses a 25-minute timeout to match the root Windows test budget.

## Alternatives considered

- **Keep only Cave Run and tutorial on Windows**: rejected because the issue requires every example module to execute on Windows, and the remaining examples can exercise path, process and filesystem behavior that cross-target checking cannot run.
- **Maintain a second hand-written Windows example list**: rejected because it would drift from the dynamic `example-list` matrix already used by the Linux job.

## Consequences

Each example module now has a Windows runtime test. Cave Run and tutorial retain their existing macOS and Windows coverage. The dynamic list remains the single source of example names.

## Verification

`actionlint` and the examples workflow scope checks pass locally. The Windows matrix itself is verified by CI.
