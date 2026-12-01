### Added

- `game/pkg/online/netplay` and `game/pkg/online/netplay/wire`: the connection handshake is version 2. The hello carries the client's build string, a refusal carries a `RejectCode` and an optional retry hint, and `Auth.VerifyHello` plus `Auth.MinClientVersion` let a server refuse outdated clients with `RejectUpdateRequired`; clients pass a build through `DialOptions` to `DialWebSocketWith`, `DialUDPWith` and `DialWebTransportWith`, and a version-1 client still reads the old-layout rejection as `RejectHandshakeVersion` (#1323).

### Changed

- `game/pkg/online/netplay/wire`: `HandshakeHelloVersion`, `HandshakeWelcomeVersion` and `HandshakeRejectVersion` are 2, so a version-2 client refuses a version-1 server's welcome and both ends upgrade together (#1323).
