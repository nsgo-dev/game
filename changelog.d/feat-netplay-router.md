### Added

- `game/online/netplay`: add `Router`, `SubTransport` (`Router.Sub`), typed zero-allocation `Handle` / `Send`, middleware chaining (`Router.Use`), reserved built-in message IDs (`KindReplication`..`KindRelay`, `1..15`), and unknown/malformed envelope counters (#1316).
- `game/online/netplay/wire`, `game check`: add `module: {name, base, range}`, per-message explicit `id`, and permanent `retired` IDs to `*.wire.yaml` (and `wire.v1.json`), emit `<Message>ID` constants plus `AppendWire`/`DecodeWire` methods in `game wire`, and validate duplicate, out-of-range, reserved, and retired IDs in `game check` (#1316).
