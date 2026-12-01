# Agent Note: Persist opaque resume tokens

Status: implemented

## Problem

Session resume state lived only inside a client transport object, so a reloaded browser or restarted app could not present it to the server and joined as a new peer while its old session held a seat for the grace period (#1692). The grace period was also one value for every peer in a transport, so a room could not give a ranked-match seat a longer window than a casual lobby.

## Decision

`WebSocketTransport.ResumeToken` and `UDPClient.ResumeToken` encode a version byte, the peer ID (little endian) and the resume secret as unpadded base64url on native and WebAssembly builds. `DialWebSocketResume` and `DialUDPResume` decode the token and seed the transport's `resumeState` before the first handshake, through the same dial path the plain dial functions use, so the handshake bytes do not change. A malformed token, one with another version byte, or one naming peer 0 returns `ErrInvalidResumeToken` without dialing. A well-formed token the server no longer honors (grace period over, or secret already rotated by a later handshake) follows the server's existing rule and becomes a fresh join that `Auth.Verify` checks.

`WebSocketServer.ExtendGrace(peer, d)` and `UDPServer.ExtendGrace(peer, d)` raise one session's grace period to at least `d` from its drop, clamped to `Auth.MaxGracePeriod` when that is nonzero. The grant lives on the server's `session` record, not in `Auth`, so it is per peer; it applies to the next drop when the peer is still connected and extends the current window when it is already inside it, and it never shortens a window. `Auth.MaxGracePeriod` caps only extensions, so a value below `Auth.GracePeriod` leaves the default window intact and makes extensions a no-op.

## Alternatives considered

- Expose the resume secret directly: rejected because callers should treat the value as one opaque credential and the layout may change.
- No version byte: rejected because the issue already anticipates a server epoch in the token, and a stored token from an older build must be refused rather than misread.
- Change the handshake wire format: rejected because the existing resume fields already carry the required state.
- Carve one grace value out of `Auth.GracePeriod` per leave instead of a per-session grant: rejected because `Auth` is shared by every peer and the decision belongs to the game, which learns about the drop from `NextEvent`.
- Let `ExtendGrace` shorten a window: rejected because it names an extension and a room can already choose a short `Auth.GracePeriod` for everyone; shortening would also race the drop event delivery.

## Consequences

Games persist the token after every welcome and resume from a new client object. The token has the same lifetime and security requirements as the server's grace period. `resume_token_native_internal_test.go` and `resume_token_udp_native_internal_test.go` cover resume from a new object, refusal of a rotated token and fallback past the grace period on both transports; `grace_native_internal_test.go` covers `ExtendGrace` from a connected peer, from inside the grace period, and the configured cap. `ws_js_resume_test.go` exercises the WebAssembly WebSocket path against a fake browser socket.
