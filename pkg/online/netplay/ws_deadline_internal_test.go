//go:build !js

package netplay

import (
	"bufio"
	stdnet "net"
	"net/url"
	"testing"
	"time"
)

func TestWebSocketCloseUnblocksSend(t *testing.T) {
	// #546: Send to a client that never reads used to block forever holding
	// writeMu, so Close could not return either.
	c1, c2 := stdnet.Pipe()
	defer c2.Close()
	wt := &WebSocketTransport{conn: c1, localID: 1, serverID: 2, br: bufio.NewReader(c1), state: ConnOpen}
	sendErr := make(chan error, 1)
	go func() { sendErr <- wt.Send(2, ChannelReliableOrdered, []byte("hello")) }()
	time.Sleep(20 * time.Millisecond)

	closed := make(chan error, 1)
	go func() { closed <- wt.Close() }()
	select {
	case err := <-sendErr:
		if err == nil {
			t.Fatal("Send to a non-reading client returned nil")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Send stayed blocked after Close")
	}
	select {
	case err := <-closed:
		if err != nil {
			t.Fatalf("Close = %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Close stayed blocked behind Send")
	}
}

func TestWebSocketHostPortHandlesIPv6AndDefaultPorts(t *testing.T) {
	// #546: a colon test mistook an IPv6 literal for an existing port.
	for _, tc := range []struct{ raw, want string }{
		{"ws://[::1]/app", "[::1]:80"},
		{"ws://[::1]:8080/app", "[::1]:8080"},
		{"wss://example.com/app", "example.com:443"},
	} {
		u, err := url.Parse(tc.raw)
		if err != nil {
			t.Fatal(err)
		}
		got, err := webSocketHostPort(u)
		if err != nil || got != tc.want {
			t.Fatalf("%s host = %q, %v; want %q", tc.raw, got, err, tc.want)
		}
	}
}

// closedByPeerConn closes the connection right after the client's close frame is written, as the read loop does when the server's close frame or FIN arrives before Close gets to close the connection itself.
type closedByPeerConn struct{ stdnet.Conn }

func (c closedByPeerConn) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	_ = c.Conn.Close()
	return n, err
}

func TestWebSocketCloseAfterReadLoopClosedTheConnection(t *testing.T) {
	// CI saw Close report "use of closed network connection": the read loop had already closed the connection Close took over, after the server answered the close frame.
	ln, err := stdnet.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	accepted := make(chan stdnet.Conn, 1)
	go func() {
		c, _ := ln.Accept()
		accepted <- c
	}()
	conn, err := stdnet.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if srv := <-accepted; srv != nil {
		defer srv.Close()
	}
	c := closedByPeerConn{conn}
	wt := &WebSocketTransport{conn: c, localID: 1, serverID: 2, br: bufio.NewReader(c), state: ConnOpen}
	if err := wt.Close(); err != nil {
		t.Fatalf("Close = %v, want nil", err)
	}
	if err := wt.Close(); err != nil {
		t.Fatalf("second Close = %v, want nil", err)
	}
}

func TestWebSocketCloseIsALeaveWhileTheServerIsSending(t *testing.T) {
	// The coop2d template saw a client that closed while the server streamed it views reported as dropped, not left, about one close in thirty on Linux: Close shut the socket right after its close frame, the server's next write to it failed, and the server's writer closed the connection before its reader got to the close frame.
	srv, err := ListenWebSocket("127.0.0.1:0", 1, Auth{GracePeriod: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	for i := range 30 {
		client, err := DialWebSocket("ws://"+srv.Addr().String(), nil)
		if err != nil {
			t.Fatal(err)
		}
		joined := nextEvent(t, srv, srv.changed)
		if joined.Kind != PeerJoined {
			t.Fatalf("close %d: event = %+v, want joined", i, joined)
		}
		stop, sent := make(chan struct{}), make(chan struct{})
		go func() {
			defer close(sent)
			for {
				select {
				case <-stop:
					return
				default:
				}
				_ = srv.Send(joined.Peer, ChannelUnreliable, []byte("view"))
				time.Sleep(50 * time.Microsecond)
			}
		}()
		recvOn(t, client, client.changed)
		closeErr := client.Close()
		close(stop)
		<-sent
		if closeErr != nil {
			t.Fatalf("close %d: Close = %v", i, closeErr)
		}
		if ev := nextEvent(t, srv, srv.changed); ev != (PeerEvent{Kind: PeerLeft, Peer: joined.Peer}) {
			t.Fatalf("close %d: event = %+v, want the client to have left", i, ev)
		}
	}
}
