//go:build !js

package netplay

import (
	"errors"
	"testing"
	"time"
)

// ExtendGrace lets a game keep one peer's seat past Auth.GracePeriod: here the room grants a longer window while the peer is still connected, the client comes back after the default expired, and the configured cap holds even when a later call asks for more.
func TestWebSocketExtendGraceKeepsAPeerPastTheDefault(t *testing.T) {
	clock := newFakeClock()
	auth := tokenAuth(clock, 2*time.Second, nil)
	auth.MaxGracePeriod = 10 * time.Second
	srv, url := listenWS(t, auth)

	first, err := DialWebSocket(url, []byte("good"))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = first.Close() })
	id := first.LocalID()
	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerJoined, Peer: id}) {
		t.Fatalf("event = %+v, want joined", ev)
	}
	stored := first.ResumeToken()
	if stored == "" {
		t.Fatal("ResumeToken is empty after the welcome")
	}

	// The room extends the window while the peer is still connected, so it applies when the connection drops.
	if err := srv.ExtendGrace(id, 8*time.Second); err != nil {
		t.Fatalf("ExtendGrace: %v", err)
	}
	cutWS(first)
	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerDropped, Peer: id}) {
		t.Fatalf("event = %+v, want dropped", ev)
	}
	clock.Advance(5 * time.Second) // past the 2-second default, inside the extended 8 seconds
	if ev, ok := srv.NextEvent(); ok {
		t.Fatalf("event = %+v, want the extended peer still inside its grace period", ev)
	}

	second, err := DialWebSocketResume(url, []byte("good"), stored)
	if err != nil {
		t.Fatalf("resume dial: %v", err)
	}
	t.Cleanup(func() { _ = second.Close() })
	if second.LocalID() != id || !second.Resumed() {
		t.Fatalf("resume dial ID=%d resumed=%v, want %d resumed", second.LocalID(), second.Resumed(), id)
	}
	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerResumed, Peer: id}) {
		t.Fatalf("event = %+v, want resumed", ev)
	}
	if err := srv.ExtendGrace(id, 0); err != nil {
		t.Fatalf("ExtendGrace with a non-positive window: %v", err)
	}

	// Auth.MaxGracePeriod caps a later, larger request instead of granting it.
	if err := srv.ExtendGrace(id, time.Hour); err != nil {
		t.Fatalf("ExtendGrace past the cap: %v", err)
	}
	cutWS(second)
	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerDropped, Peer: id}) {
		t.Fatalf("event = %+v, want dropped", ev)
	}
	clock.Advance(9 * time.Second)
	if ev, ok := srv.NextEvent(); ok {
		t.Fatalf("event = %+v, want the capped peer still inside its grace period", ev)
	}
	clock.Advance(2 * time.Second) // 11 seconds since the drop, past the 10-second cap
	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerLeft, Peer: id}) {
		t.Fatalf("event = %+v, want left at the cap", ev)
	}

	// A peer with no session is refused after it left.
	if err := srv.ExtendGrace(9999, time.Second); !errors.Is(err, ErrUnknownPeer) {
		t.Fatalf("ExtendGrace for an unknown peer = %v, want ErrUnknownPeer", err)
	}
}

// A UDP server grants the extension after the drop event, where the game learns that the peer dropped, and the client resumes with the same ID past the default.
func TestUDPExtendGraceKeepsADroppedPeerPastTheDefault(t *testing.T) {
	clock := newFakeClock()
	auth := tokenAuth(clock, 2*time.Second, nil)
	auth.MaxGracePeriod = 10 * time.Second
	srv := listenUDPServer(t, auth)
	addr := srv.Addr().String()

	first, err := DialUDP(addr, srv.PublicKey(), []byte("good"))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = first.Close() })
	id := first.LocalID()
	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerJoined, Peer: id}) {
		t.Fatalf("event = %+v, want joined", ev)
	}
	stored := first.ResumeToken()
	if stored == "" {
		t.Fatal("ResumeToken is empty after the welcome")
	}

	cutUDP(first)
	clock.Advance(10 * time.Second) // silent for Auth.IdleTimeout: the server drops the session
	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerDropped, Peer: id}) {
		t.Fatalf("event = %+v, want dropped", ev)
	}
	if err := srv.ExtendGrace(id, 8*time.Second); err != nil {
		t.Fatalf("ExtendGrace: %v", err)
	}
	clock.Advance(5 * time.Second) // past the 2-second default, inside the extended 8 seconds
	if ev, ok := srv.NextEvent(); ok {
		t.Fatalf("event = %+v, want the extended peer still inside its grace period", ev)
	}

	second, err := DialUDPResume(addr, srv.PublicKey(), []byte("good"), stored)
	if err != nil {
		t.Fatalf("resume dial: %v", err)
	}
	t.Cleanup(func() { _ = second.Close() })
	if second.LocalID() != id || !second.Resumed() {
		t.Fatalf("resume dial ID=%d resumed=%v, want %d resumed", second.LocalID(), second.Resumed(), id)
	}
	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerResumed, Peer: id}) {
		t.Fatalf("event = %+v, want resumed", ev)
	}

	if err := srv.ExtendGrace(id, 0); err != nil {
		t.Fatalf("ExtendGrace with a non-positive window: %v", err)
	}
	if err := srv.ExtendGrace(9999, time.Second); !errors.Is(err, ErrUnknownPeer) {
		t.Fatalf("ExtendGrace for an unknown peer = %v, want ErrUnknownPeer", err)
	}
}
