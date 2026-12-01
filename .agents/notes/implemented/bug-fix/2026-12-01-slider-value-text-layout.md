# Agent Note: Stable slider value readouts

Status: implemented

## Problem

Slider labels that include a changing value can change width while dragging. The old layout measured only the label and placed the track immediately after it, so the track moved as `0%` became `100%`. The knob center also reached the track edge, allowing its radius and border stroke to touch or cross the widget boundary.

## Decision

`Slider.ValueText` formats an optional right-aligned readout. Layout reserves the wider measured width of the formatted minimum and maximum values, keeping the track rectangle invariant across the range. The track endpoint is inset by the knob radius and theme border width so the knob remains inside the slider bounds.

## Alternatives considered

- Requiring callers to pad the label to its widest value: this keeps the old API but makes every caller duplicate range formatting and still leaves the knob boundary defect.
- Drawing the value without reserving layout space: this avoids an API change but allows text and the track to overlap and does not solve track movement.

## Consequences

The slider gains a small formatting callback and a stable readout contract. Intrinsic width increases when a value readout is configured, and custom text drawers receive the readout through the existing text drawing hook. Existing sliders without `ValueText` retain their prior label behavior while gaining the safer endpoint inset.
