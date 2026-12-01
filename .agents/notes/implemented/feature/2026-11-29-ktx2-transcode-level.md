# Agent Note: Incremental KTX2 transcoding

Status: implemented

## Problem

KTX2 transcoding converted every mip level in one call, preventing callers on single-threaded targets from spreading work across frames.

## Decision

`Texture.TranscodeLevel` converts one validated mip level and preserves the existing fast path when source and target formats match. `Transcode` delegates to it after applying the whole-texture memory limit.

## Alternatives considered

Changing `Transcode` to return a stateful iterator would break existing callers. A per-level method preserves the batch API while enabling incremental loaders.

## Consequences

Asset loaders can schedule one level per frame or budget without duplicating format checks. Direct UASTC/ETC1S block transcoders and sub-level stepped loading landed in [Direct UASTC/ETC1S KTX2 transcoding and stepped loading](2026-12-02-ktx2-direct-transcoding-and-stepped-loading.md).
