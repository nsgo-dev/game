package netplay

import (
	"sync"
	"testing"
	"time"
)

type stubRPCConnObserverTransport struct {
	inner      Transport
	mu         sync.Mutex
	state      ConnState
	resumed    bool
	resumes    uint64
	admissions uint64
}

func (s *stubRPCConnObserverTransport) Send(to PeerID, ch Channel, payload []byte) error {
	return s.inner.Send(to, ch, payload)
}
func (s *stubRPCConnObserverTransport) Recv() (Packet, bool) { return s.inner.Recv() }
func (s *stubRPCConnObserverTransport) LocalID() PeerID      { return s.inner.LocalID() }
func (s *stubRPCConnObserverTransport) Peers() []PeerID      { return s.inner.Peers() }
func (s *stubRPCConnObserverTransport) Close() error         { return s.inner.Close() }

func (s *stubRPCConnObserverTransport) State() ConnState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

func (s *stubRPCConnObserverTransport) Resumed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.resumed
}

func (s *stubRPCConnObserverTransport) rpcResumes() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.resumes
}

func (s *stubRPCConnObserverTransport) relayAdmissions() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.admissions
}

func TestRPCSessionResetTakesPrecedenceOverResumeBetweenPolls(t *testing.T) {
	hub := NewLoopbackHub(LoopbackConfig{})
	_ = hub.AddPeer(1)
	tx := &stubRPCConnObserverTransport{
		inner:      hub.AddPeer(2),
		state:      ConnOpen,
		admissions: 1,
	}
	client := NewRouter(tx)

	var gotErr error
	var doneCount int
	client.CallRaw(1, 3101, []byte("buy"), CallOptions{Timeout: 5 * time.Second}, func(_ []byte, err error) {
		doneCount++
		gotErr = err
	})

	// Between polls, the client resumed once AND THEN lost its session and got a
	// fresh admission. Session reset must take precedence over resume so the old
	// pending call is never resent onto the new session without its dedup cache.
	tx.mu.Lock()
	tx.resumes = 1
	tx.admissions = 2
	tx.resumed = false
	tx.mu.Unlock()

	client.Poll()
	if doneCount != 1 || StatusCode(gotErr) != CodeUnavailable {
		t.Fatalf("after resume+reset: doneCount=%d err=%v, want 1 and CodeUnavailable", doneCount, gotErr)
	}
	if st := client.RPCStats(); st.CallsResent != 0 || st.PendingCalls != 0 {
		t.Fatalf("RPCStats = %+v, want CallsResent=0 PendingCalls=0", st)
	}
}

func TestRPCInitialResumeThenFreshAdmissionResetsPending(t *testing.T) {
	hub := NewLoopbackHub(LoopbackConfig{})
	_ = hub.AddPeer(1)
	// Simulates DialWebSocketResume / DialWebTransportWith(..., Resume: ...) where
	// the initial connection resumed an existing session (resumes=1, admissions=0).
	tx := &stubRPCConnObserverTransport{
		inner:      hub.AddPeer(2),
		state:      ConnOpen,
		resumed:    true,
		resumes:    1,
		admissions: 0,
	}
	client := NewRouter(tx)

	var gotErr error
	var doneCount int
	client.CallRaw(1, 3101, []byte("buy"), CallOptions{Timeout: 5 * time.Second}, func(_ []byte, err error) {
		doneCount++
		gotErr = err
	})

	// Grace expires on a subsequent reconnect and the server admits a new peer:
	// admissions advances from 0 to 1.
	tx.mu.Lock()
	tx.admissions = 1
	tx.resumed = false
	tx.mu.Unlock()

	client.Poll()
	if doneCount != 1 || StatusCode(gotErr) != CodeUnavailable {
		t.Fatalf("after initial-resume then fresh admission: doneCount=%d err=%v, want 1 and CodeUnavailable", doneCount, gotErr)
	}
	if st := client.RPCStats(); st.CallsResent != 0 || st.PendingCalls != 0 {
		t.Fatalf("RPCStats = %+v, want CallsResent=0 PendingCalls=0", st)
	}
}

func TestRPCAsyncConnectInitialAdmissionDoesNotResetPending(t *testing.T) {
	hub := NewLoopbackHub(LoopbackConfig{})
	_ = hub.AddPeer(1)
	// Simulates js/wasm DialWebSocket starting in ConnConnecting before first welcome.
	tx := &stubRPCConnObserverTransport{
		inner:      hub.AddPeer(2),
		state:      ConnConnecting,
		resumes:    0,
		admissions: 0,
	}
	client := NewRouter(tx)

	var doneCount int
	client.CallRaw(1, 3101, []byte("hello"), CallOptions{Timeout: 5 * time.Second}, func(_ []byte, _ error) {
		doneCount++
	})

	// Initial handshake completes with fresh admission 0 -> 1.
	tx.mu.Lock()
	tx.state = ConnOpen
	tx.admissions = 1
	tx.mu.Unlock()

	client.Poll()
	if doneCount != 0 {
		t.Fatalf("initial connect falsely failed pending call: doneCount=%d", doneCount)
	}
	if st := client.RPCStats(); st.PendingCalls != 1 || st.CallsResent != 0 {
		t.Fatalf("RPCStats = %+v, want PendingCalls=1 CallsResent=0", st)
	}
}
