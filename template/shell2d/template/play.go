package main

import (
	"math"
	"time"

	"github.com/nsgo-dev/game"
	"github.com/nsgo-dev/game/pkg/l10n"
	"github.com/nsgo-dev/game/pkg/placeholder"
	"github.com/nsgo-dev/game/pkg/screen"
	"github.com/nsgo-dev/game/pkg/sound"
	"github.com/nsgo-dev/nsgo/audio"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/gamepad"
	"github.com/nsgo-dev/nsgo/ui"
)

// captionSteps is how long a sound's caption stays on screen, in steps.
const captionSteps = 2 * stepRate

// musicFade is how long the music takes to fade in or out.
const musicFade = 300 * time.Millisecond

// cues are the sounds of the run's events, from the placeholder pack, with the caption that tells a player who cannot hear them what they were.
var cues = map[event]struct{ sound, caption string }{
	eventStar:  {"coin", "caption.star"},
	eventCrash: {"hit", "caption.crash"},
}

// play is the game's page: a run on a fixed-step game.Loop, drawn on a canvas under a native HUD.
//
// The page lives as long as its route is in the stack. A page pushed over it, such as Settings, leaves it mounted, so it pauses its loop and the mixer itself while it is covered and resumes when it is on top again; leaving it with Back disposes its scope, which stops the loop, and keeps a run in progress in the save slot for Home's Continue.
type play struct {
	s        *shell
	cx       *core.Scope
	run      *run
	loop     *game.Loop
	viewport screen.Viewport
	painter  *painter

	music   *sound.Music
	effects map[event]*sound.Effect

	// target is where a tap or click asked the ship to go, while steering is set.
	target   float64
	steering bool
	// shake is the screen shake left after a crash, in steps.
	shake int
	// canvasSize is the canvas's size at its last draw, which maps presses into the arena.
	canvasSize core.Size

	frame   *core.Signal[uint64]
	score   *core.Signal[int]
	over    *core.Signal[bool]
	caption *core.Signal[string]
	// captionLeft is how many steps the caption has left.
	captionLeft int
}

// playPage builds the play page: a new run, or the run kept in the save slot when resume is set.
func (s *shell) playPage(cx *core.Scope, resume bool, depth func() int) base.NavPage {
	viewport, _ := Project.Viewport()
	p := &play{
		s:        s,
		cx:       cx,
		viewport: viewport,
		painter:  newPainter(),
		effects:  map[event]*sound.Effect{},
		frame:    core.NewSignal(cx, uint64(0)),
		score:    core.NewSignal(cx, 0),
		over:     core.NewSignal(cx, false),
		caption:  core.NewSignal(cx, ""),
	}
	if resume {
		var r run
		if err := s.store.Load(runSlot, &r); err == nil {
			r.resume(gameTuning)
			p.run = &r
		}
	}
	if p.run == nil {
		_ = s.store.Delete(runSlot)
		s.hasRun.Set(false)
		p.run = newRun(gameTuning, s.newSeed())
	}
	p.score.Set(p.run.Score)
	p.loadSounds()

	s.actions.WatchKeys(cx)
	s.actions.WatchGamepads(cx)
	s.actions.Reset()
	p.loop = &game.Loop{
		Rate:   stepRate,
		Update: p.update,
		Draw:   func(float64) { p.frame.Update(func(n uint64) uint64 { return n + 1 }) },
		// The mixer pauses with the loop, so the music stops under a page pushed over the game; input held across the pause does not act when it resumes.
		OnPause: func(paused bool) {
			s.mixer.SetPaused(paused)
			if !paused {
				s.actions.Reset()
			}
		},
		OnLeave: func(bool) { p.keep() },
	}
	p.loop.Run(cx)
	p.startMusic()

	// The game runs only while its page is on top of the stack, and takes the controller from focus navigation while a run is on.
	var release func()
	cx.Effect(func() {
		covered := depth() < s.nav.Depth()
		over := p.over.Get()
		cx.Untrack(func() {
			p.loop.SetPaused(covered)
			switch {
			case !covered && !over && release == nil:
				release = gamepad.CaptureInput(cx)
			case (covered || over) && release != nil:
				release()
				release = nil
			}
		})
	})
	cx.Cleanup(func() {
		p.keep()
		p.music.Stop(musicFade)
	})
	if s.onPlay != nil {
		s.onPlay(p)
	}

	settings := ui.Button{TestID: "game-settings", Variant: ui.ButtonGhost, TextFunc: s.tf("game.settings"), OnPress: func() { s.push(pageSettings) }}
	return s.navPage(cx, "game.title", "game", []core.Node{settings}, core.View{
		Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1)},
		Children: []core.Node{
			p.hud(),
			core.Canvas{
				TestID:    "game-canvas",
				LabelFunc: s.tf("game.arena"),
				Style:     core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1)},
				OnPress:   p.press,
				Draw:      p.draw,
			},
			p.result(),
		},
	})
}

// loadSounds loads the cues' sounds and the music from the placeholder pack. A sound that fails to load stays silent; the game plays on without it.
func (p *play) loadSounds() {
	p.music = p.s.mixer.Music(musicGroup)
	p.music.Loop = true
	for ev, c := range cues {
		src, err := placeholder.Sound(c.sound)
		if err != nil {
			continue
		}
		audio.LoadSound(p.cx, src, func(snd *audio.Sound, err error) {
			if err == nil {
				p.effects[ev] = p.s.mixer.Effect(snd, sfxGroup, 2)
			}
		})
	}
}

func (p *play) startMusic() {
	if track, err := placeholder.Sound("music_loop"); err == nil {
		p.music.Play(track, musicFade)
	}
}

// keep writes a run in progress to the save slot, for Home's Continue. A finished run is not kept.
func (p *play) keep() {
	if p.run.Over {
		return
	}
	if err := p.s.store.Save(runSlot, p.run); err != nil {
		p.s.saveFailed.Set(true)
		return
	}
	p.s.hasRun.Set(true)
}

// update runs one fixed step: the controls, then the run, then its sounds and captions.
func (p *play) update(dt time.Duration) {
	a := p.s.actions
	a.Step()
	if p.captionLeft > 0 {
		if p.captionLeft--; p.captionLeft == 0 {
			p.caption.Set("")
		}
	}
	if p.shake > 0 {
		p.shake--
	}
	if p.run.Over {
		return
	}
	if a.JustPressed(actionBack) {
		p.s.nav.Pop(1)
		return
	}
	if a.JustPressed(actionSettings) {
		p.s.push(pageSettings)
		return
	}
	steer := 0.0
	if a.Pressed(actionLeft) {
		steer--
	}
	if a.Pressed(actionRight) {
		steer++
	}
	if steer == 0 {
		steer = a.Axis(axisMove)
	}
	if steer != 0 {
		p.steering = false
	} else if p.steering {
		// A tap steers the ship to where it landed at full speed, slowing over the last step so it stops there.
		gap := p.target - p.run.ShipX
		if math.Abs(gap) < 0.5 {
			p.steering = false
		} else {
			steer = gap / (gameTuning.Ship.Speed * dt.Seconds())
		}
	}
	for _, ev := range p.run.step(dt, steer) {
		p.play(ev)
	}
	p.score.Set(p.run.Score)
	if p.run.Over {
		p.finish()
	}
}

// play sounds ev, shows its caption when captions are on, and shakes the screen on a crash unless motion is reduced.
func (p *play) play(ev event) {
	c := cues[ev]
	if fx := p.effects[ev]; fx != nil {
		fx.Play(audio.Voice{Volume: 0.8})
	}
	if p.s.assist.CaptionsEnabled() {
		p.caption.Set(p.s.t(c.caption))
		p.captionLeft = captionSteps
	}
	if ev == eventCrash && !p.s.assist.ReduceMotion() {
		p.shake = stepRate / 3
	}
}

// finish ends the run: it counts in the stats and is no longer kept for Continue.
func (p *play) finish() {
	p.s.recordRun(p.run)
	_ = p.s.store.Delete(runSlot)
	p.s.hasRun.Set(false)
	p.over.Set(true)
}

// again starts a new run on the same page.
func (p *play) again() {
	p.run = newRun(gameTuning, p.s.newSeed())
	p.steering = false
	p.score.Set(0)
	p.s.actions.Reset()
	p.over.Set(false)
}

// press steers the ship toward a tap or click on the arena; keys reach the game through the input map.
func (p *play) press(ev core.PressEvent) {
	if ev.Keyboard || p.run.Over {
		return
	}
	if pt, ok := p.viewport.ViewToGame(p.canvasSize, ev.Position); ok {
		p.target = float64(pt.X)
		p.steering = true
	}
}

// hud is the score and the run's time above the arena, and the caption of the last sound when captions are on.
func (p *play) hud() core.Node {
	colors := ui.ColorsOf(p.cx)
	s := p.s
	return core.View{
		Style: core.Style{Padding: core.Symmetric(8, 16), Gap: 4},
		Children: []core.Node{
			core.View{Style: core.Style{Direction: core.Row, JustifyContent: core.JustifySpaceBetween}, Children: []core.Node{
				core.Text{TestID: "score", ContentFunc: func() string { return s.t("game.score", l10n.Param("score", p.score.Get())) }, Style: core.Style{FontSize: 18, FontWeight: ui.Semibold}, StyleFunc: ui.Colored(colors.Text)},
				core.Text{TestID: "time", ContentFunc: func() string {
					_ = p.frame.Get()
					return s.t("game.time", l10n.Param("time", formatPlayTime(p.run.elapsed(stepRate))))
				}, Style: core.Style{FontSize: 18}, StyleFunc: ui.Colored(colors.Muted)},
			}},
			core.Show{When: func() bool { return p.caption.Get() != "" }, Then: func(*core.Scope) core.Node {
				return core.Text{TestID: "caption", ContentFunc: p.caption.Get, Style: core.Style{FontSize: 14}, StyleFunc: ui.Colored(colors.Text)}
			}},
		},
	}
}

// result is the card over the arena when a run ends: the score and time, Play again and Home.
func (p *play) result() core.Node {
	s := p.s
	return core.Show{When: p.over.Get, Then: func(cx *core.Scope) core.Node {
		colors := ui.ColorsOf(cx)
		return core.View{
			TestID: "result",
			Style: core.Style{
				Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0),
				AlignItems: core.AlignCenter, JustifyContent: core.JustifyCenter, Padding: core.All(24),
				Background: core.RGBA(0x000000, 0.55),
			},
			Children: []core.Node{core.View{
				Style:     core.Style{Width: core.Pct(100), MaxWidth: core.Pt(320), Padding: core.All(20), Gap: 12, CornerRadius: 16},
				StyleFunc: ui.Filled(colors.Surface),
				Children: []core.Node{
					core.Text{ContentFunc: s.tf("game.over.title"), Role: core.RoleHeader, Style: core.Style{FontSize: 22, FontWeight: ui.Semibold}, StyleFunc: ui.Colored(colors.Text)},
					core.Text{TestID: "result-detail", ContentFunc: func() string {
						return s.t("game.over.detail", l10n.Param("score", p.run.Score), l10n.Param("time", formatPlayTime(p.run.elapsed(stepRate))))
					}, Style: core.Style{FontSize: 15}, StyleFunc: ui.Colored(colors.Muted)},
					ui.Button{TestID: "again", TextFunc: s.tf("game.again"), AutoFocus: true, OnPress: p.again},
					ui.Button{TestID: "result-home", TextFunc: s.tf("game.home"), Variant: ui.ButtonSecondary, OnPress: func() { s.nav.Pop(1) }},
				},
			}},
		}
	}}
}

// draw draws the arena scaled to fit the canvas, shaken after a crash.
func (p *play) draw(d *core.Drawing, size core.Size) {
	_ = p.frame.Get()
	p.canvasSize = size
	contrast := p.s.assist.HighContrast()
	still := p.s.assist.ReduceMotion()
	p.viewport.Draw(d, size, func(d *core.Drawing, vsize core.Size) {
		if p.shake > 0 {
			off := float32(p.shake%4) - 1.5
			d.Translate(off*2, -off)
		}
		p.painter.draw(d, p.run, vsize, contrast, still)
	})
}
