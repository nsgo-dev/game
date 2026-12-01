### Added

- `pkg/online/netplay`: bind sessions to accounts and enforce one live session per account through `Auth.Identify`, `Auth.DuplicateLogin` (`ReplaceOld` default or `RejectNew`), `RejectAlreadySignedIn`, `PeerEvent.Account`, and `Account` / `PeerByAccount` on `WebSocketServer`, `UDPServer`, and `WebTransportServer` (#1324).
