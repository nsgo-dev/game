//go:build (darwin && !ios) || (linux && !android) || windows

package eos

import (
	"runtime"
	"strings"
	"testing"
	"unsafe"
)

func TestCallbackRegistryLifecycleAndOwnerPurge(t *testing.T) {
	reg := newCallbackRegistry()

	var (
		gotCode int32
		gotUser uintptr
		called  int
	)
	tok1 := reg.register(10, func(code int32, data unsafe.Pointer) {
		called++
		gotCode = code
		info := (*eosAuthLoginCallbackInfo)(data)
		gotUser = info.localUserID
	})
	tok2 := reg.register(10, func(int32, unsafe.Pointer) {
		t.Error("purged callback must not fire")
	})
	tok3 := reg.register(20, func(code int32, _ unsafe.Pointer) {
		if code != eosResultSuccess {
			t.Errorf("owner 20 code = %d", code)
		}
		called++
	})

	info := eosAuthLoginCallbackInfo{
		resultCode:  eosResultSuccess,
		clientData:  tok1,
		localUserID: 0xdeadbeef,
	}
	reg.dispatch(unsafe.Pointer(&info))
	// Second dispatch of the same token must be a no-op.
	reg.dispatch(unsafe.Pointer(&info))

	if called != 1 || gotCode != eosResultSuccess || gotUser != 0xdeadbeef {
		t.Fatalf("called=%d code=%d user=%x", called, gotCode, gotUser)
	}
	if got := reg.pendingForOwner(10); got != 1 {
		t.Fatalf("pendingForOwner(10) = %d, want 1", got)
	}
	if removed := reg.removeOwner(10); removed != 1 {
		t.Fatalf("removeOwner(10) = %d, want 1", removed)
	}
	// Dispatching purged tok2 must not invoke callback.
	stale := eosCallbackHeader{resultCode: eosResultSuccess, clientData: tok2}
	reg.dispatch(unsafe.Pointer(&stale))

	// Owner 20 callback still fires cleanly.
	other := eosCallbackHeader{resultCode: eosResultSuccess, clientData: tok3}
	reg.dispatch(unsafe.Pointer(&other))
	if called != 2 {
		t.Fatalf("called = %d, want 2", called)
	}
	// Nil pointer dispatch must not panic.
	reg.dispatch(nil)
}

func TestCallbackHeaderOffsetsMatchEOSABI(t *testing.T) {
	// Every EOS callback info struct must place ResultCode at offset 0 and ClientData at the same offset as eosCallbackHeader.
	wantClientData := unsafe.Offsetof(eosCallbackHeader{}.clientData)
	for _, tc := range []struct {
		name  string
		rcOff uintptr
		cdOff uintptr
	}{
		{"AuthLogin", unsafe.Offsetof(eosAuthLoginCallbackInfo{}.resultCode), unsafe.Offsetof(eosAuthLoginCallbackInfo{}.clientData)},
		{"ConnectLogin", unsafe.Offsetof(eosConnectLoginCallbackInfo{}.resultCode), unsafe.Offsetof(eosConnectLoginCallbackInfo{}.clientData)},
		{"ConnectCreateUser", unsafe.Offsetof(eosConnectCreateUserCallbackInfo{}.resultCode), unsafe.Offsetof(eosConnectCreateUserCallbackInfo{}.clientData)},
	} {
		if tc.rcOff != 0 {
			t.Errorf("%s: resultCode offset = %d, want 0", tc.name, tc.rcOff)
		}
		if tc.cdOff != wantClientData {
			t.Errorf("%s: clientData offset = %d, want %d", tc.name, tc.cdOff, wantClientData)
		}
	}
}

func TestLibraryCandidates(t *testing.T) {
	if got := libraryCandidates("/custom/eos.dylib"); len(got) != 1 || got[0] != "/custom/eos.dylib" {
		t.Fatalf("explicit = %v", got)
	}
	cands := libraryCandidates("")
	if len(cands) == 0 {
		t.Fatal("expected default library candidates")
	}
	last := cands[len(cands)-1]
	switch runtime.GOOS {
	case "darwin":
		if last != "libEOSSDK-Mac-Shipping.dylib" {
			t.Fatalf("darwin candidate = %q", last)
		}
	case "linux":
		if last != "libEOSSDK-Linux-Shipping.so" {
			t.Fatalf("linux candidate = %q", last)
		}
	case "windows":
		if !strings.HasPrefix(last, "EOSSDK-Win") || !strings.HasSuffix(last, ".dll") {
			t.Fatalf("windows candidate = %q", last)
		}
	}
}

func TestCStringHelpers(t *testing.T) {
	b := cStringBytes("hello\x00world")
	if got := cStringFromSlice(b); got != "hello" {
		t.Fatalf("cStringFromSlice = %q, want hello", got)
	}
	if got := goStringFromPtr(&b[0]); got != "hello" {
		t.Fatalf("goStringFromPtr = %q, want hello", got)
	}
	if got := goStringFromPtr(nil); got != "" {
		t.Fatalf("goStringFromPtr(nil) = %q", got)
	}
	if optCStringBytes("") != nil {
		t.Fatal("optCStringBytes empty should be nil")
	}
	if cStringPtr(nil) != nil {
		t.Fatal("cStringPtr(nil) should be nil")
	}
}
