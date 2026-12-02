### Added

- `pkg/online/liveops`: expand `LoadFunnel` with canonical web and native startup stages (`page_open` through `playable`), `MarkLoader`, `RecordStartup`/`SyncStartup` (#1625), `AttachHost`/`HandleHostEvent` (`loadStage` host bridge, #1486), `SetBytes`, `SetGPUBackend`, `SetPageHidden`, `SetFirstAssetGroupDuration`, `Flush`, `Close`, monotonic non-negative duration guards, strict consent gating with in-memory queueing until consent is decided and automatic flush/drop on grant/denial, and documented host module JS snippet for anonymous `pagehide` abandon counts (#1487).
