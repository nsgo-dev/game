# Agent Note: feature examples

Status: implemented

## Problem

Several important packages lacked a small, discoverable runnable feature entry point.

## Decision

Add an asset-free effects-chain feature sample guide as the first incremental example. It is a README with the `postfx` chain and reference-picture calls, linked from the postfx guide in both languages; the `effects` package it first named was folded into `postfx`, and the leftover `effects.md` pages were removed with it. It is not yet a runnable app with a smoke test or web build, which #1709 still asks for.

## Consequences

New contributors have a minimal place to start when evaluating effect-chain APIs without downloading art.

## Alternatives considered

- Copy a full game template, which obscures the package API and increases smoke-test cost.
- Add screenshots only, which does not provide runnable guidance.
