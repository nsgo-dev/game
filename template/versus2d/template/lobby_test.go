//go:build !js

package main

import (
	"testing"
	"time"
)

// stepPeer steps a client that is not on screen, readying it once it has an opponent, for use inside WaitUntil.
func stepPeer(t *testing.T, o *Online, ready bool) {
	t.Helper()
	if ready && o.Opponent() != 0 {
		o.Ready()
	}
	if err := o.Step(0, tick); err != nil {
		t.Fatal(err)
	}
}

// TestLobbyCreatesARoomPlaysAndRematches creates a room on the title screen, has a second client join it by the code shown, readies both, wins the match with one heavy, and plays a rematch.
func TestLobbyCreatesARoomPlaysAndRematches(t *testing.T) {
	url := startRelay(t)
	withRules(t, quickRules(1, 1))
	app, g := startGame(t, Launch{Server: url})
	app.Press("id:create")
	app.WaitFor("id:room-code", 5*time.Second)
	code := g.online.Code()
	if got := app.Find("id:room-code").Text; got != "Room "+code {
		t.Fatalf("room code %q, want Room %s", got, code)
	}
	guest := dial(t, url, code, Rules)
	app.WaitUntil(5*time.Second, func() bool { stepPeer(t, guest, false); return app.Exists("id:ready") })
	app.Press("id:ready")
	app.WaitUntil(5*time.Second, func() bool { stepPeer(t, guest, true); return g.scr == screenFight })
	app.KeyDown("d")
	held := false
	app.WaitUntil(20*time.Second, func() bool {
		stepPeer(t, guest, false)
		if m := g.match(); m != nil && tapping(m) != held {
			held = !held
			if held {
				app.KeyDown("k")
			} else {
				app.KeyUp("k")
			}
		}
		return g.scr == screenResult
	})
	app.KeyUp("d")
	if held {
		app.KeyUp("k")
	}
	if got := app.Find("id:result").Text; got != "You win" {
		t.Fatalf("result %q, want You win", got)
	}
	app.Press("id:rematch")
	app.WaitFor("text:Waiting for the opponent…", 5*time.Second)
	app.WaitUntil(5*time.Second, func() bool { stepPeer(t, guest, true); return g.scr == screenFight })
	if g.online.Sim.Round != 1 || guest.State() != StatePlaying {
		t.Fatalf("the rematch did not start a new match on both sides: round %d, guest %v", g.online.Sim.Round, guest.State())
	}
}

func TestLobbyJoinsARoomByItsCode(t *testing.T) {
	url := startRelay(t)
	host := dial(t, url, "HSTAB", Rules)
	app, g := startGame(t, Launch{Server: url})
	app.Type("id:code", "hstab")
	app.Press("id:join")
	app.WaitFor("text:Room HSTAB", 5*time.Second)
	app.WaitUntil(5*time.Second, func() bool { stepPeer(t, host, false); return host.Opponent() != 0 && g.online.Opponent() != 0 })
	app.WaitFor("text:/^Player \\d+ joined$/", 5*time.Second)
	app.Press("id:leave")
	app.WaitFor("id:title-menu", 5*time.Second)
}

func TestLobbyJoinsTheInviteLinksRoomOnStart(t *testing.T) {
	url := startRelay(t)
	host := dial(t, url, "LNKSB", Rules)
	app, g := startGame(t, Launch{Server: defaultServer}.withLink("https://play.example.com/?room=LNKSB&server="+url))
	app.WaitFor("text:Room LNKSB", 5*time.Second)
	app.WaitUntil(5*time.Second, func() bool { stepPeer(t, host, false); return host.Opponent() == g.online.LocalID() })
}

func TestLobbyReportsAFullRoom(t *testing.T) {
	url := startRelay(t)
	dial(t, url, "FULLR", Rules)
	dial(t, url, "FULLR", Rules)
	app, _ := startGame(t, Launch{Server: url, Room: "FULLR"})
	app.WaitFor("text:/^Could not join room FULLR: .*session full/", 5*time.Second)
}
