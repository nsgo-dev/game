//go:build js && wasm

package netplay

import (
	"testing"
	"time"
)

func TestJSWebSocketLinkStatsAppPingAndCounters(t *testing.T) {
	made := installFakeWebSocket(t)
	wt, err := DialWebSocket("ws://example.test/game", []byte("tok"))
	if err != nil {
		t.Fatalf("DialWebSocket: %v", err)
	}
	defer func() { _ = wt.Close() }()

	wt.mu.Lock()
	wt.pingInterval = 15 * time.Millisecond
	nonce := wt.nonce
	wt.mu.Unlock()

	sock := (*made)[0]
	sock.value.Call("onopen")
	wt.onMessage(sock.value, encodeWelcome(welcome{nonce: nonce, peer: 5, server: 1}))

	if err := wt.Send(1, ChannelReliableOrdered, []byte("hello")); err != nil {
		t.Fatalf("Send: %v", err)
	}
	wt.onMessage(sock.value, encodeWireFrame(ChannelReliableOrdered, 1, []byte("world")))

	// Simulate an application-level ping issued by the client and echoed by the server.
	wt.mu.Lock()
	metrics := wt.metrics
	wt.mu.Unlock()
	tok := metrics.issuePing(time.Now().Add(-20 * time.Millisecond))
	wt.onMessage(sock.value, encodeAppPingFrame(wsAppPongChannel, 1, tok))

	st, ok := wt.LinkStats(1)
	if !ok {
		t.Fatal("LinkStats(1) = false, want true")
	}
	if st.RTT < 15*time.Millisecond {
		t.Fatalf("browser WS RTT = %v, want >= 15ms", st.RTT)
	}
	if st.PacketsSent < 1 || st.PacketsRecv < 1 || st.BytesSent == 0 || st.BytesRecv == 0 {
		t.Fatalf("unexpected browser WS counters: %+v", st)
	}
	if _, ok := wt.LinkStats(99); ok {
		t.Fatal("LinkStats(unknown) = true, want false")
	}
}
