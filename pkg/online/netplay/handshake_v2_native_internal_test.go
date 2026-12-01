//go:build !js

package netplay

import (
	"errors"
	"testing"
	"time"
)

func TestWebSocketReportsStructuredReject(t *testing.T) {
	auth := Auth{VerifyHello: func(Hello) error {
		return &RejectError{Code: RejectMaintenance, Reason: "deploying, try later", RetryAfter: 90 * time.Second}
	}}
	srv, url := listenWS(t, auth)
	_ = srv

	_, err := DialWebSocketWith(url, DialOptions{Token: []byte("t"), ClientVersion: "9.9.9"})
	var rejected *RejectError
	if !errors.As(err, &rejected) {
		t.Fatalf("dial = %v, want a *RejectError", err)
	}
	if rejected.Code != RejectMaintenance {
		t.Fatalf("code = %v, want maintenance", rejected.Code)
	}
	if rejected.RetryAfter != 90*time.Second {
		t.Fatalf("retry after = %v, want 90s", rejected.RetryAfter)
	}
	if rejected.Reason != "deploying, try later" {
		t.Fatalf("reason = %q", rejected.Reason)
	}
	if !errors.Is(err, ErrRejected) {
		t.Fatal("the rejection does not match ErrRejected")
	}
}

func TestWebSocketGatesOldClientBuilds(t *testing.T) {
	srv, url := listenWS(t, Auth{MinClientVersion: "2.0.0"})
	_ = srv

	for name, version := range map[string]string{"older": "1.9.9", "missing": "", "unparsable": "dev"} {
		_, err := DialWebSocketWith(url, DialOptions{Token: []byte("t"), ClientVersion: version})
		var rejected *RejectError
		if !errors.As(err, &rejected) || rejected.Code != RejectUpdateRequired {
			t.Errorf("%s client (%q) = %v, want RejectUpdateRequired", name, version, err)
		}
	}

	wt, err := DialWebSocketWith(url, DialOptions{Token: []byte("t"), ClientVersion: "2.0.1"})
	if err != nil {
		t.Fatalf("an up-to-date client was refused: %v", err)
	}
	_ = wt.Close()
}

func TestWebSocketVerifyHelloSeesTheClientVersion(t *testing.T) {
	seen := make(chan Hello, 1)
	srv, url := listenWS(t, Auth{VerifyHello: func(h Hello) error {
		seen <- h
		return nil
	}})
	_ = srv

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
	srv, url := listenWS(t, Auth{
		Verify:      func(PeerID, []byte) error { verifyCalled = true; return errors.New("old verify refused") },
		VerifyHello: func(Hello) error { return nil },
	})
	_ = srv
	wt, err := DialWebSocketWith(url, DialOptions{Token: []byte("t"), ClientVersion: "1.0.0"})
	if err != nil {
		t.Fatalf("a VerifyHello that accepts was overridden by Verify: %v", err)
	}
	defer wt.Close()
	if verifyCalled {
		t.Fatal("Verify ran although VerifyHello is set")
	}
}
