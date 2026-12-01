package assets

import (
	"fmt"
	"math"
	"time"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"
)

const (
	// DefaultLoadingShowDelay is how long the default loading view waits before
	// appearing, so fast loads complete without flashing a loading screen.
	DefaultLoadingShowDelay = 300 * time.Millisecond
	// DefaultLoadingMinDisplay is the minimum time the default loading view
	// stays visible once shown before invoking OnReady.
	DefaultLoadingMinDisplay = 300 * time.Millisecond
	// DefaultLoadingStallAfter is how long without progress before the default
	// loading view displays the "Still loading…" message.
	DefaultLoadingStallAfter = 5 * time.Second
)

// LoadingText holds every user-visible string shown by the default
// LoadingScreen / LoadingView so games can localize it. Any empty field
// inherits its English default from DefaultLoadingText.
type LoadingText struct {
	// Title is shown above the progress bar or error message (default "Loading").
	// LoadingScreenProps.Title overrides Title when set.
	Title string
	// StillLoading is shown below the progress indicator when loading makes no
	// progress past StallAfter (default "Still loading…").
	StillLoading string
	// ErrorOffline is shown when loading fails due to a network or offline error.
	ErrorOffline string
	// ErrorNotFound is shown when a required asset file cannot be found.
	ErrorNotFound string
	// ErrorOther is shown for any other load error.
	ErrorOther string
	// Retry is the label of the retry button shown on failure (default "Retry").
	Retry string
	// Details is the label of the button that reveals technical error details
	// (default "Details").
	Details string
	// HideDetails is the label of the details button while details are open
	// (default "Hide details").
	HideDetails string
}

// DefaultLoadingText returns the default English copy used by LoadingScreen and
// LoadingView when LoadingText fields are empty.
func DefaultLoadingText() LoadingText {
	return LoadingText{
		Title:         "Loading",
		StillLoading:  "Still loading…",
		ErrorOffline:  "No internet connection. Check your connection and try again.",
		ErrorNotFound: "Some game files could not be found.",
		ErrorOther:    "Could not finish loading.",
		Retry:         "Retry",
		Details:       "Details",
		HideDetails:   "Hide details",
	}
}

func resolveLoadingText(t LoadingText, title string) LoadingText {
	d := DefaultLoadingText()
	if title != "" {
		t.Title = title
	} else if t.Title == "" {
		t.Title = d.Title
	}
	if t.StillLoading == "" {
		t.StillLoading = d.StillLoading
	}
	if t.ErrorOffline == "" {
		t.ErrorOffline = d.ErrorOffline
	}
	if t.ErrorNotFound == "" {
		t.ErrorNotFound = d.ErrorNotFound
	}
	if t.ErrorOther == "" {
		t.ErrorOther = d.ErrorOther
	}
	if t.Retry == "" {
		t.Retry = d.Retry
	}
	if t.Details == "" {
		t.Details = d.Details
	}
	if t.HideDetails == "" {
		t.HideDetails = d.HideDetails
	}
	return t
}

func resolveLoadingDuration(d, fallback time.Duration) time.Duration {
	if d < 0 {
		return 0
	}
	if d == 0 {
		return fallback
	}
	return d
}

// LoadingScreenProps configures LoadingScreen and LoadingView.
type LoadingScreenProps struct {
	// Manager holds the asset group to load.
	Manager *Manager
	// Group is the name of the asset group to load on mount.
	Group string
	// Title is shown above the progress bar in the default view; overrides
	// Text.Title when non-empty.
	Title string
	// Text localizes every user-visible string in the default view. Empty fields
	// inherit from DefaultLoadingText.
	Text LoadingText
	// ShowDelay delays showing the default view so fast loads do not flash.
	// Zero uses DefaultLoadingShowDelay; a negative value shows immediately.
	ShowDelay time.Duration
	// MinDisplay keeps the default view on screen at least this long once shown
	// before calling OnReady. Zero uses DefaultLoadingMinDisplay; a negative
	// value disables the minimum display time.
	MinDisplay time.Duration
	// StallAfter is how long without progress before the default view shows
	// Text.StillLoading. Zero uses DefaultLoadingStallAfter; a negative value
	// disables the stall message.
	StallAfter time.Duration
	// OnReady runs on the engine goroutine once the group finishes loading
	// without error.
	OnReady func()
	// OnError runs on the engine goroutine if loading the group fails.
	OnError func(error)
	// Render replaces the default loading view when non-nil. It re-renders
	// reactively as the group's progress or error changes.
	Render func(progress float64, err error) core.Node
	// Style merges onto the default outer container view.
	Style core.Style
	// TestID sets the default outer container's TestID.
	TestID string
}

// LoadingScreen is a core.Node component that starts loading a named asset
// group on mount, shows reactive loading progress, and calls OnReady or OnError
// once loading finishes. Set View to replace the default progress UI.
type LoadingScreen struct {
	Manager    *Manager
	Group      string
	Title      string
	Text       LoadingText
	ShowDelay  time.Duration
	MinDisplay time.Duration
	StallAfter time.Duration
	OnReady    func()
	OnError    func(error)
	// View replaces the default loading view when non-nil, re-rendering
	// reactively as progress or error changes.
	View   func(progress float64, err error) core.Node
	Style  core.Style
	TestID string
}

// Render implements core.Node.
func (s LoadingScreen) Render(cx *core.Scope) core.Node {
	return LoadingView(cx, LoadingScreenProps{
		Manager:    s.Manager,
		Group:      s.Group,
		Title:      s.Title,
		Text:       s.Text,
		ShowDelay:  s.ShowDelay,
		MinDisplay: s.MinDisplay,
		StallAfter: s.StallAfter,
		OnReady:    s.OnReady,
		OnError:    s.OnError,
		Render:     s.View,
		Style:      s.Style,
		TestID:     s.TestID,
	})
}

// LoadingView mounts a loading screen for props.Group on cx. It starts loading
// the named group on mount, displays reactive progress (0%..100% with a
// progress bar, or props.Render when set), and invokes props.OnReady or
// props.OnError once loading finishes while cx is still mounted.
//
// In the default view, the UI waits ShowDelay before appearing so fast loads do
// not flash, stays visible at least MinDisplay once shown, displays
// Text.StillLoading after StallAfter without progress, and on failure shows a
// localized player message with Retry and Details buttons. Retry calls
// Group.Load again while keeping items that already loaded.
//
// OnReady fires at most once per mount; OnError fires on each failed attempt so
// Retry can recover and still invoke OnReady once the group succeeds.
func LoadingView(cx *core.Scope, props LoadingScreenProps) core.Node {
	if props.Manager == nil {
		return core.View{TestID: props.TestID, Style: props.Style}
	}
	g := props.Manager.Group(props.Group)

	showDelay := resolveLoadingDuration(props.ShowDelay, DefaultLoadingShowDelay)
	minDisplay := resolveLoadingDuration(props.MinDisplay, DefaultLoadingMinDisplay)
	stallAfter := resolveLoadingDuration(props.StallAfter, DefaultLoadingStallAfter)

	var (
		mounted       = true
		notifiedReady = false
		inRender      = true
		shownAt       time.Time
		stopShow      func() bool
		stopMin       func() bool
		stopStall     func() bool
	)
	stopTimer := func(fn *func() bool) {
		if *fn != nil {
			(*fn)()
			*fn = nil
		}
	}
	cx.Cleanup(func() {
		mounted = false
		stopTimer(&stopShow)
		stopTimer(&stopMin)
		stopTimer(&stopStall)
	})
	defer func() { inRender = false }()

	visible := core.NewSignal(cx, showDelay == 0)
	if showDelay == 0 {
		shownAt = cx.Now()
	}
	stalled := core.NewSignal(cx, false)
	detailsOpen := core.NewSignal(cx, false)

	reveal := func() {
		if !visible.GetUntracked() {
			shownAt = cx.Now()
			visible.Set(true)
		}
	}

	armStall := func() {
		stopTimer(&stopStall)
		stalled.Set(false)
		if !mounted || stallAfter <= 0 || props.Render != nil {
			return
		}
		if !visible.GetUntracked() || !g.Loading() || g.Err() != nil {
			return
		}
		cx.Run(func() {
			stopStall = cx.AfterFunc(stallAfter, func() {
				stopStall = nil
				if mounted && g.Loading() && g.Err() == nil {
					stalled.Set(true)
				}
			})
		})
	}

	fireReady := func() {
		if !mounted || notifiedReady {
			return
		}
		notifiedReady = true
		if props.OnReady != nil {
			props.OnReady()
		}
	}

	onLoadDone := func(err error) {
		deliver := func() {
			if !mounted {
				return
			}
			stopTimer(&stopShow)
			stopTimer(&stopStall)
			stalled.Set(false)
			if err != nil {
				if props.Render == nil {
					reveal()
				}
				if props.OnError != nil {
					props.OnError(err)
				}
				return
			}
			if notifiedReady {
				return
			}
			if props.Render == nil && visible.GetUntracked() && minDisplay > 0 {
				elapsed := cx.Now().Sub(shownAt)
				if elapsed < minDisplay {
					wait := minDisplay - elapsed
					cx.Run(func() {
						stopMin = cx.AfterFunc(wait, func() {
							stopMin = nil
							fireReady()
						})
					})
					return
				}
			}
			fireReady()
		}
		if inRender {
			cx.Post(deliver)
			return
		}
		deliver()
	}

	startLoad := func() {
		if !mounted {
			return
		}
		stopTimer(&stopMin)
		stopTimer(&stopStall)
		stalled.Set(false)
		detailsOpen.Set(false)
		g.Load(onLoadDone)
	}

	startLoad()

	if props.Render != nil {
		return core.Dynamic(func(_ *core.Scope) core.Node {
			return props.Render(g.Progress(), g.Err())
		})
	}

	if showDelay > 0 && g.Loading() {
		stopShow = cx.AfterFunc(showDelay, func() {
			stopShow = nil
			if !mounted || !g.Loading() || g.Err() != nil {
				return
			}
			reveal()
		})
	}

	var (
		watchActive  bool
		lastProgress float64
		lastBytes    int64
		lastLoaded   int
	)
	cx.Effect(func() {
		vis := visible.Get()
		loading := g.Loading()
		progress := g.Progress()
		bytesLoaded := g.BytesLoaded()
		loaded := g.Loaded()
		if !vis || !loading {
			watchActive = false
			stopTimer(&stopStall)
			stalled.Set(false)
			return
		}
		if !watchActive || progress > lastProgress || bytesLoaded > lastBytes || loaded > lastLoaded {
			watchActive = true
			lastProgress = progress
			lastBytes = bytesLoaded
			lastLoaded = loaded
			armStall()
		}
	})

	text := resolveLoadingText(props.Text, props.Title)
	containerStyle := core.Style{
		FlexGrow:       1,
		Width:          core.Pct(100),
		Height:         core.Pct(100),
		JustifyContent: core.JustifyCenter,
		AlignItems:     core.AlignCenter,
		Gap:            12,
		Padding:        core.All(24),
	}.Merge(props.Style)

	pal := loadingPalette(cx, containerStyle.Background)
	titleColor := pal.Text
	if props.Style.Color != 0 {
		titleColor = props.Style.Color
	}

	return core.Show{
		When: visible.Get,
		Then: func(*core.Scope) core.Node {
			return core.View{
				TestID: props.TestID,
				Style:  containerStyle,
				Children: []core.Node{
					core.Text{
						Content: text.Title,
						Style: core.Style{
							FontSize:   18,
							FontWeight: core.FontWeightSemibold,
							Color:      titleColor,
						},
					},
					core.Show{
						When: func() bool { return g.Err() == nil },
						Then: func(*core.Scope) core.Node {
							return core.View{
								Style: core.Style{
									AlignItems: core.AlignCenter,
									Gap:        8,
								},
								Children: []core.Node{
									ui.Progress{
										Value: func() float32 { return float32(g.Progress() * 100) },
										Label: text.Title,
										Style: core.Style{Width: core.Pt(240)},
									},
									core.Text{
										Role: core.RoleStatus,
										ContentFunc: func() string {
											pct := int(math.Round(g.Progress() * 100))
											return fmt.Sprintf("%d%%", min(max(pct, 0), 100))
										},
										Style: core.Style{
											FontSize: 14,
											Color:    pal.TextMuted,
										},
									},
									core.Show{
										When: stalled.Get,
										Then: func(*core.Scope) core.Node {
											return core.Text{
												TestID:  subTestID(props.TestID, "stall"),
												Role:    core.RoleStatus,
												Content: text.StillLoading,
												Style: core.Style{
													FontSize: 13,
													Color:    pal.TextMuted,
												},
											}
										},
									},
								},
							}
						},
						Else: func(*core.Scope) core.Node {
							return core.View{
								Style: core.Style{
									AlignItems: core.AlignCenter,
									Gap:        12,
									MaxWidth:   core.Pt(360),
								},
								Children: []core.Node{
									core.Text{
										TestID: subTestID(props.TestID, "error"),
										Role:   core.RoleAlert,
										ContentFunc: func() string {
											return playerErrorMessage(g.Err(), text)
										},
										Style: core.Style{
											FontSize:  15,
											Color:     titleColor,
											TextAlign: core.TextAlignCenter,
										},
									},
									core.View{
										Style: core.Style{
											Direction:      core.Row,
											JustifyContent: core.JustifyCenter,
											Gap:            10,
										},
										Children: []core.Node{
											ui.Button{
												TestID:  subTestID(props.TestID, "retry"),
												Text:    text.Retry,
												Variant: ui.ButtonPrimary,
												OnPress: startLoad,
											},
											ui.Button{
												TestID: subTestID(props.TestID, "details"),
												TextFunc: func() string {
													if detailsOpen.Get() {
														return text.HideDetails
													}
													return text.Details
												},
												Variant: ui.ButtonSecondary,
												OnPress: func() { detailsOpen.Set(!detailsOpen.Get()) },
											},
										},
									},
									core.Show{
										When: detailsOpen.Get,
										Then: func(*core.Scope) core.Node {
											return core.View{
												TestID: subTestID(props.TestID, "details-panel"),
												Style: core.Style{
													Background:   pal.Surface,
													BorderColor:  pal.Border,
													BorderWidth:  1,
													CornerRadius: 8,
													Padding:      core.All(12),
													MaxWidth:     core.Pt(360),
												},
												Children: []core.Node{
													core.Text{
														ContentFunc: func() string {
															if err := g.Err(); err != nil {
																return err.Error()
															}
															return ""
														},
														Style: core.Style{
															FontSize: 12,
															Color:    pal.TextMuted,
														},
													},
												},
											}
										},
									},
								},
							}
						},
					},
				},
			}
		},
	}
}

func playerErrorMessage(err error, text LoadingText) string {
	switch classifyLoadError(err) {
	case loadErrOffline:
		return text.ErrorOffline
	case loadErrNotFound:
		return text.ErrorNotFound
	default:
		return text.ErrorOther
	}
}

func subTestID(base, suffix string) string {
	if base == "" {
		return "loading-" + suffix
	}
	return base + "-" + suffix
}

func loadingPalette(cx *core.Scope, bg core.Color) core.Palette {
	theme := cx.Theme()
	if theme == nil {
		theme = core.DefaultTheme()
	}
	if bg != 0 && bg != core.Transparent && (bg&0xff) > 0 {
		r := float64((bg >> 24) & 0xff)
		g := float64((bg >> 16) & 0xff)
		b := float64((bg >> 8) & 0xff)
		if 0.2126*r+0.7152*g+0.0722*b < 128 {
			return theme.Dark
		}
		return theme.Light
	}
	if cx.Dark() {
		return theme.Dark
	}
	return theme.Light
}
