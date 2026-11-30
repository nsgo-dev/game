# Agent Note: Synchronize change-stream notification assertions

Status: implemented

## Problem

The change-stream test consumed exactly two agent notifications and only recorded the URI of each. Duplicate notifications could leave a valid agent notice queued, so the following person-selection assertion consumed the stale notice and failed intermittently.

## Decision

The test now waits with a bounded timeout until it has observed one revised scene notice and one revised selection notice from the agent. The person assertion also ignores a delayed agent notice while it waits for the expected selection update. Unexpected authors, URIs, missing revisions, and timeout remain failures.

## Alternatives considered

Increasing the fixed number of reads would still depend on notification ordering and could consume too many or too few messages. Changing the production notification stream would alter a working contract, so the synchronization belongs in the test.

## Consequences

The test verifies the same author and revision metadata while tolerating asynchronous duplicate delivery. The timeout prevents a broken notification stream from hanging CI.

## Verification

The focused change-stream test passes under `go tool nsgo test` with the race detector across 200 repetitions.
