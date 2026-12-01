//go:build !js

package wsclient

import (
	"errors"
	"net"
	"testing"
)

// closedByReadLoopConn closes the connection right after the client's close frame is written, as the read loop does when the server's close frame or FIN arrives before Close gets to close the connection itself.
type closedByReadLoopConn struct{ net.Conn }

func (c closedByReadLoopConn) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	_ = c.Conn.Close()
	return n, err
}

func TestCloseAfterReadLoopClosedTheConnection(t *testing.T) {
	// Windows CI saw Close report "use of closed network connection" (#2729): the read loop had already closed the connection after the server answered the close frame.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	accepted := make(chan net.Conn, 1)
	go func() {
		c, _ := ln.Accept()
		accepted <- c
	}()
	conn, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	if srv := <-accepted; srv != nil {
		defer func() { _ = srv.Close() }()
	}
	c := &Client{conn: closedByReadLoopConn{conn}, state: Open, maxMessage: DefaultMaxMessage, closeCode: CloseAbnormal}
	if err := c.Close(CloseNormal, "done"); err != nil {
		t.Fatalf("Close = %v, want nil", err)
	}
	if err := c.Close(CloseNormal, "done"); err != nil {
		t.Fatalf("second Close = %v, want nil", err)
	}
}

var errTransport = errors.New("transport failure")

type failingCloseConn struct{ net.Conn }

func (failingCloseConn) Close() error { return errTransport }

func TestCloseConnReportsOtherErrors(t *testing.T) {
	if err := closeConn(failingCloseConn{}); !errors.Is(err, errTransport) {
		t.Fatalf("closeConn = %v, want %v", err, errTransport)
	}
}
