### Added

- `pkg/online/netplay`: `Pacer`, `CongestionConfig`, `AckTracker`, `AckHeader` and `SplitDatagram`, building blocks for reliable endpoints that pace datagrams at a deterministic AIMD byte rate, coalesce reliable messages under the MTU with a 2-byte length prefix each, and piggyback a 64-bit selective acknowledgement; no transport uses them yet (#1715).
