### Added

- `pkg/online/netplay`: `WebSocketTransport.ResumeToken` and `DialWebSocketResume`, joined by `UDPClient.ResumeToken` and `DialUDPResume`, return and present an opaque base64url credential from a new client object, so a reloaded page or restarted app resumes its session within the server's grace period on native and WebAssembly builds; a malformed token returns `ErrInvalidResumeToken` (#1692).
- `pkg/online/netplay`: `WebSocketServer.ExtendGrace` and `UDPServer.ExtendGrace` give one peer a longer grace window than `Auth.GracePeriod`, capped by `Auth.MaxGracePeriod`, so a room can hold a seat longer for a ranked match (#1692).
