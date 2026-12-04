package main

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/nsgo-dev/game"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/ui"
)

// firstFrameBackground is the color behind the game's first frame, which nsgo.yaml's launch screen matches so a cold start does not flash a different color.
const firstFrameBackground = 0x0f172a

// The colors of the room screens.
const (
	colorText  = 0xe2e8f0
	colorMuted = 0x94a3b8
	colorAlert = 0xf87171
)

// Root is the game's root NSGo component: the lobby, then the room the player is in. It joins the room an invite link names on start, as the page's address on the web, otherwise the room -room names, and otherwise the room of the session it saved for the same server, as after a reload or a restart. Replace the room screen with the game's play screen, which draws each player from the View the server sends.
func Root(cx *core.Scope) core.Node {
	return roomScreen(cx, launch.withLink(cx.AppURL()))
}

// roomClient is the state of the room screens. Its fields are only touched on the UI goroutine.
type roomClient struct {
	cx      *core.Scope
	launch  Launch
	session *Session
	// frame changes on every step, so the screens read the session again.
	frame   *core.Signal[uint64]
	joined  *core.Signal[bool]
	status  *core.Signal[string]
	code    *core.Signal[string]
	pending bool

	// openMu guards the hand-over of a session opened off the UI goroutine, so one that arrives after the screens are gone is detached.
	openMu   sync.Mutex
	opened   *Session
	disposed bool
}

func roomScreen(cx *core.Scope, l Launch) core.Node {
	desktop.SetTitle(cx, Project.Title())
	c := &roomClient{
		cx:     cx,
		launch: l,
		frame:  core.NewSignal(cx, uint64(0)),
		joined: core.NewSignal(cx, false),
		status: core.NewSignal(cx, ""),
		code:   core.NewSignal(cx, ""),
	}
	room := l.Room
	if saved, ok := LoadResume(cx.Storage()); room == "" && ok && saved.Server == l.Server {
		room = saved.Room
	}
	if room != "" {
		c.open(room)
	}
	(&game.Loop{Rate: Coop.TickRate, Update: func(time.Duration) { c.step() }}).Run(cx)
	cx.Cleanup(c.dispose)
	return core.View{
		Style: core.Style{FlexGrow: 1, Background: core.RGB(firstFrameBackground), AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Gap: 16, Padding: core.All(24)},
		Children: []core.Node{
			core.Show{When: c.joined.Get, Then: c.room, Else: c.lobby},
			core.Show{
				When: func() bool { return c.status.Get() != "" },
				Then: func(*core.Scope) core.Node {
					return core.Text{TestID: "status", ContentFunc: c.status.Get, Style: core.Style{Color: core.RGB(colorAlert)}}
				},
			},
		},
	}
}

// lobby creates a room or joins one by its code.
func (c *roomClient) lobby(*core.Scope) core.Node {
	return core.View{
		Style: core.Style{AlignItems: core.AlignCenter, Gap: 12},
		Children: []core.Node{
			core.Text{Content: fmt.Sprintf("Co-op for up to %d players", Coop.MaxPlayers), Style: core.Style{Color: core.RGB(colorText), FontSize: 20}},
			ui.Button{TestID: "create", Text: "Create room", Disabled: c.busy, OnPress: func() { c.open("") }},
			core.View{
				Style: core.Style{Direction: core.Row, Gap: 8},
				Children: []core.Node{
					core.Input{
						TestID:         "code",
						Label:          "Room code",
						Placeholder:    "Room code",
						Value:          c.code.Get,
						OnChange:       func(s string) { c.code.Set(strings.ToUpper(strings.TrimSpace(s))) },
						OnSubmit:       func(string) { c.join() },
						MaxLength:      maxCodeLen,
						AutoCapitalize: core.AutoCapitalizeCharacters,
						NoAutoCorrect:  true,
						Style:          core.Style{Width: core.Pt(140)},
					},
					ui.Button{TestID: "join", Text: "Join", Disabled: func() bool { return c.busy() || c.code.Get() == "" }, OnPress: c.join},
				},
			},
		},
	}
}

// room shows the room's code, its invite link and every player as this player's view has them.
func (c *roomClient) room(*core.Scope) core.Node {
	rows := []core.Node{
		core.Text{TestID: "room-code", ContentFunc: func() string { _ = c.frame.Get(); return "Room " + c.client().Code() }, Style: core.Style{Color: core.RGB(colorText), FontSize: 24}},
	}
	if invite := c.invite(); invite != "" {
		rows = append(rows, core.Text{TestID: "invite", ContentFunc: func() string {
			_ = c.frame.Get()
			link, err := InviteLink(invite, c.client().Code())
			if err != nil {
				return ""
			}
			return link
		}, Style: core.Style{Color: core.RGB(colorMuted)}})
	}
	for i := range Coop.MaxPlayers {
		rows = append(rows, core.Text{TestID: fmt.Sprintf("player-%d", i), ContentFunc: func() string { _ = c.frame.Get(); return c.playerLine(i) }, Style: core.Style{Color: core.RGB(colorText)}})
	}
	rows = append(rows, ui.Button{TestID: "leave", Text: "Leave", Variant: ui.ButtonSecondary, OnPress: c.leave})
	return core.View{Style: core.Style{AlignItems: core.AlignCenter, Gap: 8}, Children: rows}
}

// playerLine describes seat i of the room: empty, or a player and how they are.
func (c *roomClient) playerLine(i int) string {
	v, ok := c.client().View()
	if !ok || i >= len(v.Players) {
		return "—"
	}
	p := v.Players[i]
	name := fmt.Sprintf("Player %d", p.ID)
	if p.ID == v.You {
		name += " (you)"
	}
	switch {
	case !p.Connected:
		return name + ": reconnecting"
	case p.Downed && p.ReviveProgress > 0:
		return fmt.Sprintf("%s: downed, reviving %d/%d", name, p.ReviveProgress, Coop.ReviveTicks)
	case p.Downed:
		return fmt.Sprintf("%s: downed, respawning %d/%d", name, p.RespawnProgress, Coop.RespawnTicks)
	}
	return name + ": standing"
}

// invite is the base of the room's invite link: the page's address on the web, with no room in it yet, or "" where the game was not opened from a web link.
func (c *roomClient) invite() string {
	link := c.cx.AppURL()
	if !strings.HasPrefix(link, "http://") && !strings.HasPrefix(link, "https://") {
		return ""
	}
	return link
}

// client returns the session's room client, or an empty one between leaving the room and the lobby showing.
func (c *roomClient) client() *SessionClient {
	if c.session == nil {
		return noClient
	}
	return c.session.Client()
}

// noClient is a client with no room, seat or view.
var noClient = &SessionClient{}

// busy reports whether a connection is being opened.
func (c *roomClient) busy() bool { _ = c.frame.Get(); return c.pending }

func (c *roomClient) join() {
	if code := c.code.Get(); code != "" && !c.pending {
		c.open(code)
	}
}

// open connects to the server off the UI goroutine and joins the room with code, or opens one when code is empty.
func (c *roomClient) open(code string) {
	c.pending = true
	c.status.Set("Connecting…")
	c.frame.Update(func(n uint64) uint64 { return n + 1 })
	// core.Storage may only be used on the UI goroutine, so the saved session is read here and OpenSession, which connects on the goroutine below, gets it rather than reading store itself.
	store := c.cx.Storage()
	saved, _ := LoadResume(store)
	server := c.launch.Server
	go func() {
		s, err := OpenSession(server, code, saved, store)
		if s != nil && !c.hand(s) {
			s.Detach()
			return
		}
		c.cx.Post(func() {
			c.pending = false
			c.frame.Update(func(n uint64) uint64 { return n + 1 })
			if err != nil {
				c.status.Set("Could not reach the server: " + err.Error())
				return
			}
			c.session = c.take()
		})
	}()
}

// hand passes a session opened off the UI goroutine to it, and reports false when the screens are gone and the session must be detached instead.
func (c *roomClient) hand(s *Session) bool {
	c.openMu.Lock()
	defer c.openMu.Unlock()
	if c.disposed {
		return false
	}
	c.opened = s
	return true
}

// take returns the session hand passed, on the UI goroutine.
func (c *roomClient) take() *Session {
	c.openMu.Lock()
	defer c.openMu.Unlock()
	s := c.opened
	c.opened = nil
	return s
}

// dispose detaches the sessions of screens that are gone, the current one and one still being handed over, without leaving their rooms: closing the game or reloading the page keeps the player's seat for the grace period, and only Leave frees it.
func (c *roomClient) dispose() {
	c.openMu.Lock()
	c.disposed = true
	if c.opened != nil {
		c.opened.Detach()
		c.opened = nil
	}
	c.openMu.Unlock()
	if c.session != nil {
		c.session.Detach()
	}
}

// step steps the session once a tick and moves the screens between the lobby and the room.
func (c *roomClient) step() {
	if c.session == nil {
		return
	}
	err := c.session.Step()
	c.frame.Update(func(n uint64) uint64 { return n + 1 })
	if refused := c.client().Refused(); refused != nil {
		c.status.Set("Could not join: " + refused.Error())
		c.drop()
		return
	}
	if err != nil {
		c.status.Set("Lost the connection: " + err.Error())
		c.drop()
		return
	}
	_, seated := c.client().Seated()
	switch {
	case c.session.Reconnecting():
		c.status.Set("Reconnecting…")
	case seated:
		c.status.Set("")
	}
	c.joined.Set(seated || c.joined.Get() && c.session.Reconnecting())
}

// leave leaves the room for good and goes back to the lobby.
func (c *roomClient) leave() {
	c.status.Set("")
	c.drop()
}

func (c *roomClient) drop() {
	if c.session != nil {
		_ = c.session.Close()
		c.session = nil
	}
	c.joined.Set(false)
}
