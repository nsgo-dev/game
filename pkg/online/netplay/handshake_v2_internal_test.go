//go:build !js

package netplay

import (
	"errors"
	"testing"
)

func TestVersionOneHelloAndRejectStayReadable(t *testing.T) {
	// A version-1 client's hello is refused by version, and the nonce comes back so the server can answer it.
	var nonce [hsNonceSize]byte
	for i := range nonce {
		nonce[i] = byte(i)
	}
	v1 := make([]byte, hsHelloHeader)
	v1[0], v1[1] = hsHello, 1
	copy(v1[2:18], nonce[:])
	if _, err := decodeHello(v1); !errors.Is(err, errHandshakeVersion) {
		t.Fatalf("a version-1 hello = %v, want errHandshakeVersion", err)
	}

	reply := encodeRejectV1(nonce, hsReasonVersion, 0)
	w, err := acceptServerHandshake(reply, nonce)
	var rejected *RejectError
	if !errors.As(err, &rejected) || rejected.Code != RejectHandshakeVersion || rejected.Reason != hsReasonVersion {
		t.Fatalf("the version-1 reject = %+v, %v, want RejectHandshakeVersion", rejected, err)
	}
	if w.nonce != nonce {
		t.Fatalf("the version-1 reject nonce = %x, want %x", w.nonce, nonce)
	}
}

func TestClientVersionComparison(t *testing.T) {
	for _, tc := range []struct {
		got, min string
		old      bool
	}{
		{"1.0.0", "1.0.0", false},
		{"1.0.1", "1.0.0", false},
		{"1.8.9", "1.9.0", true},
		{"1.9", "1.9.0", false},
		{"2", "1.9.9", false},
		{"1.9.9.9", "1.9.9", true},
		{"dev", "1.0.0", true},
	} {
		got, ok1 := parseClientVersion(tc.got)
		min, ok2 := parseClientVersion(tc.min)
		if !ok1 || !ok2 {
			if !tc.old {
				t.Errorf("parse %q or %q failed", tc.got, tc.min)
			}
			continue
		}
		if lessVersion(got, min) != tc.old {
			t.Errorf("lessVersion(%q, %q) = %v, want %v", tc.got, tc.min, lessVersion(got, min), tc.old)
		}
	}
}
