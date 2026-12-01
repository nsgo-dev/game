package netplay

import (
	"testing"

	"github.com/nsgo-dev/game/internal/fuzztest"
)

func FuzzParseSealed(f *testing.F) {
	var key [hsKeySize]byte
	for i := range key {
		key[i] = byte(i + 1)
	}
	c := newUDPCipher(key)
	f.Add(c.seal(nil, udpDirClientToServer, udpData, 2, 1, ChannelUnreliable, []byte("hello")))
	f.Add(c.seal(nil, udpDirServerToClient, udpPong, 1, 7, ChannelReliableOrdered, nil))
	f.Add(make([]byte, udpSealedHeader))
	f.Add(make([]byte, udpSealedHeader-1))
	f.Add([]byte{})

	f.Fuzz(func(t *testing.T, data []byte) {
		var (
			sh sealedHeader
			ok bool
		)
		fuzztest.CheckAlloc(t, "parseSealed", len(data), 16, 1<<20, func() {
			sh, ok = parseSealed(data)
		})
		if len(data) < udpSealedHeader {
			if ok {
				t.Fatalf("parseSealed accepted %d-byte datagram (< %d)", len(data), udpSealedHeader)
			}
			return
		}
		if !ok {
			t.Fatalf("parseSealed rejected %d-byte datagram (>= %d)", len(data), udpSealedHeader)
		}
		if sh.typ != data[0] || Channel(data[9]) != sh.ch {
			t.Fatalf("parseSealed header fields do not match raw bytes")
		}
		// Exercise authenticated open path as well; arbitrary bytes must never panic or over-allocate.
		fuzztest.CheckAlloc(t, "udpCipher.open", len(data), 16, 1<<20, func() {
			_, _ = c.open(nil, udpDirClientToServer, data)
		})
	})
}
