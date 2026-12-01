# Agent Note: Refresh root module zip budget for editor tooling

Status: implemented

## Problem

The editor rig, GridMap, and tileset tooling adds files to the root module zip. The previous budget was based on the smaller pre-change module and rejected the current 35,580,411-byte archive.

## Decision

Set the root module zip limit to 37,359,432 bytes, which is the measured archive rounded upward with five percent headroom. Set the file-count limit to 7,400, which gives the 7,025-file baseline the same five-percent headroom policy as the byte limit.

## Alternatives considered

- Exclude the new editor files from the root module: rejected because they are part of the root package and must ship to module consumers.
- Raise the limit only by the observed overflow: rejected because it would remove the established five-percent headroom policy.

## Consequences

The current module archive passes while retaining room for small intentional growth. Future additions remain visible when they exceed the refreshed limit.
