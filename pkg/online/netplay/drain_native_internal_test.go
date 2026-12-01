//go:build !js

package netplay

import (
	"errors"
	"testing"
	"time"
)

func TestWebSocketServerSetDraining(t *testing.T) {
	clock := newFakeClock()
	srv, url := listenWS(t, tokenAuth(clock, time.Minute, nil))

	cli, err := DialWebSocket(url, []byte("good"))
	if err != nil {
		t.Fatalf("dial existing: %v", err)
	}
	defer func() { _ = cli.Close() }()
	id := cli.LocalID()
	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerJoined, Peer: id}) {
		t.Fatalf("event = %+v, want joined", ev)
	}

	srv.SetDraining("", 25*time.Second)

	// New handshakes are refused with RejectMaintenance, default reason "draining", and RetryAfter.
	if _, err := DialWebSocket(url, []byte("good")); err == nil {
		t.Fatal("new dial succeeded while draining")
	} else {
		var rej *RejectError
		if !errors.As(err, &rej) || !errors.Is(err, ErrRejected) {
			t.Fatalf("new dial err = %v, want *RejectError", err)
		}
		if rej.Code != RejectMaintenance || rej.Reason != "draining" || rej.RetryAfter != 25*time.Second {
			t.Fatalf("reject = %+v, want maintenance/draining/25s", rej)
		}
	}

	// Already-connected peers keep exchanging packets while draining.
	if err := cli.Send(srv.LocalID(), ChannelReliableOrdered, []byte("ping")); err != nil {
		t.Fatalf("send during drain: %v", err)
	}
	awaitChange(t, srv.changed, "server to receive packet from existing peer", func() bool {
		p, ok := srv.Recv()
		return ok && p.From == id && string(p.Payload) == "ping"
	})

	// A dropped existing peer may still resume within its grace period while draining.
	cutWS(cli)
	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerDropped, Peer: id}) {
		t.Fatalf("event = %+v, want dropped", ev)
	}
	awaitChange(t, cli.changed, "client to notice drop", func() bool { return cli.State() == ConnDisconnected })
	if err := cli.Reconnect(); err != nil {
		t.Fatalf("resume while draining: %v", err)
	}
	if !cli.Resumed() || cli.LocalID() != id {
		t.Fatalf("resumed=%v id=%d, want true/%d", cli.Resumed(), cli.LocalID(), id)
	}
	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerResumed, Peer: id}) {
		t.Fatalf("event = %+v, want resumed", ev)
	}

	// Kicking followed immediately by Close flushes the kick close frame with its reason.
	if err := srv.Kick(id, "shutdown"); err != nil {
		t.Fatalf("kick: %v", err)
	}
	if err := srv.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	awaitChange(t, cli.changed, "client to notice shutdown kick", func() bool { return cli.State() == ConnDisconnected })
	var kick *KickError
	if err := cli.Err(); !errors.As(err, &kick) || kick.Reason != "shutdown" || !errors.Is(err, ErrKicked) {
		t.Fatalf("client Err = %v, want KickError(shutdown)", err)
	}
}

func TestWebSocketServerSetDrainingRejectsInFlightVerify(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	srv, url := listenWS(t, Auth{
		Verify: func(PeerID, []byte) error {
			close(entered)
			<-release
			return nil
		},
	})

	dialErr := make(chan error, 1)
	go func() {
		_, err := DialWebSocket(url, []byte("tok"))
		dialErr <- err
	}()

	<-entered
	srv.SetDraining("draining", 12*time.Second)
	close(release)

	err := <-dialErr
	var rej *RejectError
	if !errors.As(err, &rej) || rej.Code != RejectMaintenance || rej.Reason != "draining" || rej.RetryAfter != 12*time.Second {
		t.Fatalf("in-flight verify err = %v, want RejectMaintenance(draining, 12s)", err)
	}
	if peers := srv.Peers(); len(peers) != 0 {
		t.Fatalf("peers = %v, want none", peers)
	}
}

func TestUDPServerSetDraining(t *testing.T) {
	clock := newFakeClock()
	auth := tokenAuth(clock, time.Minute, nil)
	auth.IdleTimeout = 3 * time.Second
	srv := listenUDPServer(t, auth)
	addr := srv.Addr().String()

	cli, err := DialUDP(addr, srv.PublicKey(), []byte("good"))
	if err != nil {
		t.Fatalf("dial existing: %v", err)
	}
	defer func() { _ = cli.Close() }()
	id := cli.LocalID()
	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerJoined, Peer: id}) {
		t.Fatalf("event = %+v, want joined", ev)
	}

	srv.SetDraining("draining", 15*time.Second)

	// New handshakes are refused with RejectMaintenance, "draining", and RetryAfter.
	if _, err := DialUDP(addr, srv.PublicKey(), []byte("good")); err == nil {
		t.Fatal("new UDP dial succeeded while draining")
	} else {
		var rej *RejectError
		if !errors.As(err, &rej) || !errors.Is(err, ErrRejected) {
			t.Fatalf("new UDP dial err = %v, want *RejectError", err)
		}
		if rej.Code != RejectMaintenance || rej.Reason != "draining" || rej.RetryAfter != 15*time.Second {
			t.Fatalf("reject = %+v, want maintenance/draining/15s", rej)
		}
	}

	// Existing peer keeps sending while draining.
	if err := cli.Send(srv.LocalID(), ChannelUnreliable, []byte("hello")); err != nil {
		t.Fatalf("send during drain: %v", err)
	}
	awaitChange(t, srv.changed, "server to receive UDP packet", func() bool {
		p, ok := srv.Recv()
		return ok && p.From == id && string(p.Payload) == "hello"
	})

	// Dropped peer still resumes within grace period while draining.
	cutUDP(cli)
	clock.Advance(3 * time.Second)
	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerDropped, Peer: id}) {
		t.Fatalf("event = %+v, want dropped", ev)
	}
	if err := cli.Reconnect(); err != nil {
		t.Fatalf("UDP resume while draining: %v", err)
	}
	if !cli.Resumed() || cli.LocalID() != id {
		t.Fatalf("resumed=%v id=%d, want true/%d", cli.Resumed(), cli.LocalID(), id)
	}
	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerResumed, Peer: id}) {
		t.Fatalf("event = %+v, want resumed", ev)
	}

	// Kick followed immediately by Close delivers the shutdown kick reason.
	if err := srv.Kick(id, "shutdown"); err != nil {
		t.Fatalf("kick: %v", err)
	}
	if err := srv.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	awaitChange(t, cli.changed, "UDP client to notice shutdown kick", func() bool { return cli.State() == ConnDisconnected })
	var kick *KickError
	if err := cli.Err(); !errors.As(err, &kick) || kick.Reason != "shutdown" || !errors.Is(err, ErrKicked) {
		t.Fatalf("UDP client Err = %v, want KickError(shutdown)", err)
	}
}

func TestUDPServerSetDrainingRejectsInFlightVerify(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	srv := listenUDPServer(t, Auth{
		Verify: func(PeerID, []byte) error {
			close(entered)
			<-release
			return nil
		},
	})

	dialErr := make(chan error, 1)
	go func() {
		_, err := DialUDP(srv.Addr().String(), srv.PublicKey(), []byte("tok"))
		dialErr <- err
	}()

	<-entered
	srv.SetDraining("draining", 8*time.Second)
	close(release)

	err := <-dialErr
	var rej *RejectError
	if !errors.As(err, &rej) || rej.Code != RejectMaintenance || rej.Reason != "draining" || rej.RetryAfter != 8*time.Second {
		t.Fatalf("in-flight UDP verify err = %v, want RejectMaintenance(draining, 8s)", err)
	}
	if peers := srv.Peers(); len(peers) != 0 {
		t.Fatalf("peers = %v, want none", peers)
	}
}
