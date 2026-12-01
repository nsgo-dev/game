package main

import (
	"errors"
	"fmt"
	"time"

	"github.com/nsgo-dev/game"
	"github.com/nsgo-dev/game/pkg/assets"
	"github.com/nsgo-dev/game/pkg/input"
	"github.com/nsgo-dev/game/pkg/l10n"
	"github.com/nsgo-dev/game/pkg/quality"
	"github.com/nsgo-dev/game/pkg/save"
	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
)

const (
	actionTap  = "tap"
	bestKey    = "best"
	bestPrefix = "tap2d"
	// firstFrameBackground is the color behind the arena, which nsgo.yaml's launch screen matches so a cold start does not flash a different color.
	firstFrameBackground = 0x111827
)

type bestScore struct {
	Best int `json:"best"`
}

type tapGame struct {
	run            *run
	actions        *input.Actions
	store          *save.Store
	quality        *quality.Selector
	score          *core.Signal[int]
	best           *core.Signal[int]
	frame          *core.Signal[uint64]
	canvasScale    *core.Signal[float32]
	canvasSampling *core.Signal[core.ImageSampling]
	saveNotice     *core.Signal[saveNotice]
}

func Root(cx *core.Scope) core.Node {
	desktop.SetTitle(cx, Project.Title())
	cx.RequestOrientation(core.OrientationPortrait)
	mgr := assets.NewManager(cx)
	mgr.Group("gameplay").AddCustom("difficulty", difficultyURI, func(data []byte) (any, error) {
		return parseDifficulty(data)
	}, nil)
	qcfg := quality.DefaultConfig()
	qcfg.Adapt.ResolutionSteps = &quality.ResolutionSteps{0.85, 0.65}
	qual, err := quality.NewSelector(qcfg, quality.DeviceFromEnv(cx.Env()))
	if err != nil {
		panic(err)
	}
	g := &tapGame{
		run:            newRun(defaultDifficulty()),
		actions:        input.NewActions(),
		store:          save.NewStorageStore(cx.Storage(), bestPrefix, save.WithVersion(1)),
		quality:        qual,
		score:          core.NewSignal(cx, 0),
		best:           core.NewSignal(cx, 0),
		frame:          core.NewSignal(cx, uint64(0)),
		canvasScale:    core.NewSignal(cx, qual.CanvasScale()),
		canvasSampling: core.NewSignal(cx, qual.CanvasSampling()),
		saveNotice:     core.NewSignal(cx, saveNotice{}),
	}
	qual.OnCanvasChange = func(scale float32, sampling core.ImageSampling) {
		g.canvasScale.Set(scale)
		g.canvasSampling.Set(sampling)
	}
	g.loadBest()
	Project.BindInput(g.actions)
	ready := core.NewSignal(cx, false)
	locale := l10n.TemplateLocale(cx.Env().Locale(), []string{"en", "zh"})
	loadingTitle := noticeStrings.T(locale, "loading.title")
	return core.View{Style: core.Style{FlexGrow: 1, Background: core.RGB(firstFrameBackground)}, Children: []core.Node{
		core.Show{
			When: ready.Get,
			Then: func(playScope *core.Scope) core.Node {
				g.actions.WatchKeys(playScope)
				g.actions.WatchGamepads(playScope)
				loop := &game.Loop{Rate: 60, Update: g.update, FrameTime: func(dt time.Duration) { g.quality.Observe(dt) }, Draw: func(float64) { g.frame.Update(func(n uint64) uint64 { return n + 1 }) }}
				loop.Run(playScope)
				return core.View{Style: core.Style{FlexGrow: 1}, Children: []core.Node{
					core.Show{
						When: func() bool { return g.saveNotice.Get().diagnostic.Code != "" },
						Then: g.saveNoticeView,
					},
					g.arenaView(),
				}}
			},
			Else: func(*core.Scope) core.Node {
				return assets.LoadingScreen{
					Manager: mgr,
					Group:   "gameplay",
					Title:   loadingTitle,
					TestID:  "loading-screen",
					Style:   core.Style{Background: core.RGB(firstFrameBackground)},
					OnReady: func() {
						if v, ok := mgr.Get("difficulty"); ok {
							if d, ok := v.(difficulty); ok {
								g.run = newRun(d)
							}
						}
						ready.Set(true)
					},
				}
			},
		},
	}}
}

func (g *tapGame) arenaView() core.Node {
	return core.View{Style: core.Style{FlexGrow: 1, FlexShrink: core.Shrink(1)}, Children: []core.Node{
		core.Canvas{TestID: "game-canvas", Label: "Tap arena", ResolutionScaleFunc: g.canvasScale.Get, SamplingFunc: g.canvasSampling.Get, Style: core.Style{Position: core.Absolute, Top: core.Pt(0), Right: core.Pt(0), Bottom: core.Pt(0), Left: core.Pt(0)}, OnPress: func(core.PressEvent) { g.tap() }, Draw: func(d *core.Drawing, size core.Size) { g.draw(d, size) }},
		hud(g.score, g.best, g.run, g.reset),
	}}
}

func hud(score, best *core.Signal[int], r *run, reset func()) core.Node {
	return core.View{PointerEvents: core.PointerEventsBoxNone, Style: core.Style{Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(0), Right: core.Pt(0), Direction: core.Row, JustifyContent: core.JustifySpaceBetween, Padding: core.All(16), PaddingEnv: core.EnvAll(core.EnvSafeArea)}, Children: []core.Node{
		core.View{PointerEvents: core.PointerEventsNone, Style: core.Style{Background: core.RGBA(0x1f2937, .9), CornerRadius: 10, Padding: core.Symmetric(8, 14)}, Children: []core.Node{
			core.Text{TestID: "score", ContentFunc: func() string { return fmt.Sprintf("Score: %d", score.Get()) }, Style: core.Style{Color: core.RGB(0xf9fafb), FontSize: 18, FontWeight: core.FontWeightBold}},
			core.Text{ContentFunc: func() string { return fmt.Sprintf("Best: %d", best.Get()) }, Style: core.Style{Color: core.RGB(0x9ca3af), FontSize: 12}},
		}},
		base.Button{OnPress: func(core.PressEvent) { reset() }, Label: "Retry", Style: core.Style{Background: core.RGBA(0x2563eb, .9), CornerRadius: 10, Padding: core.Symmetric(10, 16)}, Children: []core.Node{core.Text{Content: "Retry", Style: core.Style{Color: core.RGB(0xffffff), FontWeight: core.FontWeightBold}}}},
	}}
}

func (g *tapGame) loadBest() {
	var s bestScore
	err := g.store.LoadChecked(bestKey, &s, func() error {
		if s.Best < 0 {
			return fmt.Errorf("best score %d is below zero: %w", s.Best, save.ErrCorrupt)
		}
		return nil
	})
	if err == nil {
		g.best.Set(s.Best)
	} else if !errors.Is(err, save.ErrNotFound) {
		g.saveNotice.Set(bestNotice(err, true))
	}
}

func (g *tapGame) saveBest() {
	if g.store == nil || g.saveNotice.Get().blocked {
		return
	}
	g.saveNotice.Set(bestNotice(g.store.Save(bestKey, bestScore{Best: g.best.Get()}), false))
}

// tap scores a tap, or starts the next run once the current one is over, so a player on a keyboard or gamepad can retry without reaching for the Retry button.
func (g *tapGame) tap() {
	if g.run.GameOver {
		g.reset()
		return
	}
	if g.run.Tap() {
		g.score.Set(g.run.Score)
		if g.run.Score > g.best.Get() {
			g.best.Set(g.run.Score)
			g.saveBest()
		}
	}
}

func (g *tapGame) reset() { g.run.Reset(); g.score.Set(0) }

func (g *tapGame) update(dt time.Duration) {
	g.actions.Step()
	if g.actions.JustPressed(actionTap) {
		g.tap()
	}
	g.run.Step(dt)
	g.score.Set(g.run.Score)
}

func (g *tapGame) draw(d *core.Drawing, size core.Size) {
	_ = g.frame.Get()
	w, h := float32(size.Width), float32(size.Height)
	d.SetFillColor(core.RGB(0x111827)).FillRect(0, 0, w, h)
	lane := h * .68
	d.SetFillColor(core.RGB(0x374151)).FillRect(w*.08, lane, w*.84, 4)
	if g.run.GameOver {
		d.SetFillColor(core.RGBA(0xef4444, .9)).FillRect(w*.25, lane-8, w*.5, 16)
		return
	}
	d.SetFillColor(core.RGB(0x60a5fa)).FillRect(float32(g.run.PlayerX)*w, lane-18, 18, 18)
	for _, o := range g.run.Obstacles {
		d.SetFillColor(core.RGB(0xf59e0b)).FillRect(float32(o.X)*w, lane-26, float32(o.Width)*w, 26)
	}
}
