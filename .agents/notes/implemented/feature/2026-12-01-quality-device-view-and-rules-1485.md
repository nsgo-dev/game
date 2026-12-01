# Agent Note: DeviceFromView and idiom device rules for quality

Status: implemented

## Problem

A game with a `gpu.View` receives its device in `OnReady` and can fill `quality.Device.GPU` from it, but `DeviceFromEnv` cannot: the device exists only inside the GPU view. Every caller has to duplicate the copy from `Device.Capabilities()`, and a web game had no way to overrule the idiom defaults `Classify` picks for browsers: a `quality.yaml` device rule needed a model, and the web reports no device model.

## Decision

`quality.DeviceFromView(env, dev)` returns `DeviceFromEnv(env)` with `GPU` set from `dev.Capabilities()`, and leaves `GPU` nil when `dev` is nil.

`Classify` starts any device whose known GPU lacks compute or compressed texture formats at Low on every OS, not only on the web.

`quality.DeviceRule` matches a device on an optional model prefix, an optional OS and an optional `idiom` (`phone`, `tablet`, `desktop`, `mac`, `tv` or `watch`). A rule must set a model or an idiom, and the first matching rule still wins. The quality YAML moves to version 2 because a version 1 rule required a model and did not know `idiom`; the older format is refused rather than guessed at.

## Alternatives considered

### Keep GPU classification web-only

The previous slice applied the capability check inside the web branch because only the web lacked model data. A desktop GPU without compute is equally weak, and the check is unreachable on native unless the game supplies a device, so applying it on every OS is consistent with what the capability means.

### Make `idiom` a `*core.Idiom` or a numeric `core.Idiom`

`core.IdiomPhone` is the zero value of `core.Idiom`, so an omitted field could not be told from a phone rule, and a file would hold an opaque number. A text enum with `IdiomAny` as its zero value keeps an omitted rule readable and refuses unknown names.

### Require a model and use the idiom only as an extra filter

That cannot override the web defaults in a quality file: browsers report no model, so an idiom-only rule is the only way a web game can say how its phones and tablets start.

## Consequences

`DeviceFromView` keeps the capability copy in one place for the `OnReady` path; a game that builds its own device still sets `Device.GPU` itself. Native classification is unchanged unless a game supplies a GPU device, and a `version: 1` quality file stops loading until it changes its version, which the guide shows. A rule that sets neither a model nor an idiom matches nothing even when a `Config` is not validated, so an accidental zero rule cannot place every device.

The web capability classification from the earlier slice is [Capability-aware web quality classification](../architecture/2026-11-29-web-quality-classification-1485.md).
