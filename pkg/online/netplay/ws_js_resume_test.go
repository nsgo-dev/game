//go:build js && wasm

package netplay

import (
	"errors"
	"syscall/js"
	"testing"
)

// fakeWebSocket replaces the browser's WebSocket constructor with one that records the sockets a transport opens, so a test can drive the WebSocket handshake path without a server.
type fakeWebSocket struct {
	value js.Value
	send  js.Func
	close js.Func
	sent  *[][]byte
}

// installFakeWebSocket swaps the global WebSocket for a recording constructor until the test ends.
func installFakeWebSocket(t *testing.T) *[]fakeWebSocket {
	t.Helper()
	prior := js.Global().Get("WebSocket")
	made := &[]fakeWebSocket{}
	ctor := js.FuncOf(func(this js.Value, args []js.Value) any {
		obj := js.Global().Get("Object").New()
		sent := &[][]byte{}
		send := js.FuncOf(func(_ js.Value, sendArgs []js.Value) any {
			if len(sendArgs) > 0 && sendArgs[0].Truthy() {
				u8 := sendArgs[0]
				buf := make([]byte, u8.Get("byteLength").Int())
				js.CopyBytesToGo(buf, u8)
				*sent = append(*sent, buf)
			}
			return nil
		})
		closeFn := js.FuncOf(func(js.Value, []js.Value) any { return nil })
		obj.Set("url", args[0])
		obj.Set("send", send)
		obj.Set("close", closeFn)
		*made = append(*made, fakeWebSocket{value: obj, send: send, close: closeFn, sent: sent})
		return obj
	})
	js.Global().Set("WebSocket", ctor)
	t.Cleanup(func() {
		js.Global().Set("WebSocket", prior)
		ctor.Release()
		for _, f := range *made {
			f.send.Release()
			f.close.Release()
		}
	})
	return made
}

// A page that stored a ResumeToken dials with DialWebSocketResume, which seeds the resume state before the handshake and takes the session from the welcome, and ResumeToken returns the replaced credential afterwards.
func TestJSDialWebSocketResumeSeedsTheStoredToken(t *testing.T) {
	made := installFakeWebSocket(t)
	var secret [hsSecretSize]byte
	for i := range secret {
		secret[i] = byte(i + 1)
	}
	stored := encodeResumeToken(resumeState{peer: 7, secret: secret})

	wt, err := DialWebSocketResume("ws://example.test/game", []byte("tok"), stored)
	if err != nil {
		t.Fatalf("DialWebSocketResume: %v", err)
	}
	defer func() { _ = wt.Close() }()
	if n := len(*made); n != 1 {
		t.Fatalf("opened %d WebSockets, want 1", n)
	}
	if tok := wt.ResumeToken(); tok != stored {
		t.Fatalf("ResumeToken before a welcome = %q, want the stored credential", tok)
	}

	wt.mu.Lock()
	nonce := wt.nonce
	seeded := wt.resume
	wt.mu.Unlock()
	want, err := decodeResumeToken(stored)
	if err != nil {
		t.Fatalf("decode stored token: %v", err)
	}
	if seeded != want {
		t.Fatalf("seeded resume state = %+v, want %+v", seeded, want)
	}

	var fresh [hsSecretSize]byte
	for i := range fresh {
		fresh[i] = byte(0x80 + i)
	}
	welcomeBytes := encodeWelcome(welcome{nonce: nonce, peer: 42, server: 1, resumed: true, secret: fresh})
	wt.onMessage((*made)[0].value, welcomeBytes)

	if got := wt.LocalID(); got != 42 {
		t.Fatalf("LocalID = %d after the welcome, want 42", got)
	}
	if !wt.Resumed() {
		t.Fatal("Resumed = false, want true for a resumed welcome")
	}
	if state := wt.State(); state != ConnOpen {
		t.Fatalf("State = %v after the welcome, want open", state)
	}
	replaced := wt.ResumeToken()
	back, err := decodeResumeToken(replaced)
	if err != nil || back.peer != 42 || back.secret != fresh {
		t.Fatalf("ResumeToken after the welcome decodes to %+v (err %v), want peer 42 and the welcome secret", back, err)
	}
	if replaced == stored {
		t.Fatal("the welcome did not replace the token")
	}
}

// DialWebSocketResume refuses a malformed token before it touches the WebSocket API.
func TestJSDialWebSocketResumeRefusesAMalformedToken(t *testing.T) {
	made := installFakeWebSocket(t)
	if _, err := DialWebSocketResume("ws://example.test/game", []byte("tok"), "not a token"); !errors.Is(err, ErrInvalidResumeToken) {
		t.Fatalf("err = %v, want ErrInvalidResumeToken", err)
	}
	if n := len(*made); n != 0 {
		t.Fatalf("a malformed token opened %d WebSockets, want none", n)
	}
}
