package main

import (
	"errors"
	"math"
	"reflect"
	"testing"
)

func TestWireMessagesRoundTrip(t *testing.T) {
	for _, h := range []hello{{create: true}, {code: "ABC234"}} {
		got, err := decodeHello(encodeHello(h))
		if err != nil || got != h {
			t.Errorf("hello %+v: got %+v, %v", h, got, err)
		}
	}
	w := welcome{code: "ABC234", you: 7}
	if got, err := decodeWelcome(encodeWelcome(w)); err != nil || got != w {
		t.Errorf("welcome: got %+v, %v", got, err)
	}
	if got, err := decodeRefused(encodeRefused(RefusedRoomFull)); err != nil || got != RefusedRoomFull {
		t.Errorf("refused: got %v, %v", got, err)
	}
	for _, in := range []Input{0, MoveLeft | MoveUp, MoveRight | MoveDown} {
		if got, err := decodeInput(encodeInput(in)); err != nil || got != in {
			t.Errorf("input %v: got %v, %v", in, got, err)
		}
	}
	v := View{Tick: 1 << 40, You: 3, Charge: 150, Cleared: true, Players: []ViewPlayer{
		{ID: 2, Connected: true, X: 12.5, Y: 180},
		{ID: 3, Connected: true, Downed: true, ReviveProgress: 12, X: 0, Y: 0.25},
		{ID: 9, Downed: true, RespawnProgress: 70000, X: 319, Y: 90},
	}}
	got, err := decodeView(encodeView(v))
	if err != nil {
		t.Fatal(err)
	}
	v.Players[2].RespawnProgress = 1<<16 - 1 // progress past the wire's range is clamped
	if !reflect.DeepEqual(got, v) {
		t.Fatalf("view: got %+v, want %+v", got, v)
	}
	if me, ok := got.Me(); !ok || me.ID != 3 || !me.Downed {
		t.Fatalf("Me() = %+v, %v", me, ok)
	}
}

func TestWireRefusesMalformedMessages(t *testing.T) {
	long := make([]byte, maxCodeLen+1)
	for i := range long {
		long[i] = 'A'
	}
	for _, b := range [][]byte{
		nil,
		{msgCreate, 0},
		{msgJoin},
		{msgJoin, 0},
		{msgJoin, 3, 'A', 'B'},
		append([]byte{msgJoin, byte(len(long))}, long...),
		{msgView},
	} {
		if _, err := decodeHello(b); !errors.Is(err, errMalformed) {
			t.Errorf("decodeHello(%v) = %v, want errMalformed", b, err)
		}
	}
	if _, err := decodeWelcome([]byte{msgWelcome, 2, 'A', 'B', 0, 0}); !errors.Is(err, errMalformed) {
		t.Errorf("short welcome: %v", err)
	}
	if _, err := decodeRefused([]byte{msgRefused, 0}); !errors.Is(err, errMalformed) {
		t.Errorf("refusal without a reason: %v", err)
	}
	for _, b := range [][]byte{{msgInput}, {msgInput, byte(MoveLeft), 0}, {msgInput, 1 << 4}, {msgView, 1}} {
		if _, err := decodeInput(b); !errors.Is(err, errMalformed) {
			t.Errorf("decodeInput(%v) = %v, want errMalformed", b, err)
		}
	}
	view := encodeView(View{Tick: 1, You: 1, Players: []ViewPlayer{{ID: 1, Connected: true}}})
	if _, err := decodeView(view[:len(view)-1]); !errors.Is(err, errMalformed) {
		t.Errorf("truncated view: %v", err)
	}
	bad := append([]byte(nil), view...)
	bad[viewHeader+4] = 0x80
	if _, err := decodeView(bad); !errors.Is(err, errMalformed) {
		t.Errorf("view with unknown flags: %v", err)
	}
	bad = append([]byte(nil), view...)
	bad[viewHeader-2] = 0x80
	if _, err := decodeView(bad); !errors.Is(err, errMalformed) {
		t.Errorf("view with unknown room flags: %v", err)
	}
	bad = encodeView(View{Tick: 1, You: 1, Players: []ViewPlayer{{ID: 1, Connected: true, X: float32(math.NaN())}}})
	if _, err := decodeView(bad); !errors.Is(err, errMalformed) {
		t.Errorf("view with a position that is not a number: %v", err)
	}
}

func TestLaunchReadsFlagsAndInviteLinks(t *testing.T) {
	if got := parseLaunch(nil); got != (Launch{Server: defaultServer}) {
		t.Errorf("no flags: %+v", got)
	}
	if got := parseLaunch([]string{"-serve", ":9000"}); got.Serve != ":9000" || got.Server != defaultServer {
		t.Errorf("-serve: %+v", got)
	}
	if got := parseLaunch([]string{"-server", "ws://host/coop", "-room", "ABC234"}); got != (Launch{Server: "ws://host/coop", Room: "ABC234"}) {
		t.Errorf("-server -room: %+v", got)
	}
	if got := parseLaunch([]string{"-test.v", "-room", "X"}); got != (Launch{Server: defaultServer}) {
		t.Errorf("a command line of other flags: %+v", got)
	}
	l := parseLaunch(nil).withLink("https://play.example.com/?room=ABC234&server=wss%3A%2F%2Fplay.example.com%2Fcoop")
	if l.Room != "ABC234" || l.Server != "wss://play.example.com/coop" {
		t.Errorf("invite link: %+v", l)
	}
	if l := (Launch{Server: defaultServer, Room: "KEEP"}).withLink(""); l.Room != "KEEP" || l.Server != defaultServer {
		t.Errorf("no link: %+v", l)
	}
}
