package wsproto

import (
	"bufio"
	"bytes"
	"errors"
	"math"
	"testing"
)

func TestWriteFrameLimitRSVRoundTrip(t *testing.T) {
	sizes := []int{
		0,
		1,
		125,
		126,
		200,
		0xFFFF,
		EagerAlloc,
		EagerAlloc + 13,
		2*EagerAlloc + 5,
	}
	for _, size := range sizes {
		payload := make([]byte, size)
		for i := range payload {
			payload[i] = byte(i*31 + 7)
		}
		for _, masked := range []bool{false, true} {
			var wire bytes.Buffer
			if err := WriteFrameLimitRSV(&wire, RSV1, OpBinary, masked, payload, math.MaxUint64); err != nil {
				t.Fatalf("size=%d masked=%v WriteFrameLimitRSV: %v", size, masked, err)
			}
			fin, rsv, op, got, gotMasked, err := ReadFrameLimitRSV(bufio.NewReader(&wire), MaxMessageSize)
			if err != nil {
				t.Fatalf("size=%d masked=%v ReadFrameLimitRSV: %v", size, masked, err)
			}
			if !fin || rsv != RSV1 || op != OpBinary || gotMasked != masked {
				t.Fatalf("size=%d masked=%v header mismatch: fin=%v rsv=%#x op=%#x gotMasked=%v", size, masked, fin, rsv, op, gotMasked)
			}
			if !bytes.Equal(got, payload) {
				t.Fatalf("size=%d masked=%v payload mismatch (got %d bytes, want %d)", size, masked, len(got), len(payload))
			}
		}
	}
}

func TestWriteFrameLimitRejectsOversizedPayload(t *testing.T) {
	var wire bytes.Buffer
	err := WriteFrameLimit(&wire, OpText, true, []byte("hello"), 4)
	if !errors.Is(err, ErrPayloadTooLarge) {
		t.Fatalf("WriteFrameLimit = %v, want ErrPayloadTooLarge", err)
	}
	if wire.Len() != 0 {
		t.Fatalf("WriteFrameLimit wrote %d bytes on error, want 0", wire.Len())
	}
}
