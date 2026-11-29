package netplay

import (
	"bytes"
	"errors"
	"testing"
	"time"
)

func TestAckTrackerTracksGaps(t *testing.T) {
	var a AckTracker
	a.Receive(0)
	a.Receive(2)
	h := a.Header()
	if h.Next != 1 || h.Mask != 1 {
		t.Fatalf("header after gap = %+v", h)
	}
	a.Receive(1)
	if h = a.Header(); h.Next != 3 || h.Mask != 0 {
		t.Fatalf("header after fill = %+v", h)
	}
	b := make([]byte, AckHeaderSize)
	if !h.Encode(b) {
		t.Fatal("encode failed")
	}
	if got, ok := DecodeAckHeader(b); !ok || got != h {
		t.Fatalf("decode = %+v, %v", got, ok)
	}
	if h.Encode(b[:AckHeaderSize-1]) {
		t.Fatal("encode into a short buffer succeeded")
	}
	if _, ok := DecodeAckHeader(b[:AckHeaderSize-1]); ok {
		t.Fatal("decode of a short buffer succeeded")
	}
}

// Filling a gap that does not close the next one must still shift the mask, so later arrivals stay at Next+1+i.
func TestAckTrackerKeepsLaterGapAligned(t *testing.T) {
	var a AckTracker
	for _, seq := range []uint32{0, 3, 1} {
		a.Receive(seq)
	}
	if h := a.Header(); h.Next != 2 || h.Mask != 1 {
		t.Fatalf("header = %+v, want Next 2 and seq 3 at bit 0", h)
	}
	a.Receive(2)
	if h := a.Header(); h.Next != 4 || h.Mask != 0 {
		t.Fatalf("header after closing the gap = %+v", h)
	}
	a.Receive(3)
	a.Receive(4 + 64)
	a.Receive(4 + 65)
	if h := a.Header(); h.Next != 4 || h.Mask != 1<<63 {
		t.Fatalf("header with far arrivals = %+v", h)
	}
}

func TestPacerCoalescesFramedReliableMessages(t *testing.T) {
	p := NewPacer(CongestionConfig{RateMin: 100, RateMax: 1000, InitialRate: 500, MTU: 9})
	for _, m := range []Outbound{
		{Payload: []byte("abc"), Reliable: true},
		{Payload: []byte("de"), Reliable: true},
		{Payload: []byte("f"), Reliable: true},
		{Payload: []byte("u")},
		{Payload: []byte("g"), Reliable: true},
	} {
		if err := p.Enqueue(m); err != nil {
			t.Fatal(err)
		}
	}
	if err := p.Enqueue(Outbound{Payload: []byte("12345678"), Reliable: true}); !errors.Is(err, ErrPayloadTooLarge) {
		t.Fatalf("oversized enqueue = %v", err)
	}
	if p.QueueBytes() != 8 {
		t.Fatalf("QueueBytes = %d", p.QueueBytes())
	}
	var got [][]byte
	for now := time.Unix(0, 0); p.QueueBytes() > 0; now = now.Add(time.Second) {
		got = append(got, p.Poll(now)...)
	}
	// "abc"+"de" fill 9 bytes with framing; "f" cannot join them, and the unreliable "u" never coalesces.
	want := [][]string{{"abc", "de"}, {"f"}, {"u"}, {"g"}}
	if len(got) != len(want) {
		t.Fatalf("datagrams = %q", got)
	}
	for i, d := range got {
		if len(d) > 9 {
			t.Fatalf("datagram %d is %d bytes, over the MTU", i, len(d))
		}
		msgs, err := SplitDatagram(d)
		if err != nil {
			t.Fatalf("split datagram %d: %v", i, err)
		}
		if len(msgs) != len(want[i]) {
			t.Fatalf("datagram %d = %q, want %q", i, msgs, want[i])
		}
		for j := range msgs {
			if string(msgs[j]) != want[i][j] {
				t.Fatalf("datagram %d = %q, want %q", i, msgs, want[i])
			}
		}
	}
	if p.DrainTime() != 0 {
		t.Fatalf("DrainTime = %v after draining", p.DrainTime())
	}
}

func TestPacerSpreadsDatagramsAtRate(t *testing.T) {
	// 100 bytes per second and 10-byte datagrams: one datagram every 100 ms.
	p := NewPacer(CongestionConfig{RateMin: 100, RateMax: 100, MTU: 10})
	for range 5 {
		if err := p.Enqueue(Outbound{Payload: []byte("12345678")}); err != nil {
			t.Fatal(err)
		}
	}
	if d := p.DrainTime(); d != 400*time.Millisecond {
		t.Fatalf("DrainTime = %v", d)
	}
	start := time.Unix(100, 0)
	if n := len(p.Poll(start)); n != 1 {
		t.Fatalf("first poll sent %d datagrams", n)
	}
	if n := len(p.Poll(start.Add(99 * time.Millisecond))); n != 0 {
		t.Fatalf("poll before the deadline sent %d datagrams", n)
	}
	if n := len(p.Poll(start.Add(300 * time.Millisecond))); n != 3 {
		t.Fatalf("poll after 300 ms sent %d datagrams", n)
	}
	if n := len(p.Poll(start.Add(400 * time.Millisecond))); n != 1 {
		t.Fatalf("last poll sent %d datagrams", n)
	}
}

func TestPacerDoesNotBurstAfterIdle(t *testing.T) {
	p := NewPacer(CongestionConfig{RateMin: 100, RateMax: 100, MTU: 10})
	if err := p.Enqueue(Outbound{Payload: []byte("12345678")}); err != nil {
		t.Fatal(err)
	}
	start := time.Unix(0, 0)
	if n := len(p.Poll(start)); n != 1 {
		t.Fatalf("first poll sent %d datagrams", n)
	}
	for range 10 {
		if err := p.Enqueue(Outbound{Payload: []byte("12345678")}); err != nil {
			t.Fatal(err)
		}
	}
	// Ten idle seconds would cover all ten datagrams if the pacer banked them.
	if n := len(p.Poll(start.Add(10 * time.Second))); n != 1 {
		t.Fatalf("poll after idle sent %d datagrams, want 1", n)
	}
}

func TestPacerAIMDStaysInBounds(t *testing.T) {
	p := NewPacer(CongestionConfig{RateMin: 100, RateMax: 1000, InitialRate: 500})
	p.Acked(800)
	if p.Rate() != 600 {
		t.Fatalf("rate after ack = %d, want 600", p.Rate())
	}
	p.Lost()
	if r := p.Rate(); r < 419 || r > 420 || p.LossStreak() != 1 {
		t.Fatalf("rate after loss = %d, streak %d", p.Rate(), p.LossStreak())
	}
	for range 20 {
		p.Lost()
	}
	if p.Rate() != 100 {
		t.Fatalf("rate after losses = %d, want RateMin", p.Rate())
	}
	p.Acked(1 << 20)
	if p.Rate() != 1000 || p.LossStreak() != 0 {
		t.Fatalf("rate after a large ack = %d, streak %d", p.Rate(), p.LossStreak())
	}
	p.SetRate(5)
	if p.Rate() != 100 {
		t.Fatalf("SetRate below the minimum = %d", p.Rate())
	}
}

func TestSplitDatagramRejectsMalformed(t *testing.T) {
	for _, d := range [][]byte{nil, {0}, {0, 0}, {0, 3, 'a', 'b'}, {0, 1, 'a', 0}} {
		if _, err := SplitDatagram(d); !errors.Is(err, ErrMalformedDatagram) {
			t.Fatalf("SplitDatagram(%v) = %v", d, err)
		}
	}
}

func FuzzSplitDatagram(f *testing.F) {
	f.Add([]byte{0, 3, 'a', 'b', 'c', 0, 1, 'd'})
	f.Add([]byte{0, 9, 'x'})
	f.Fuzz(func(t *testing.T, d []byte) {
		msgs, err := SplitDatagram(d)
		if err != nil {
			return
		}
		var re []byte
		for _, m := range msgs {
			if len(m) == 0 {
				t.Fatal("split returned an empty message")
			}
			re = append(re, byte(len(m)>>8), byte(len(m)))
			re = append(re, m...)
		}
		if !bytes.Equal(re, d) {
			t.Fatalf("reframed %v, want %v", re, d)
		}
	})
}
