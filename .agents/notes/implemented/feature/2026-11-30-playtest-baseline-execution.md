# Agent Note: Execute declared playtest baselines

Status: implemented

## Problem

Playtest YAML already declared idle, reference, and degraded policies, but the runner only preserved those declarations. Reports could therefore claim a baseline existed without running it.

## Decision

`playtest.Run` reuses its validated seeded simulation factory for baseline passes. Reference win rate comes from the configured run, idle uses the no-input profile, and degraded wraps the configured bot with reaction scaling and deterministic action dropping. Baseline outcomes are written to the report and participate in the report's passed state. `Collector.Win` and `Collector.Lose` provide explicit outcome semantics while existing finished and failed outcomes remain compatible.

## Alternatives considered

Keeping baseline declarations as metadata avoids extra simulation cost but leaves the acceptance contract unverified. A separate baseline runner would duplicate seed and recording setup. The implementation reuses `Run` with baseline declarations disabled in recursive passes.

## Consequences

Baseline checks run deterministically over the same seeds and do not write duplicate recordings. Existing playtests without declarations retain their behavior. Baseline passes add simulation work when configured.

A template declares only the policies its playtest simulation can show. platformer2d and rpg2d declare an idle stall within `runs.maxDuration`, and shmup2d an idle loss within it, matching `TestIdleShipIsLost`. cards2d and puzzle2d declare no idle policy: `NewCardTournamentSim` plays both seats with the card AI and never reads input, and `NewPuzzlePackSim` finishes once every level is solvable by breadth-first search, so a run with no input ends `finished` in both and neither `lose` nor `stall` describes it. `Report.Summary` lists each baseline as MET or MISSED with its note and reports a failed baseline in its result line, because the summary is what `playtest.RunTest` prints when a report fails. Tests that shorten a template's `runs.maxDuration` to drive a fixture world clear the template's baselines, which describe the template's game and would otherwise exceed the shortened duration.
