### Added

- `game/pkg/online/netplay`: `UDPServer` and `UDPClient` (via `Auth.Congestion`, `DialOptions.Congestion`, `SetCongestionConfig`, and `CongestionConfig`) and opt-in `RelayTransport` (via `RelayTransportConfig.Congestion`, `SetCongestionConfig`, and `CongestionConfig`) now implement per-peer delay/rate congestion control, shared reliable/unreliable send-budget pacing, small-message coalescing up to MTU, 3-SACK fast retransmit, piggybacked ACKs (`udpPacked` `0xC0` / `udpServerPacked` `0xC1` and `RelayPacked` `0x04`), and delayed idle ACKs (#1715).
- `game/pkg/online/netplay`: `CongestionConfig` adds `UnreliablePolicy` (`UnreliableDrop` default, `UnreliableRefuse` returning `ErrCongestionBudget`) and `MaxUnreliableQueueBytes`; `LinkStats` adds `SendRate`, `QueuedBytes`, and `DrainTime`; `LoopbackConfig` adds `Bandwidth`, `MaxQueueBytes`, `MaxQueuePackets`, and `ImpairReliable` (#1715).
- `game/pkg/online/netplay/wire`: added `UDPPackedAck`, `UDPPackedItem`, `UDPPackedPayload` (`UDPDatagramType` `packed = 192`, `server_packed = 193`) and `RelayPackedItem` / `RelayPacked` (`RelayBody` tag `4`) with matching Go and TypeScript codecs and golden vectors (#1715).
- `game/pkg/online/gameserver`: `LinkCollector` exports `nsgo_net_link_send_rate_bytes_per_second`, `nsgo_net_link_queued_bytes`, and `nsgo_net_link_drain_seconds` (#1715).

### Changed

- `game/pkg/online/netplay`: `LinkStats` struct gains `SendRate int64`, `QueuedBytes int64`, and `DrainTime time.Duration` (#1715).
