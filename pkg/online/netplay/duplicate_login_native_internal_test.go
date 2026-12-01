//go:build !js

package netplay

import (
	"crypto/tls"
	"errors"
	stdnet "net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// accountIdentify parses tokens of the form "acct:<name>" (or "anon" for "") and rejects anything else.
func accountIdentify(t *testing.T, allow *atomic.Bool, calls *atomic.Int32) func(PeerID, []byte) (string, error) {
	t.Helper()
	return func(_ PeerID, token []byte) (string, error) {
		if calls != nil {
			calls.Add(1)
		}
		if allow != nil && !allow.Load() {
			return "", errors.New("token revoked")
		}
		s := string(token)
		if s == "anon" {
			return "", nil
		}
		if acct, ok := strings.CutPrefix(s, "acct:"); ok && acct != "" {
			return acct, nil
		}
		return "", errors.New("invalid token")
	}
}

func TestAuthIdentifyConflictRejectedByConstructors(t *testing.T) {
	idFn := func(PeerID, []byte) (string, error) { return "alice", nil }
	badConfigs := []struct {
		name string
		auth Auth
	}{
		{"verify_and_identify", Auth{
			Verify:   func(PeerID, []byte) error { return nil },
			Identify: idFn,
		}},
		{"verify_hello_and_identify", Auth{
			VerifyHello: func(Hello) error { return nil },
			Identify:    idFn,
		}},
		{"unknown_duplicate_policy", Auth{
			Identify:       idFn,
			DuplicateLogin: DuplicatePolicy(42),
		}},
	}
	for _, tc := range badConfigs {
		t.Run(tc.name, func(t *testing.T) {
			if srv, err := ListenWebSocket("127.0.0.1:0", 1, tc.auth); err == nil {
				_ = srv.Close()
				t.Fatal("ListenWebSocket accepted invalid Auth")
			}
			ln, err := stdnet.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatalf("listen: %v", err)
			}
			defer func() { _ = ln.Close() }()
			if srv, err := ServeWebSocket(ln, 1, tc.auth); err == nil {
				_ = srv.Close()
				t.Fatal("ServeWebSocket accepted invalid Auth")
			}
			if srv, err := ListenUDPServer("127.0.0.1:0", 1, tc.auth); err == nil {
				_ = srv.Close()
				t.Fatal("ListenUDPServer accepted invalid Auth")
			}
			if srv, err := ListenWebTransport("127.0.0.1:0", 1, tc.auth, &tls.Config{}, nil); err == nil {
				_ = srv.Close()
				t.Fatal("ListenWebTransport accepted invalid Auth")
			}
		})
	}
}

func TestWebSocketDuplicateLoginReplaceOld(t *testing.T) {
	clock := newFakeClock()
	var allow atomic.Bool
	allow.Store(true)
	srv, url := listenWS(t, Auth{
		Identify:    accountIdentify(t, &allow, nil),
		GracePeriod: time.Minute,
		Now:         clock.Now,
		// DuplicateLogin defaults to ReplaceOld.
	})

	first, err := DialWebSocket(url, []byte("acct:alice"))
	if err != nil {
		t.Fatalf("first dial: %v", err)
	}
	defer func() { _ = first.Close() }()
	firstID := first.LocalID()
	firstResume := first.ResumeToken()

	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerJoined, Peer: firstID, Account: "alice"}) {
		t.Fatalf("first event = %+v, want PeerJoined for alice", ev)
	}
	if acct, ok := srv.Account(firstID); !ok || acct != "alice" {
		t.Fatalf("Account(%d) = (%q, %v), want (alice, true)", firstID, acct, ok)
	}
	if peer, ok := srv.PeerByAccount("alice"); !ok || peer != firstID {
		t.Fatalf("PeerByAccount(alice) = (%d, %v), want (%d, true)", peer, ok, firstID)
	}

	// Second login for the same account replaces the first.
	second, err := DialWebSocket(url, []byte("acct:alice"))
	if err != nil {
		t.Fatalf("second dial: %v", err)
	}
	defer func() { _ = second.Close() }()
	secondID := second.LocalID()
	if secondID == firstID {
		t.Fatalf("replacement got same ID %d", secondID)
	}

	// PeerLeft with reason "replaced" must precede the new PeerJoined.
	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerLeft, Peer: firstID, Account: "alice", Reason: "replaced"}) {
		t.Fatalf("event after replace = %+v, want PeerLeft replaced", ev)
	}
	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerJoined, Peer: secondID, Account: "alice"}) {
		t.Fatalf("event after leave = %+v, want PeerJoined for new peer", ev)
	}

	// The replaced client sees the kick reason.
	awaitChange(t, first.changed, "first client to receive kick", func() bool { return first.State() == ConnDisconnected })
	var kick *KickError
	if err := first.Err(); !errors.As(err, &kick) || !errors.Is(err, ErrKicked) || kick.Reason != "replaced" {
		t.Fatalf("first client Err = %v, want *KickError{Reason: replaced}", err)
	}

	// Account lookups point exclusively to the new session and only one session exists.
	if acct, ok := srv.Account(firstID); ok || acct != "" {
		t.Fatalf("Account(old) = (%q, %v), want (\"\", false)", acct, ok)
	}
	if acct, ok := srv.Account(secondID); !ok || acct != "alice" {
		t.Fatalf("Account(new) = (%q, %v), want (alice, true)", acct, ok)
	}
	if peer, ok := srv.PeerByAccount("alice"); !ok || peer != secondID {
		t.Fatalf("PeerByAccount(alice) = (%d, %v), want (%d, true)", peer, ok, secondID)
	}
	srv.mu.Lock()
	nSessions := len(srv.table.sessions)
	srv.mu.Unlock()
	if nSessions != 1 {
		t.Fatalf("session count = %d, want 1", nSessions)
	}

	// The replaced session's resume secret is discarded: with fresh auth refused, neither Reconnect nor DialWebSocketResume can resume it.
	allow.Store(false)
	if err := first.Reconnect(); !errors.Is(err, ErrRejected) {
		t.Fatalf("replaced client Reconnect = %v, want ErrRejected (cannot resume)", err)
	}
	if _, err := DialWebSocketResume(url, []byte("acct:alice"), firstResume); !errors.Is(err, ErrRejected) {
		t.Fatalf("DialWebSocketResume with discarded secret = %v, want ErrRejected", err)
	}

	// The replacement session keeps exchanging packets normally.
	if err := second.Send(srv.LocalID(), ChannelReliableOrdered, []byte("still-alive")); err != nil {
		t.Fatalf("second send: %v", err)
	}
	if pkt := recvOn(t, srv, srv.changed); pkt.From != secondID || string(pkt.Payload) != "still-alive" {
		t.Fatalf("server recv = %+v, want from %d", pkt, secondID)
	}
}

func TestWebSocketDuplicateLoginReplaceOldDuringGracePeriod(t *testing.T) {
	clock := newFakeClock()
	var allow atomic.Bool
	allow.Store(true)
	srv, url := listenWS(t, Auth{
		Identify:    accountIdentify(t, &allow, nil),
		GracePeriod: time.Minute,
		Now:         clock.Now,
	})

	first, err := DialWebSocket(url, []byte("acct:alice"))
	if err != nil {
		t.Fatalf("first dial: %v", err)
	}
	defer func() { _ = first.Close() }()
	firstID := first.LocalID()
	firstResume := first.ResumeToken()
	_ = nextEvent(t, srv, srv.changed) // PeerJoined

	// Drop the first client into its grace period.
	cutWS(first)
	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerDropped, Peer: firstID, Account: "alice"}) {
		t.Fatalf("drop event = %+v, want PeerDropped for alice", ev)
	}
	if peer, ok := srv.PeerByAccount("alice"); !ok || peer != firstID {
		t.Fatalf("PeerByAccount in grace = (%d, %v), want (%d, true)", peer, ok, firstID)
	}

	// Fresh login replaces the grace-period session and discards its resume secret.
	second, err := DialWebSocket(url, []byte("acct:alice"))
	if err != nil {
		t.Fatalf("second dial: %v", err)
	}
	defer func() { _ = second.Close() }()
	secondID := second.LocalID()

	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerLeft, Peer: firstID, Account: "alice", Reason: "replaced"}) {
		t.Fatalf("leave event = %+v, want PeerLeft replaced", ev)
	}
	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerJoined, Peer: secondID, Account: "alice"}) {
		t.Fatalf("join event = %+v, want PeerJoined", ev)
	}
	if peer, ok := srv.PeerByAccount("alice"); !ok || peer != secondID {
		t.Fatalf("PeerByAccount after replace = (%d, %v), want (%d, true)", peer, ok, secondID)
	}

	allow.Store(false)
	if _, err := DialWebSocketResume(url, []byte("acct:alice"), firstResume); !errors.Is(err, ErrRejected) {
		t.Fatalf("resume after grace replacement = %v, want ErrRejected", err)
	}
}

func TestWebSocketDuplicateLoginRejectNew(t *testing.T) {
	clock := newFakeClock()
	srv, url := listenWS(t, Auth{
		Identify:       accountIdentify(t, nil, nil),
		DuplicateLogin: RejectNew,
		GracePeriod:    10 * time.Second,
		Now:            clock.Now,
	})

	first, err := DialWebSocket(url, []byte("acct:alice"))
	if err != nil {
		t.Fatalf("first dial: %v", err)
	}
	defer func() { _ = first.Close() }()
	firstID := first.LocalID()
	_ = nextEvent(t, srv, srv.changed) // PeerJoined

	// Second login while connected is refused with RejectAlreadySignedIn.
	_, err = DialWebSocket(url, []byte("acct:alice"))
	var rej *RejectError
	if !errors.As(err, &rej) || !errors.Is(err, ErrRejected) || rej.Code != RejectAlreadySignedIn || rej.Reason != "already signed in" {
		t.Fatalf("second dial = %v, want RejectAlreadySignedIn", err)
	}
	expectNoEvent(t, srv)

	// Old session is untouched.
	if err := first.Send(srv.LocalID(), ChannelReliableOrdered, []byte("ping")); err != nil {
		t.Fatalf("first send: %v", err)
	}
	if pkt := recvOn(t, srv, srv.changed); pkt.From != firstID || string(pkt.Payload) != "ping" {
		t.Fatalf("server recv = %+v, want from %d", pkt, firstID)
	}

	// Drop first into its grace period: newcomer is still refused, and first can still resume.
	cutWS(first)
	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerDropped, Peer: firstID, Account: "alice"}) {
		t.Fatalf("drop event = %+v, want PeerDropped", ev)
	}
	_, err = DialWebSocket(url, []byte("acct:alice"))
	if !errors.As(err, &rej) || rej.Code != RejectAlreadySignedIn {
		t.Fatalf("dial during grace under RejectNew = %v, want RejectAlreadySignedIn", err)
	}

	awaitChange(t, first.changed, "first client to notice drop", func() bool { return first.State() == ConnDisconnected })
	if err := first.Reconnect(); err != nil {
		t.Fatalf("first reconnect during grace: %v", err)
	}
	if !first.Resumed() || first.LocalID() != firstID {
		t.Fatalf("first resume = (id=%d resumed=%v), want (id=%d resumed=true)", first.LocalID(), first.Resumed(), firstID)
	}
	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerResumed, Peer: firstID, Account: "alice"}) {
		t.Fatalf("resume event = %+v, want PeerResumed for alice", ev)
	}

	// After first closes cleanly, a new login for alice succeeds.
	_ = first.Close()
	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerLeft, Peer: firstID, Account: "alice"}) {
		t.Fatalf("leave event = %+v, want PeerLeft", ev)
	}
	if _, ok := srv.PeerByAccount("alice"); ok {
		t.Fatal("PeerByAccount still bound after leave")
	}

	second, err := DialWebSocket(url, []byte("acct:alice"))
	if err != nil {
		t.Fatalf("dial after leave: %v", err)
	}
	defer func() { _ = second.Close() }()
	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerJoined, Peer: second.LocalID(), Account: "alice"}) {
		t.Fatalf("new join event = %+v, want PeerJoined", ev)
	}
}

func TestWebSocketResumeIsNotDuplicate(t *testing.T) {
	for _, policy := range []DuplicatePolicy{ReplaceOld, RejectNew} {
		t.Run(policy.String(), func(t *testing.T) {
			clock := newFakeClock()
			var calls atomic.Int32
			srv, url := listenWS(t, Auth{
				Identify:       accountIdentify(t, nil, &calls),
				DuplicateLogin: policy,
				GracePeriod:    time.Minute,
				Now:            clock.Now,
			})

			cli, err := DialWebSocket(url, []byte("acct:alice"))
			if err != nil {
				t.Fatalf("dial: %v", err)
			}
			defer func() { _ = cli.Close() }()
			id := cli.LocalID()
			_ = nextEvent(t, srv, srv.changed) // PeerJoined

			// Reconnect while still connected resumes the same session without re-running Identify.
			if err := cli.Reconnect(); err != nil {
				t.Fatalf("reconnect: %v", err)
			}
			if !cli.Resumed() || cli.LocalID() != id {
				t.Fatalf("reconnect = (id=%d resumed=%v), want (%d, true)", cli.LocalID(), cli.Resumed(), id)
			}
			if calls.Load() != 1 {
				t.Fatalf("Identify called %d times, want 1", calls.Load())
			}

			// Drop and resume via DialWebSocketResume with stored token.
			resumeTok := cli.ResumeToken()
			cutWS(cli)
			if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerDropped, Peer: id, Account: "alice"}) {
				t.Fatalf("drop event = %+v, want PeerDropped", ev)
			}
			resumed, err := DialWebSocketResume(url, []byte("acct:alice"), resumeTok)
			if err != nil {
				t.Fatalf("DialWebSocketResume: %v", err)
			}
			defer func() { _ = resumed.Close() }()
			if !resumed.Resumed() || resumed.LocalID() != id {
				t.Fatalf("DialWebSocketResume = (id=%d resumed=%v), want (%d, true)", resumed.LocalID(), resumed.Resumed(), id)
			}
			if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerResumed, Peer: id, Account: "alice"}) {
				t.Fatalf("resume event = %+v, want PeerResumed", ev)
			}
			if calls.Load() != 1 {
				t.Fatalf("Identify called %d times after resume, want 1", calls.Load())
			}
			if acct, ok := srv.Account(id); !ok || acct != "alice" {
				t.Fatalf("Account(%d) = (%q, %v), want (alice, true)", id, acct, ok)
			}
		})
	}
}

func TestWebSocketConcurrentHandshakesLeaveOneSession(t *testing.T) {
	t.Run("ReplaceOld", func(t *testing.T) {
		var arrived atomic.Int32
		release := make(chan struct{})
		srv, url := listenWS(t, Auth{
			DuplicateLogin: ReplaceOld,
			Identify: func(_ PeerID, token []byte) (string, error) {
				if arrived.Add(1) == 2 {
					close(release)
				}
				<-release
				return string(token), nil
			},
		})

		var wg sync.WaitGroup
		clients := make([]*WebSocketTransport, 2)
		errs := make([]error, 2)
		for i := range 2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				clients[i], errs[i] = DialWebSocket(url, []byte("alice"))
			}()
		}
		wg.Wait()
		for i, c := range clients {
			if errs[i] != nil {
				t.Fatalf("dial %d: %v", i, errs[i])
			}
			defer func() { _ = c.Close() }()
		}

		// Collect the three deterministic events: Join(first), Left(first, "replaced"), Join(second).
		ev1 := nextEvent(t, srv, srv.changed)
		ev2 := nextEvent(t, srv, srv.changed)
		ev3 := nextEvent(t, srv, srv.changed)
		if ev1.Kind != PeerJoined || ev1.Account != "alice" ||
			ev2.Kind != PeerLeft || ev2.Peer != ev1.Peer || ev2.Account != "alice" || ev2.Reason != "replaced" ||
			ev3.Kind != PeerJoined || ev3.Account != "alice" || ev3.Peer == ev1.Peer {
			t.Fatalf("events = [%+v, %+v, %+v], want [Joined(a), Left(a, replaced), Joined(b)]", ev1, ev2, ev3)
		}

		// Identify winner vs loser client.
		var loser *WebSocketTransport
		for _, c := range clients {
			if c.LocalID() == ev1.Peer {
				loser = c
			}
		}
		awaitChange(t, loser.changed, "loser client to see kick", func() bool { return loser.State() == ConnDisconnected })
		var kick *KickError
		if err := loser.Err(); !errors.As(err, &kick) || kick.Reason != "replaced" {
			t.Fatalf("loser Err = %v, want replaced kick", err)
		}

		if peer, ok := srv.PeerByAccount("alice"); !ok || peer != ev3.Peer {
			t.Fatalf("PeerByAccount(alice) = (%d, %v), want (%d, true)", peer, ok, ev3.Peer)
		}
		if peers := srv.Peers(); len(peers) != 1 || peers[0] != ev3.Peer {
			t.Fatalf("Peers() = %v, want [%d]", peers, ev3.Peer)
		}
	})

	t.Run("RejectNew", func(t *testing.T) {
		var arrived atomic.Int32
		release := make(chan struct{})
		srv, url := listenWS(t, Auth{
			DuplicateLogin: RejectNew,
			Identify: func(_ PeerID, token []byte) (string, error) {
				if arrived.Add(1) == 2 {
					close(release)
				}
				<-release
				return string(token), nil
			},
		})

		var wg sync.WaitGroup
		clients := make([]*WebSocketTransport, 2)
		errs := make([]error, 2)
		for i := range 2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				clients[i], errs[i] = DialWebSocket(url, []byte("alice"))
			}()
		}
		wg.Wait()

		var winner *WebSocketTransport
		var rejectedErr error
		for i := range 2 {
			if errs[i] == nil {
				winner = clients[i]
				defer func() { _ = clients[i].Close() }()
			} else {
				rejectedErr = errs[i]
			}
		}
		if winner == nil || rejectedErr == nil {
			t.Fatalf("concurrent RejectNew results = (%v, %v), want 1 success and 1 rejection", errs[0], errs[1])
		}
		var rej *RejectError
		if !errors.As(rejectedErr, &rej) || rej.Code != RejectAlreadySignedIn {
			t.Fatalf("loser err = %v, want RejectAlreadySignedIn", rejectedErr)
		}
		if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerJoined, Peer: winner.LocalID(), Account: "alice"}) {
			t.Fatalf("event = %+v, want PeerJoined for winner", ev)
		}
		expectNoEvent(t, srv)
		if peers := srv.Peers(); len(peers) != 1 || peers[0] != winner.LocalID() {
			t.Fatalf("Peers() = %v, want [%d]", peers, winner.LocalID())
		}
	})
}

func TestWebSocketAnonymousSessionsNeverDeduplicated(t *testing.T) {
	for _, policy := range []DuplicatePolicy{ReplaceOld, RejectNew} {
		t.Run(policy.String(), func(t *testing.T) {
			srv, url := listenWS(t, Auth{
				Identify:       accountIdentify(t, nil, nil),
				DuplicateLogin: policy,
			})
			c1, err := DialWebSocket(url, []byte("anon"))
			if err != nil {
				t.Fatalf("dial 1: %v", err)
			}
			defer func() { _ = c1.Close() }()
			c2, err := DialWebSocket(url, []byte("anon"))
			if err != nil {
				t.Fatalf("dial 2: %v", err)
			}
			defer func() { _ = c2.Close() }()

			ev1 := nextEvent(t, srv, srv.changed)
			ev2 := nextEvent(t, srv, srv.changed)
			if ev1 != (PeerEvent{Kind: PeerJoined, Peer: c1.LocalID()}) || ev2 != (PeerEvent{Kind: PeerJoined, Peer: c2.LocalID()}) {
				t.Fatalf("events = [%+v, %+v], want two anonymous PeerJoined", ev1, ev2)
			}
			if _, ok := srv.Account(c1.LocalID()); ok {
				t.Fatal("anonymous peer reported an account")
			}
			if _, ok := srv.PeerByAccount(""); ok {
				t.Fatal("empty account reported a peer")
			}
			if len(srv.Peers()) != 2 {
				t.Fatalf("Peers() = %v, want 2 anonymous peers", srv.Peers())
			}
		})
	}
}

func TestUDPDuplicateLoginReplaceOld(t *testing.T) {
	clock := newFakeClock()
	var allow atomic.Bool
	allow.Store(true)
	srv := listenUDPServer(t, Auth{
		Identify:    accountIdentify(t, &allow, nil),
		GracePeriod: time.Minute,
		Now:         clock.Now,
	})

	first, err := DialUDP(srv.Addr().String(), srv.PublicKey(), []byte("acct:alice"))
	if err != nil {
		t.Fatalf("first dial: %v", err)
	}
	defer func() { _ = first.Close() }()
	firstID := first.LocalID()
	firstResume := first.ResumeToken()

	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerJoined, Peer: firstID, Account: "alice"}) {
		t.Fatalf("first event = %+v, want PeerJoined for alice", ev)
	}
	if acct, ok := srv.Account(firstID); !ok || acct != "alice" {
		t.Fatalf("Account(%d) = (%q, %v), want (alice, true)", firstID, acct, ok)
	}
	if peer, ok := srv.PeerByAccount("alice"); !ok || peer != firstID {
		t.Fatalf("PeerByAccount(alice) = (%d, %v), want (%d, true)", peer, ok, firstID)
	}

	second, err := DialUDP(srv.Addr().String(), srv.PublicKey(), []byte("acct:alice"))
	if err != nil {
		t.Fatalf("second dial: %v", err)
	}
	defer func() { _ = second.Close() }()
	secondID := second.LocalID()
	if secondID == firstID {
		t.Fatalf("replacement got same ID %d", secondID)
	}

	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerLeft, Peer: firstID, Account: "alice", Reason: "replaced"}) {
		t.Fatalf("leave event = %+v, want PeerLeft replaced", ev)
	}
	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerJoined, Peer: secondID, Account: "alice"}) {
		t.Fatalf("join event = %+v, want PeerJoined", ev)
	}

	awaitChange(t, first.changed, "first UDP client to receive kick", func() bool { return first.State() == ConnDisconnected })
	var kick *KickError
	if err := first.Err(); !errors.As(err, &kick) || !errors.Is(err, ErrKicked) || kick.Reason != "replaced" {
		t.Fatalf("first client Err = %v, want *KickError{Reason: replaced}", err)
	}

	if acct, ok := srv.Account(firstID); ok || acct != "" {
		t.Fatalf("Account(old) = (%q, %v), want (\"\", false)", acct, ok)
	}
	if acct, ok := srv.Account(secondID); !ok || acct != "alice" {
		t.Fatalf("Account(new) = (%q, %v), want (alice, true)", acct, ok)
	}
	if peer, ok := srv.PeerByAccount("alice"); !ok || peer != secondID {
		t.Fatalf("PeerByAccount(alice) = (%d, %v), want (%d, true)", peer, ok, secondID)
	}

	// Resume secret was discarded.
	allow.Store(false)
	if err := first.Reconnect(); !errors.Is(err, ErrRejected) {
		t.Fatalf("replaced UDP client Reconnect = %v, want ErrRejected", err)
	}
	if _, err := DialUDPResume(srv.Addr().String(), srv.PublicKey(), []byte("acct:alice"), firstResume); !errors.Is(err, ErrRejected) {
		t.Fatalf("DialUDPResume with discarded secret = %v, want ErrRejected", err)
	}

	if err := second.Send(srv.LocalID(), ChannelUnreliable, []byte("udp-alive")); err != nil {
		t.Fatalf("second send: %v", err)
	}
	if pkt := recvOn(t, srv, srv.changed); pkt.From != secondID || string(pkt.Payload) != "udp-alive" {
		t.Fatalf("server recv = %+v, want from %d", pkt, secondID)
	}
}

func TestUDPDuplicateLoginReplaceOldDuringGracePeriod(t *testing.T) {
	clock := newFakeClock()
	var allow atomic.Bool
	allow.Store(true)
	srv := listenUDPServer(t, Auth{
		Identify:    accountIdentify(t, &allow, nil),
		GracePeriod: time.Minute,
		IdleTimeout: 3 * time.Second,
		Now:         clock.Now,
	})

	first, err := DialUDP(srv.Addr().String(), srv.PublicKey(), []byte("acct:alice"))
	if err != nil {
		t.Fatalf("first dial: %v", err)
	}
	defer func() { _ = first.Close() }()
	firstID := first.LocalID()
	firstResume := first.ResumeToken()
	_ = nextEvent(t, srv, srv.changed)

	cutUDP(first)
	clock.Advance(3 * time.Second)
	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerDropped, Peer: firstID, Account: "alice"}) {
		t.Fatalf("drop event = %+v, want PeerDropped", ev)
	}

	second, err := DialUDP(srv.Addr().String(), srv.PublicKey(), []byte("acct:alice"))
	if err != nil {
		t.Fatalf("second dial: %v", err)
	}
	defer func() { _ = second.Close() }()
	secondID := second.LocalID()

	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerLeft, Peer: firstID, Account: "alice", Reason: "replaced"}) {
		t.Fatalf("leave event = %+v, want PeerLeft replaced", ev)
	}
	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerJoined, Peer: secondID, Account: "alice"}) {
		t.Fatalf("join event = %+v, want PeerJoined", ev)
	}

	allow.Store(false)
	if _, err := DialUDPResume(srv.Addr().String(), srv.PublicKey(), []byte("acct:alice"), firstResume); !errors.Is(err, ErrRejected) {
		t.Fatalf("UDP resume after grace replacement = %v, want ErrRejected", err)
	}
}

func TestUDPDuplicateLoginRejectNew(t *testing.T) {
	clock := newFakeClock()
	srv := listenUDPServer(t, Auth{
		Identify:       accountIdentify(t, nil, nil),
		DuplicateLogin: RejectNew,
		GracePeriod:    10 * time.Second,
		IdleTimeout:    3 * time.Second,
		Now:            clock.Now,
	})

	first, err := DialUDP(srv.Addr().String(), srv.PublicKey(), []byte("acct:alice"))
	if err != nil {
		t.Fatalf("first dial: %v", err)
	}
	defer func() { _ = first.Close() }()
	firstID := first.LocalID()
	_ = nextEvent(t, srv, srv.changed)

	_, err = DialUDP(srv.Addr().String(), srv.PublicKey(), []byte("acct:alice"))
	var rej *RejectError
	if !errors.As(err, &rej) || !errors.Is(err, ErrRejected) || rej.Code != RejectAlreadySignedIn || rej.Reason != "already signed in" {
		t.Fatalf("second UDP dial = %v, want RejectAlreadySignedIn", err)
	}
	expectNoEvent(t, srv)

	// Drop first into its grace period: newcomer still rejected, first resumes cleanly.
	cutUDP(first)
	clock.Advance(3 * time.Second)
	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerDropped, Peer: firstID, Account: "alice"}) {
		t.Fatalf("drop event = %+v, want PeerDropped", ev)
	}
	_, err = DialUDP(srv.Addr().String(), srv.PublicKey(), []byte("acct:alice"))
	if !errors.As(err, &rej) || rej.Code != RejectAlreadySignedIn {
		t.Fatalf("UDP dial during grace under RejectNew = %v, want RejectAlreadySignedIn", err)
	}

	if err := first.Reconnect(); err != nil {
		t.Fatalf("first UDP reconnect: %v", err)
	}
	if !first.Resumed() || first.LocalID() != firstID {
		t.Fatalf("first UDP resume = (id=%d resumed=%v), want (%d, true)", first.LocalID(), first.Resumed(), firstID)
	}
	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerResumed, Peer: firstID, Account: "alice"}) {
		t.Fatalf("resume event = %+v, want PeerResumed", ev)
	}

	_ = first.Close()
	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerLeft, Peer: firstID, Account: "alice"}) {
		t.Fatalf("leave event = %+v, want PeerLeft", ev)
	}
	second, err := DialUDP(srv.Addr().String(), srv.PublicKey(), []byte("acct:alice"))
	if err != nil {
		t.Fatalf("UDP dial after leave: %v", err)
	}
	defer func() { _ = second.Close() }()
	if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerJoined, Peer: second.LocalID(), Account: "alice"}) {
		t.Fatalf("new join event = %+v, want PeerJoined", ev)
	}
}

func TestUDPResumeIsNotDuplicate(t *testing.T) {
	for _, policy := range []DuplicatePolicy{ReplaceOld, RejectNew} {
		t.Run(policy.String(), func(t *testing.T) {
			clock := newFakeClock()
			var calls atomic.Int32
			srv := listenUDPServer(t, Auth{
				Identify:       accountIdentify(t, nil, &calls),
				DuplicateLogin: policy,
				GracePeriod:    time.Minute,
				IdleTimeout:    3 * time.Second,
				Now:            clock.Now,
			})

			cli, err := DialUDP(srv.Addr().String(), srv.PublicKey(), []byte("acct:alice"))
			if err != nil {
				t.Fatalf("dial: %v", err)
			}
			defer func() { _ = cli.Close() }()
			id := cli.LocalID()
			_ = nextEvent(t, srv, srv.changed)

			if err := cli.Reconnect(); err != nil {
				t.Fatalf("reconnect: %v", err)
			}
			if !cli.Resumed() || cli.LocalID() != id {
				t.Fatalf("UDP reconnect = (id=%d resumed=%v), want (%d, true)", cli.LocalID(), cli.Resumed(), id)
			}
			if calls.Load() != 1 {
				t.Fatalf("Identify called %d times, want 1", calls.Load())
			}

			resumeTok := cli.ResumeToken()
			cutUDP(cli)
			clock.Advance(3 * time.Second)
			if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerDropped, Peer: id, Account: "alice"}) {
				t.Fatalf("drop event = %+v, want PeerDropped", ev)
			}
			resumed, err := DialUDPResume(srv.Addr().String(), srv.PublicKey(), []byte("acct:alice"), resumeTok)
			if err != nil {
				t.Fatalf("DialUDPResume: %v", err)
			}
			defer func() { _ = resumed.Close() }()
			if !resumed.Resumed() || resumed.LocalID() != id {
				t.Fatalf("DialUDPResume = (id=%d resumed=%v), want (%d, true)", resumed.LocalID(), resumed.Resumed(), id)
			}
			if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerResumed, Peer: id, Account: "alice"}) {
				t.Fatalf("resume event = %+v, want PeerResumed", ev)
			}
			if calls.Load() != 1 {
				t.Fatalf("Identify called %d times after resume, want 1", calls.Load())
			}
		})
	}
}

func TestUDPConcurrentHandshakesLeaveOneSession(t *testing.T) {
	t.Run("ReplaceOld", func(t *testing.T) {
		srv := listenUDPServer(t, Auth{
			DuplicateLogin: ReplaceOld,
			Identify:       accountIdentify(t, nil, nil),
		})
		start := make(chan struct{})
		var wg sync.WaitGroup
		clients := make([]*UDPClient, 2)
		errs := make([]error, 2)
		for i := range 2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				clients[i], errs[i] = DialUDP(srv.Addr().String(), srv.PublicKey(), []byte("acct:alice"))
			}()
		}
		close(start)
		wg.Wait()
		for i, c := range clients {
			if errs[i] != nil {
				t.Fatalf("dial %d: %v", i, errs[i])
			}
			defer func() { _ = c.Close() }()
		}

		ev1 := nextEvent(t, srv, srv.changed)
		ev2 := nextEvent(t, srv, srv.changed)
		ev3 := nextEvent(t, srv, srv.changed)
		if ev1.Kind != PeerJoined || ev1.Account != "alice" ||
			ev2.Kind != PeerLeft || ev2.Peer != ev1.Peer || ev2.Account != "alice" || ev2.Reason != "replaced" ||
			ev3.Kind != PeerJoined || ev3.Account != "alice" || ev3.Peer == ev1.Peer {
			t.Fatalf("UDP events = [%+v, %+v, %+v], want [Joined(a), Left(a, replaced), Joined(b)]", ev1, ev2, ev3)
		}
		var loser *UDPClient
		for _, c := range clients {
			if c.LocalID() == ev1.Peer {
				loser = c
			}
		}
		awaitChange(t, loser.changed, "loser UDP client to see kick", func() bool { return loser.State() == ConnDisconnected })
		var kick *KickError
		if err := loser.Err(); !errors.As(err, &kick) || !errors.Is(err, ErrKicked) || kick.Reason != "replaced" {
			t.Fatalf("loser UDP Err = %v, want *KickError{Reason: replaced}", err)
		}
		if peer, ok := srv.PeerByAccount("alice"); !ok || peer != ev3.Peer {
			t.Fatalf("PeerByAccount(alice) = (%d, %v), want (%d, true)", peer, ok, ev3.Peer)
		}
		if peers := srv.Peers(); len(peers) != 1 || peers[0] != ev3.Peer {
			t.Fatalf("Peers() = %v, want [%d]", peers, ev3.Peer)
		}
	})

	t.Run("RejectNew", func(t *testing.T) {
		srv := listenUDPServer(t, Auth{
			DuplicateLogin: RejectNew,
			Identify:       accountIdentify(t, nil, nil),
		})
		start := make(chan struct{})
		var wg sync.WaitGroup
		clients := make([]*UDPClient, 2)
		errs := make([]error, 2)
		for i := range 2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				clients[i], errs[i] = DialUDP(srv.Addr().String(), srv.PublicKey(), []byte("acct:alice"))
			}()
		}
		close(start)
		wg.Wait()

		var winner *UDPClient
		var rejectedErr error
		for i := range 2 {
			if errs[i] == nil {
				winner = clients[i]
				defer func() { _ = clients[i].Close() }()
			} else {
				rejectedErr = errs[i]
			}
		}
		if winner == nil || rejectedErr == nil {
			t.Fatalf("concurrent UDP RejectNew results = (%v, %v), want 1 success and 1 rejection", errs[0], errs[1])
		}
		var rej *RejectError
		if !errors.As(rejectedErr, &rej) || rej.Code != RejectAlreadySignedIn {
			t.Fatalf("loser err = %v, want RejectAlreadySignedIn", rejectedErr)
		}
		if peers := srv.Peers(); len(peers) != 1 || peers[0] != winner.LocalID() {
			t.Fatalf("Peers() = %v, want [%d]", peers, winner.LocalID())
		}
	})
}

func TestUDPAnonymousSessionsNeverDeduplicated(t *testing.T) {
	for _, policy := range []DuplicatePolicy{ReplaceOld, RejectNew} {
		t.Run(policy.String(), func(t *testing.T) {
			srv := listenUDPServer(t, Auth{
				Identify:       accountIdentify(t, nil, nil),
				DuplicateLogin: policy,
			})
			c1, err := DialUDP(srv.Addr().String(), srv.PublicKey(), []byte("anon"))
			if err != nil {
				t.Fatalf("dial 1: %v", err)
			}
			defer func() { _ = c1.Close() }()
			c2, err := DialUDP(srv.Addr().String(), srv.PublicKey(), []byte("anon"))
			if err != nil {
				t.Fatalf("dial 2: %v", err)
			}
			defer func() { _ = c2.Close() }()

			ev1 := nextEvent(t, srv, srv.changed)
			ev2 := nextEvent(t, srv, srv.changed)
			if ev1 != (PeerEvent{Kind: PeerJoined, Peer: c1.LocalID()}) || ev2 != (PeerEvent{Kind: PeerJoined, Peer: c2.LocalID()}) {
				t.Fatalf("events = [%+v, %+v], want two anonymous PeerJoined", ev1, ev2)
			}
			if _, ok := srv.Account(c1.LocalID()); ok {
				t.Fatal("anonymous UDP peer reported an account")
			}
			if _, ok := srv.PeerByAccount(""); ok {
				t.Fatal("empty account reported a UDP peer")
			}
			if len(srv.Peers()) != 2 {
				t.Fatalf("Peers() = %v, want 2 anonymous peers", srv.Peers())
			}
		})
	}
}

func TestIdentifyErrorsMinVersionAndClosedLookups(t *testing.T) {
	var calls atomic.Int32
	srv, url := listenWS(t, Auth{
		MinClientVersion: "2.0.0",
		Identify: func(_ PeerID, token []byte) (string, error) {
			calls.Add(1)
			switch string(token) {
			case "banned":
				return "", &RejectError{Code: RejectBanned, Reason: "suspended", RetryAfter: time.Hour}
			case "plain":
				return "", errors.New("expired")
			default:
				return "alice", nil
			}
		},
	})

	// Outdated build fails before Identify runs.
	_, err := DialWebSocketWith(url, DialOptions{Token: []byte("ok"), ClientVersion: "1.0.0"})
	var rej *RejectError
	if !errors.As(err, &rej) || rej.Code != RejectUpdateRequired {
		t.Fatalf("outdated dial = %v, want RejectUpdateRequired", err)
	}
	if calls.Load() != 0 {
		t.Fatalf("Identify ran %d times on outdated client, want 0", calls.Load())
	}

	// Structured RejectError from Identify is preserved.
	_, err = DialWebSocketWith(url, DialOptions{Token: []byte("banned"), ClientVersion: "2.0.0"})
	if !errors.As(err, &rej) || rej.Code != RejectBanned || rej.Reason != "suspended" || rej.RetryAfter != time.Hour {
		t.Fatalf("banned dial = %v, want RejectBanned with RetryAfter", err)
	}

	// Plain error from Identify maps to RejectInvalidToken.
	_, err = DialWebSocketWith(url, DialOptions{Token: []byte("plain"), ClientVersion: "2.0.0"})
	if !errors.As(err, &rej) || rej.Code != RejectInvalidToken || rej.Reason != "expired" {
		t.Fatalf("plain err dial = %v, want RejectInvalidToken", err)
	}

	// Closed server reports no accounts.
	cli, err := DialWebSocketWith(url, DialOptions{Token: []byte("ok"), ClientVersion: "2.0.0"})
	if err != nil {
		t.Fatalf("good dial: %v", err)
	}
	defer func() { _ = cli.Close() }()
	_ = srv.Close()
	if _, ok := srv.Account(cli.LocalID()); ok {
		t.Fatal("Account returned true after Close")
	}
	if _, ok := srv.PeerByAccount("alice"); ok {
		t.Fatal("PeerByAccount returned true after Close")
	}

	udpSrv := listenUDPServer(t, Auth{Identify: accountIdentify(t, nil, nil)})
	ucli, err := DialUDP(udpSrv.Addr().String(), udpSrv.PublicKey(), []byte("acct:alice"))
	if err != nil {
		t.Fatalf("UDP dial: %v", err)
	}
	defer func() { _ = ucli.Close() }()
	_ = udpSrv.Close()
	if _, ok := udpSrv.Account(ucli.LocalID()); ok {
		t.Fatal("UDP Account returned true after Close")
	}
	if _, ok := udpSrv.PeerByAccount("alice"); ok {
		t.Fatal("UDP PeerByAccount returned true after Close")
	}
}
