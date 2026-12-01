# Agent Note: Plugin resource kinds and custom bus effects

Status: implemented

## Problem

Two core YAML formats in `nsgo-dev/game` were closed unions that runtime plugins could not extend:

1. `resource.New`, `resource.Parse`, `resource.kindOf`, and `resource.Library.Reload` switched over a fixed list of built-in resource kinds. Even though `resource.Resource` was already satisfiable by any external struct embedding `resource.Header`, a plugin defining its own YAML asset format (such as a dialogue graph or loot table) could not load, hot-reload, or assign UIDs to it through `resource.Library`.
2. `sound.BusEffect` is an open Go interface accepted by `sound.Mixer.SetGroupEffects`, but both `resource.BusEffect` (in `busLayout` files) and `project.Effect` (in `game.yaml`) enumerated only built-in effects, forcing plugins with custom DSP effects to configure them in Go instead of project YAML.

## Decision

Extend the process-global registries of `pkg/resource` and `pkg/sound` with strict `<plugin>.<name>` namespacing, add a `custom` arm to both YAML bus-effect unions, and wire both registries into `gameplugin.Install` alongside the existing runtime plugin contract in [runtime-plugin-contract](2026-11-27-runtime-plugin-contract.md).

### Namespaced-kind and effect-name contract

- **Namespace syntax**: Every plugin-registered resource kind (`resource.RegisterKind`) and custom bus effect (`sound.RegisterEffect`) must use `<plugin>.<name>` form:
  - `<plugin>` is 1 to 64 lower-case ASCII letters, digits, and `-`, starting with a letter or digit (matching `manifest.ValidateName`).
  - `<name>` is 1 to 64 bytes of dot-separated non-empty segments, each starting with an ASCII letter or digit and containing `[a-zA-Z0-9_-]`.
  - Built-in resource kinds and built-in bus effect names (including `custom`) can never be overridden, and duplicate registrations fail.
- **Actionable missing-plugin diagnostics**: Opening a resource file whose `type` is an unregistered `<plugin>.<name>` kind, or validating a `custom` bus effect whose `type` is an unregistered `<plugin>.<name>` name, fails with an error and `loaderr` fix that name both the missing kind/effect and the `<plugin>` prefix rather than reporting a generic `"unknown type"`.
- **Shared header invariants**: `resource.Parse` and `resource.Encode` validate `r.header().validate(...)` in addition to calling `r.Validate()`, so `type`, `version: 1`, and `uid` rules apply uniformly to plugin resource kinds even when a plugin's own `Validate` only checks domain fields. `Header.Validate(want)` is exported so plugin `Validate` methods can invoke the same check directly.
- **In-place `Library.Reload` and `kindOf`**: `resource.RegisterKind` verifies that `KindSpec.New(NewHeader(kind))` returns a non-nil pointer to a struct with a non-nil `Header` and matching `Kind()`, recording its `reflect.Type`. `Library.Reload` falls back to `reflect.ValueOf(old).Elem().Set(reflect.ValueOf(r).Elem())` for registered kinds so all existing holders see reloads in place, and `kindOf[T]` matches registered pointer types for accurate `ParseAs`/`LoadAs` mismatch errors.

### Custom bus effect YAML format and schema

- **Wire/file shape**: Both `resource.BusEffect` and `project.Effect` add `Custom *CustomEffect` (`yaml:"custom,omitempty"`), where `CustomEffect` has `Type string` (`yaml:"type"`) and `Params map[string]any` (`yaml:"params,omitempty"`).
- **Load-time factory validation**: Validating a `custom` effect calls `sound.BuildEffect(c.Type, c.Params)` (passing a defensive deep clone of `Params` so a factory cannot mutate the parsed config). Factory errors fail at parse/validate time with a `loaderr` field path (`...custom.params`, or `...custom.params.<field>` when the factory returns a `*loaderr.Error` naming a parameter field).
- **Deterministic encoding**: `CustomEffect.MarshalYAML` emits `type` first and encodes `params` (omitted when empty) recursively sorting every mapping's keys in strict byte order (`strings.Compare`), guaranteeing identical round-trips independent of Go map iteration order and `yaml.v3`'s numeric-run comparator.
- **JSON Schema**: `tools/gameschema` reflects `project.CustomEffect` in `game.v1.json` as an object with required `type` (`minLength: 1`) and free-form `params` object (`additionalProperties: {}`), because parameter schemas are defined by installed plugins.

### Runtime plugin installation (`pkg/gameplugin`)

- `gameplugin.Plugin` adds `ResourceKinds []resource.KindSpec` (slice order) and `BusEffects map[string]sound.EffectFactory` (sorted key order), keeping `APIVersion = 1` because both fields are purely additive.
- `gameplugin.Install` pre-validates all `ResourceKinds` (`resource.ValidateKindSpec`) and `BusEffects` (`sound.ValidateEffectName`, non-nil factory) in Phase 1, then checks and commits `PixelFX`, `ResourceKinds`, and `BusEffects` atomically under a single `globalRegMu` in Phase 2 using `(Name, Module)` ownership tables. Re-installing the same plugin on a fresh `Host` is idempotent; any cross-plugin or direct-registration conflict fails before mutating any registry.

## Alternatives considered

- **Flattening custom bus effects as arbitrary top-level YAML keys (`- dynakit.compressor: {ratio: 4}`)**: Would force `BusEffect` and `project.Effect` to drop strict `KnownFields(true)` struct decoding or hand-write custom YAML unmarshalers, weaken `game.v1.json` schema validation against typos in built-in effect names, and complicate editor/tooling inspection. Keeping a single `custom: {type, params}` arm preserves `KnownFields(true)` on every built-in effect and produces a clean JSON Schema.
- **Validating `custom` effect parameters lazily in `Effect()` / `BusEffect()` instead of during `Parse` / `Validate`**: Would allow typos and out-of-range plugin effect parameters to slip past `project.Parse`, `resource.Parse`, and `game check`, only failing silently (`nil` effect) at runtime. Calling `sound.BuildEffect` inside `Validate` surfaces bad parameters immediately with exact YAML line and field paths.
- **Requiring a per-`Library` resource kind registry instead of process-global `resource.RegisterKind`**: Would break top-level `resource.Parse`, `resource.ParseAs`, `resource.New`, and `pkg/tooling/refs` UID scanning (`resource.Kinds()`), and diverge from `pixelfx` and `input.RegisterTouchControlKind`. Process-global registration with `(Name, Module)` ownership in `gameplugin.Install` keeps every entry point consistent while remaining safe across repeated test installs.

## Consequences

- **Benefits**: Plugins can ship first-class YAML resource formats (with `uid`, `resource.Library` sharing, `LoadAs`, hot reload, and `refs` scanning) and custom DSP bus effects (usable in both `busLayout` files and `game.yaml`) wired automatically by `gameplugin.Install`.
- **Costs and constraints**: Because `resource.RegisterKind` and `sound.RegisterEffect` are process-global, tests that register plugin kinds or effects must use distinct namespaced identifiers, and `pkg/resource/resource_test.go` checks built-in testdata coverage only against non-dotted built-in kinds. Projects using plugin resource kinds or custom bus effects must register the providing plugins before calling `resource.Parse` or `project.Parse`.
