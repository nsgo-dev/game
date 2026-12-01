### Added

- `game/quality`: `DeviceFromView` fills `Device.GPU` from a `gpu.View`'s `OnReady` device, and device rules can match a web operating system by idiom without a model (#1485).

### Changed

- `game/quality`: a device whose known GPU lacks compute or compressed texture formats starts at Low on every operating system, not only on the web, and the quality YAML schema moves to version 2, so a `version: 1` file must change its version (#1485).
