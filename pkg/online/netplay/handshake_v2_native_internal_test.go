//go:build !js

package netplay

import (
	"bytes"
	"encoding/binary"
	"errors"
	"testing"
	"time"
)

type rejectCodeCase struct {
	name       string
	code       RejectCode
	reason     string
	retryAfter time.Duration
	wantRetry  time.Duration
}

var allRejectCodeCases = []rejectCodeCase{
	{"unspecified", RejectUnspecified, "custom refusal", 0, 0},
	{"server_full", RejectServerFull, "lobby at capacity", 15 * time.Second, 15 * time.Second},
	{"maintenance", RejectMaintenance, "deploying, try later", 90 * time.Second, 90 * time.Second},
	{"update_required", RejectUpdateRequired, "please update your client", 0, 0},
	{"banned", RejectBanned, "account suspended", 24 * time.Hour, 24 * time.Hour},
	{"invalid_token", RejectInvalidToken, "token expired", 500 * time.Millisecond, time.Second},
	{"handshake_version", RejectHandshakeVersion, hsReasonVersion, 30 * time.Second, 30 * time.Second},
	{"already_signed_in", RejectAlreadySignedIn, reasonAlreadySignedIn, 0, 0},
}

func TestWebSocketReportsEveryRejectCodeWithRetryAfter(t *testing.T) {
	for _, tc := range allRejectCodeCases {
		t.Run(tc.name, func(t *testing.T) {
			auth := Auth{VerifyHello: func(Hello) error {
				return &RejectError{Code: tc.code, Reason: tc.reason, RetryAfter: tc.retryAfter}
			}}
			_, url := listenWS(t, auth)

			_, err := DialWebSocketWith(url, DialOptions{Token: []byte("t"), ClientVersion: "9.9.9"})
			var rejected *RejectError
			if !errors.As(err, &rejected) {
				t.Fatalf("dial = %v, want *RejectError", err)
			}
			if !errors.Is(err, ErrRejected) {
				t.Fatal("the rejection does not match ErrRejected")
			}
			if rejected.Code != tc.code {
				t.Fatalf("code = %v, want %v", rejected.Code, tc.code)
			}
			if rejected.RetryAfter != tc.wantRetry {
				t.Fatalf("retry after = %v, want %v", rejected.RetryAfter, tc.wantRetry)
			}
			if rejected.Reason != tc.reason {
				t.Fatalf("reason = %q, want %q", rejected.Reason, tc.reason)
			}
		})
	}
}

func TestWebSocketGatesOldClientBuilds(t *testing.T) {
	_, url := listenWS(t, Auth{MinClientVersion: "2.0.0"})

	for name, version := range map[string]string{"older": "1.9.9", "missing": "", "unparsable": "dev"} {
		_, err := DialWebSocketWith(url, DialOptions{Token: []byte("t"), ClientVersion: version})
		var rejected *RejectError
		if !errors.As(err, &rejected) || rejected.Code != RejectUpdateRequired {
			t.Errorf("%s client (%q) = %v, want RejectUpdateRequired", name, version, err)
		}
	}

	for _, version := range []string{"2.0.0", "2.0.1"} {
		wt, err := DialWebSocketWith(url, DialOptions{Token: []byte("t"), ClientVersion: version})
		if err != nil {
			t.Fatalf("an up-to-date client (%q) was refused: %v", version, err)
		}
		_ = wt.Close()
	}

	// An unparsable server MinClientVersion leaves the gate off rather than locking out every client.
	_, openURL := listenWS(t, Auth{MinClientVersion: "bad-config"})
	wt, err := DialWebSocketWith(openURL, DialOptions{Token: []byte("t"), ClientVersion: "0.1.0"})
	if err != nil {
		t.Fatalf("unparsable MinClientVersion refused client: %v", err)
	}
	_ = wt.Close()
}

func TestWebSocketVerifyHelloSeesTheClientVersion(t *testing.T) {
	seen := make(chan Hello, 1)
	_, url := listenWS(t, Auth{VerifyHello: func(h Hello) error {
		seen <- h
		return nil
	}})

	wt, err := DialWebSocketWith(url, DialOptions{Token: []byte("tok"), ClientVersion: "1.5.0"})
	if err != nil {
		t.Fatal(err)
	}
	defer wt.Close()
	select {
	case h := <-seen:
		if h.ClientVersion != "1.5.0" {
			t.Fatalf("client version = %q, want 1.5.0", h.ClientVersion)
		}
		if string(h.Token) != "tok" || h.Peer == 0 {
			t.Fatalf("hello = %+v", h)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("VerifyHello did not run")
	}
}

func TestVerifyHelloTakesPrecedenceOverVerify(t *testing.T) {
	verifyCalled := false
	_, url := listenWS(t, Auth{
		Verify:      func(PeerID, []byte) error { verifyCalled = true; return errors.New("old verify refused") },
		VerifyHello: func(Hello) error { return nil },
	})
	wt, err := DialWebSocketWith(url, DialOptions{Token: []byte("t"), ClientVersion: "1.0.0"})
	if err != nil {
		t.Fatalf("a VerifyHello that accepts was overridden by Verify: %v", err)
	}
	defer wt.Close()
	if verifyCalled {
		t.Fatal("Verify ran although VerifyHello is set")
	}
}

func TestWebSocketLegacyVerifyMapping(t *testing.T) {
	_, plainURL := listenWS(t, Auth{
		Verify: func(PeerID, []byte) error { return errors.New("bad credentials") },
	})
	_, err := DialWebSocketWith(plainURL, DialOptions{Token: []byte("t"), ClientVersion: "1.0.0"})
	var rejected *RejectError
	if !errors.As(err, &rejected) || rejected.Code != RejectInvalidToken || rejected.Reason != "bad credentials" || rejected.RetryAfter != 0 {
		t.Fatalf("legacy Verify plain error = %v, want RejectInvalidToken with text", err)
	}

	_, structuredURL := listenWS(t, Auth{
		Verify: func(PeerID, []byte) error {
			return &RejectError{Code: RejectBanned, Reason: "suspended", RetryAfter: 120 * time.Second}
		},
	})
	_, err = DialWebSocketWith(structuredURL, DialOptions{Token: []byte("t"), ClientVersion: "1.0.0"})
	rejected = nil
	if !errors.As(err, &rejected) || rejected.Code != RejectBanned || rejected.Reason != "suspended" || rejected.RetryAfter != 120*time.Second {
		t.Fatalf("legacy Verify *RejectError = %v, want RejectBanned with 120s", err)
	}
}

func TestWebSocketServerFullReturnsRejectServerFull(t *testing.T) {
	_, url := listenWS(t, Auth{MaxPeers: 1})
	first, err := DialWebSocketWith(url, DialOptions{Token: []byte("t"), ClientVersion: "1.0.0"})
	if err != nil {
		t.Fatalf("first client: %v", err)
	}
	defer first.Close()

	_, err = DialWebSocketWith(url, DialOptions{Token: []byte("t"), ClientVersion: "1.0.0"})
	var rejected *RejectError
	if !errors.As(err, &rejected) || rejected.Code != RejectServerFull || rejected.Reason != reasonServerFull {
		t.Fatalf("second client = %v, want RejectServerFull", err)
	}
}

func TestWebSocketVersionOneClientGetsReadableReject(t *testing.T) {
	srv, _ := listenWS(t, Auth{})
	conn, br := rawUpgrade(t, srv)
	defer func() { _ = conn.Close() }()

	var nonce [hsNonceSize]byte
	for i := range nonce {
		nonce[i] = byte(0x40 + i)
	}
	// Version-1 hello layout: type(1) version(1)=1 nonce(16) resumePeer(4) resumeSecret(16) tokenLen(2) token.
	v1Hello := make([]byte, hsHelloHeader+3)
	v1Hello[0], v1Hello[1] = hsHello, 1
	copy(v1Hello[2:18], nonce[:])
	binary.BigEndian.PutUint16(v1Hello[38:40], 3)
	copy(v1Hello[40:], "tok")

	if err := writeWSFrame(conn, wsOpBinary, true, v1Hello); err != nil {
		t.Fatalf("write v1 hello: %v", err)
	}
	_, _, payload, _, err := readWSFrame(br)
	if err != nil {
		t.Fatalf("read reject: %v", err)
	}
	// Verify the server sent the version-1 wire reject layout so a version-1 decoder can read it.
	if len(payload) < hsRejectV1Header || payload[0] != hsReject || payload[1] != 1 {
		t.Fatalf("reply header = %x, want hsReject version 1", payload)
	}
	reasonLen := int(binary.BigEndian.Uint16(payload[18:20]))
	if hsRejectV1Header+reasonLen != len(payload) || string(payload[20:]) != hsReasonVersion {
		t.Fatalf("v1 reject body = %q (len=%d), want %q", string(payload[20:]), reasonLen, hsReasonVersion)
	}
	w, err := acceptServerHandshake(payload, nonce)
	var rejected *RejectError
	if !errors.As(err, &rejected) || rejected.Code != RejectHandshakeVersion || rejected.Reason != hsReasonVersion || w.nonce != nonce {
		t.Fatalf("decoded v1 reject = (%x, %+v, %v), want RejectHandshakeVersion", w.nonce, rejected, err)
	}
}

func TestWebSocketMaxTokenWithClientVersion(t *testing.T) {
	wantToken := bytes.Repeat([]byte("a"), MaxTokenSize)
	seen := make(chan Hello, 1)
	_, url := listenWS(t, Auth{VerifyHello: func(h Hello) error {
		seen <- h
		return nil
	}})

	wt, err := DialWebSocketWith(url, DialOptions{Token: wantToken, ClientVersion: "2.3.4"})
	if err != nil {
		t.Fatalf("max-size token with ClientVersion refused: %v", err)
	}
	defer wt.Close()

	select {
	case h := <-seen:
		if !bytes.Equal(h.Token, wantToken) || h.ClientVersion != "2.3.4" {
			t.Fatalf("VerifyHello got token len=%d version=%q, want len=%d version=2.3.4", len(h.Token), h.ClientVersion, MaxTokenSize)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("VerifyHello did not run")
	}
}

func TestUDPReportsEveryRejectCodeWithRetryAfter(t *testing.T) {
	for _, tc := range allRejectCodeCases {
		t.Run(tc.name, func(t *testing.T) {
			srv := listenUDPServer(t, Auth{VerifyHello: func(Hello) error {
				return &RejectError{Code: tc.code, Reason: tc.reason, RetryAfter: tc.retryAfter}
			}})

			_, err := DialUDPWith(srv.Addr().String(), srv.PublicKey(), DialOptions{Token: []byte("t"), ClientVersion: "9.9.9"})
			var rejected *RejectError
			if !errors.As(err, &rejected) {
				t.Fatalf("dial = %v, want *RejectError", err)
			}
			if !errors.Is(err, ErrRejected) {
				t.Fatal("the rejection does not match ErrRejected")
			}
			if rejected.Code != tc.code {
				t.Fatalf("code = %v, want %v", rejected.Code, tc.code)
			}
			if rejected.RetryAfter != tc.wantRetry {
				t.Fatalf("retry after = %v, want %v", rejected.RetryAfter, tc.wantRetry)
			}
			if rejected.Reason != tc.reason {
				t.Fatalf("reason = %q, want %q", rejected.Reason, tc.reason)
			}
		})
	}
}

func TestUDPGatesOldClientBuilds(t *testing.T) {
	srv := listenUDPServer(t, Auth{MinClientVersion: "2.0.0"})

	for name, version := range map[string]string{"older": "1.9.9", "missing": "", "unparsable": "dev"} {
		_, err := DialUDPWith(srv.Addr().String(), srv.PublicKey(), DialOptions{Token: []byte("t"), ClientVersion: version})
		var rejected *RejectError
		if !errors.As(err, &rejected) || rejected.Code != RejectUpdateRequired {
			t.Errorf("%s UDP client (%q) = %v, want RejectUpdateRequired", name, version, err)
		}
	}

	for _, version := range []string{"2.0.0", "2.0.1"} {
		cli, err := DialUDPWith(srv.Addr().String(), srv.PublicKey(), DialOptions{Token: []byte("t"), ClientVersion: version})
		if err != nil {
			t.Fatalf("an up-to-date UDP client (%q) was refused: %v", version, err)
		}
		_ = cli.Close()
	}

	openSrv := listenUDPServer(t, Auth{MinClientVersion: "bad-config"})
	cli, err := DialUDPWith(openSrv.Addr().String(), openSrv.PublicKey(), DialOptions{Token: []byte("t"), ClientVersion: "0.1.0"})
	if err != nil {
		t.Fatalf("unparsable MinClientVersion refused UDP client: %v", err)
	}
	_ = cli.Close()
}

func TestUDPVerifyHelloSeesClientVersionAndTakesPrecedence(t *testing.T) {
	verifyCalled := false
	seen := make(chan Hello, 1)
	srv := listenUDPServer(t, Auth{
		Verify: func(PeerID, []byte) error {
			verifyCalled = true
			return errors.New("old verify refused")
		},
		VerifyHello: func(h Hello) error {
			seen <- h
			return nil
		},
	})

	cli, err := DialUDPWith(srv.Addr().String(), srv.PublicKey(), DialOptions{Token: []byte("tok"), ClientVersion: "1.5.0"})
	if err != nil {
		t.Fatalf("DialUDPWith: %v", err)
	}
	defer cli.Close()

	if verifyCalled {
		t.Fatal("Verify ran although VerifyHello is set")
	}
	select {
	case h := <-seen:
		if h.ClientVersion != "1.5.0" || string(h.Token) != "tok" || h.Peer == 0 {
			t.Fatalf("UDP VerifyHello got %+v, want token=tok clientVersion=1.5.0 peer!=0", h)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("VerifyHello did not run")
	}
}

func TestUDPLegacyVerifyMapping(t *testing.T) {
	plainSrv := listenUDPServer(t, Auth{
		Verify: func(PeerID, []byte) error { return errors.New("bad udp token") },
	})
	_, err := DialUDPWith(plainSrv.Addr().String(), plainSrv.PublicKey(), DialOptions{Token: []byte("t"), ClientVersion: "1.0.0"})
	var rejected *RejectError
	if !errors.As(err, &rejected) || rejected.Code != RejectInvalidToken || rejected.Reason != "bad udp token" || rejected.RetryAfter != 0 {
		t.Fatalf("UDP legacy Verify plain error = %v, want RejectInvalidToken with text", err)
	}

	structuredSrv := listenUDPServer(t, Auth{
		Verify: func(PeerID, []byte) error {
			return &RejectError{Code: RejectMaintenance, Reason: "restarting", RetryAfter: 45 * time.Second}
		},
	})
	_, err = DialUDPWith(structuredSrv.Addr().String(), structuredSrv.PublicKey(), DialOptions{Token: []byte("t"), ClientVersion: "1.0.0"})
	rejected = nil
	if !errors.As(err, &rejected) || rejected.Code != RejectMaintenance || rejected.Reason != "restarting" || rejected.RetryAfter != 45*time.Second {
		t.Fatalf("UDP legacy Verify *RejectError = %v, want RejectMaintenance with 45s", err)
	}
}

func TestUDPServerFullReturnsRejectServerFull(t *testing.T) {
	srv := listenUDPServer(t, Auth{MaxPeers: 1})
	first, err := DialUDPWith(srv.Addr().String(), srv.PublicKey(), DialOptions{Token: []byte("t"), ClientVersion: "1.0.0"})
	if err != nil {
		t.Fatalf("first UDP client: %v", err)
	}
	defer first.Close()

	_, err = DialUDPWith(srv.Addr().String(), srv.PublicKey(), DialOptions{Token: []byte("t"), ClientVersion: "1.0.0"})
	var rejected *RejectError
	if !errors.As(err, &rejected) || rejected.Code != RejectServerFull || rejected.Reason != reasonServerFull {
		t.Fatalf("second UDP client = %v, want RejectServerFull", err)
	}
}

func TestUDPVersionOneClientGetsReadableReject(t *testing.T) {
	srv := listenUDPServer(t, Auth{})
	raw := dialRawUDP(t, srv)

	var nonce [hsNonceSize]byte
	for i := range nonce {
		nonce[i] = byte(0x50 + i)
	}
	// Padded version-1 UDP hello (>= udpMinHello bytes).
	v1Hello := make([]byte, udpMinHello)
	v1Hello[0], v1Hello[1] = hsHello, 1
	copy(v1Hello[2:18], nonce[:])

	reply := udpExchange(t, raw, v1Hello)
	if len(reply) > len(v1Hello) {
		t.Fatalf("reply len = %d exceeds hello len = %d", len(reply), len(v1Hello))
	}
	if len(reply) < hsRejectV1Header || reply[0] != hsReject || reply[1] != 1 {
		t.Fatalf("reply header = %x, want hsReject version 1", reply)
	}
	reasonLen := int(binary.BigEndian.Uint16(reply[18:20]))
	if hsRejectV1Header+reasonLen != len(reply) || string(reply[20:]) != hsReasonVersion {
		t.Fatalf("v1 UDP reject body = %q (len=%d), want %q", string(reply[20:]), reasonLen, hsReasonVersion)
	}
	w, err := acceptServerHandshake(reply, nonce)
	var rejected *RejectError
	if !errors.As(err, &rejected) || rejected.Code != RejectHandshakeVersion || rejected.Reason != hsReasonVersion || w.nonce != nonce {
		t.Fatalf("decoded v1 UDP reject = (%x, %+v, %v), want RejectHandshakeVersion", w.nonce, rejected, err)
	}
}
