# Agent Note: Capability-aware web quality classification

Status: implemented

## Problem

Web environments reported a generic OS and no useful CPU count, so every browser started at Medium quality. Phones and WebGL fallback devices could receive a desktop-sized first frame before measured adaptation reacted.

## Decision

`quality.Device` carries optional `gpu.DeviceCapabilities`. `Classify` starts web phones at Low and tablets at Medium. When capabilities are known, a web device without compute or without compressed texture formats starts at Low regardless of idiom. `DeviceFromEnv` reports zero CPUs for wasm so JavaScript's single runtime thread is not mistaken for hardware capacity. Native classification rules remain unchanged.

## Alternatives considered

### Keep all web devices at Medium and rely on frame adaptation

This avoids adding a capability field, but the first frames are the period when a web player decides whether to continue and adaptation has not collected a window. It leaves low-end browsers with a poor initial preset.

### Infer web hardware from `runtime.NumCPU`

Wasm reports a misleading process CPU count and browsers can mask hardware concurrency. Renderer capabilities are a direct signal for missing compute and compressed texture support, while idiom still separates phones and tablets.

## Consequences

Web games now choose a conservative first preset without changing native behavior. Callers that initialize a GPU can pass its capabilities into `Device` before constructing a selector. The field is optional, so existing callers and serialized quality configuration remain compatible. GPU capability values can be unknown, in which case the web fallback remains Medium for desktop and Low or Medium by idiom.

The follow-up that adds `DeviceFromView`, applies the capability rule on every OS and lets device rules match an idiom is [DeviceFromView and idiom device rules for quality](../feature/2026-12-01-quality-device-view-and-rules-1485.md).
