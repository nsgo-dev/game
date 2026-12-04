package gameui

import (
	"runtime"
	"strings"

	"github.com/nsgo-dev/game/pkg/text"
	"github.com/nsgo-dev/nsgo/core"
)

// CreditsText holds the user-visible strings of CreditsScreen and AboutPanel, so a game can localize them.
// Partial structs inherit unset fields from DefaultCreditsText. To change locale, build the screen again with the new text.
type CreditsText struct {
	Version  string
	Build    string
	Platform string
	OS       string
	Team     string
	Assets   string
	Notices  string
	// NoNotices replaces the notices when core.ThirdPartyNotices() is empty, as it is in development builds.
	NoNotices   string
	Development string
	Credits     string
	Back        string
}

// DefaultCreditsText returns the English strings used by CreditsScreen and AboutPanel.
func DefaultCreditsText() CreditsText {
	return CreditsText{
		Version:     "Version",
		Build:       "Build",
		Platform:    "Platform",
		OS:          "OS",
		Team:        "Team",
		Assets:      "Assets",
		Notices:     "Third-party notices",
		NoNotices:   "Third-party notices are unavailable in development builds.",
		Development: "Development",
		Credits:     "Credits",
		Back:        "Back",
	}
}

func resolveCreditsText(in CreditsText) CreditsText {
	def := DefaultCreditsText()
	for _, f := range []struct {
		dst *string
		def string
	}{
		{&in.Version, def.Version}, {&in.Build, def.Build}, {&in.Platform, def.Platform}, {&in.OS, def.OS},
		{&in.Team, def.Team}, {&in.Assets, def.Assets}, {&in.Notices, def.Notices}, {&in.NoNotices, def.NoNotices},
		{&in.Development, def.Development}, {&in.Credits, def.Credits}, {&in.Back, def.Back},
	} {
		if *f.dst == "" {
			*f.dst = f.def
		}
	}
	return in
}

// withAppDefaults fills an empty title, version and build from core.App().
func withAppDefaults(c Credits) Credits {
	app := core.App()
	if c.Title == "" {
		c.Title = app.Name
	}
	if c.Version == "" {
		c.Version = app.Version
	}
	if c.Build == "" {
		c.Build = app.Build
	}
	return c
}

// creditsLine is a wrapping label that takes the width of its column, so long lines never clip on narrow screens.
func creditsLine(s string, size core.Points) *Label {
	return &Label{Text: s, Font: core.Font{Size: size}, Wrap: text.WrapWordSmart, Align: AlignStretch, TextAlign: core.TextAlignStart}
}

// CreditsScreenConfig configures a CreditsScreen. Credits entries are shown in stable name order,
// followed by the game's team and the notices collected by nsgo build.
type CreditsScreenConfig struct {
	// Credits supplies the title, version, team and asset entries. An empty title, version or build falls back to core.App().
	Credits Credits
	// Notices is the third-party notice text, normally core.ThirdPartyNotices().
	Notices string
	// Text localizes the screen's strings.
	Text  CreditsText
	Theme *Theme
	// OnBack runs when Back is activated or NavBack is handled.
	OnBack func()
}

// CreditsScreen displays attribution and bundled third-party license notices in a focusable,
// scrollable view that fills the bounds it is laid out in. Long notices are split into lines that
// wrap to the screen's width, so a single label never grows without bound.
type CreditsScreen struct {
	root    *Root
	nav     *SpatialNavigator
	onBack  func()
	back    *Button
	content *Scroll
}

// NewCreditsScreen constructs a CreditsScreen ready for layout and input.
func NewCreditsScreen(cfg CreditsScreenConfig) *CreditsScreen {
	txt := resolveCreditsText(cfg.Text)
	credits := withAppDefaults(cfg.Credits)
	entries := credits.Sorted()
	children := []Widget{
		creditsLine(credits.Title, 22),
		creditsLine(txt.Version+" "+credits.Version+buildSuffix(credits.Build), 0),
	}
	if len(credits.Team) > 0 {
		children = append(children, creditsLine(txt.Team, 16))
		for _, person := range credits.Team {
			line := person.Name
			if person.Role != "" {
				line += " — " + person.Role
			}
			children = append(children, creditsLine(line, 0))
		}
	}
	if len(entries) > 0 {
		children = append(children, creditsLine(txt.Assets, 16))
		for _, entry := range entries {
			line := entry.Name
			if entry.Author != "" {
				line += " — " + entry.Author
			}
			if entry.License != "" {
				line += " (" + entry.License + ")"
			}
			children = append(children, creditsLine(line, 0))
		}
	}
	notices := strings.TrimSpace(cfg.Notices)
	children = append(children, creditsLine(txt.Notices, 16))
	if notices == "" {
		notices = txt.NoNotices
	}
	for _, line := range strings.Split(notices, "\n") {
		if strings.TrimSpace(line) == "" {
			line = " "
		}
		children = append(children, creditsLine(line, 0))
	}
	body := &VBox{Children: children, Spacing: 4, Padding: core.Edges{Top: 8, Right: 12, Bottom: 8, Left: 12}, Align: AlignStretch}
	s := &CreditsScreen{onBack: cfg.OnBack}
	s.content = &Scroll{Child: body, Vertical: true, Inertia: true, Flex: 1, Align: AlignStretch, Padding: core.Edges{Top: 4, Right: 4, Bottom: 4, Left: 4}}
	s.back = &Button{Text: txt.Back, Width: 120, Height: 36, Align: AlignStart, OnClick: s.Back}
	rootChild := &VBox{Children: []Widget{s.content, s.back}, Spacing: 8, Padding: core.Edges{Top: 12, Right: 12, Bottom: 12, Left: 12}, Align: AlignStretch}
	s.root = NewRoot(rootChild)
	s.root.Theme = cfg.Theme
	s.nav = NewSpatialNavigator(s.root)
	s.nav.OnBack = s.Back
	return s
}

func buildSuffix(build string) string {
	if build == "" {
		return ""
	}
	return " (" + build + ")"
}

// Root returns the underlying gameui root.
func (s *CreditsScreen) Root() *Root { return s.root }

// Content returns the scroll container used for notices and attributions.
func (s *CreditsScreen) Content() *Scroll { return s.content }

// BackButton returns the screen's Back button.
func (s *CreditsScreen) BackButton() *Button { return s.back }

// Back activates the screen's Back action.
func (s *CreditsScreen) Back() {
	if s.onBack != nil {
		s.onBack()
	}
}

// Layout lays out the screen inside bounds.
func (s *CreditsScreen) Layout(bounds core.Bounds) { s.root.Layout(bounds) }

// Draw renders the screen inside bounds.
func (s *CreditsScreen) Draw(d *core.Drawing, bounds core.Bounds) { s.root.Draw(d, bounds) }

// OnPointerMove forwards pointer movement.
func (s *CreditsScreen) OnPointerMove(p core.Point) bool { return s.root.OnPointerMove(p) }

// OnPointerDown forwards pointer presses.
func (s *CreditsScreen) OnPointerDown(p core.Point) bool { return s.root.OnPointerDown(p) }

// OnPointerUp forwards pointer releases.
func (s *CreditsScreen) OnPointerUp(p core.Point) bool { return s.root.OnPointerUp(p) }

// OnPress forwards completed press events.
func (s *CreditsScreen) OnPress(ev core.PressEvent) bool { return s.root.OnPress(ev) }

// OnKeyDown forwards keyboard navigation.
func (s *CreditsScreen) OnKeyDown(ev core.KeyEvent) bool { return s.root.OnKeyDown(ev) }

// HandleAction forwards logical navigation actions.
func (s *CreditsScreen) HandleAction(action NavAction) bool { return s.nav.HandleAction(action) }

// OnTouch forwards touch input.
func (s *CreditsScreen) OnTouch(ev core.TouchEvent) bool { return s.root.OnTouch(ev) }

// AboutPanelConfig configures an AboutPanel.
type AboutPanelConfig struct {
	// Credits supplies the title, version and build. Empty values fall back to core.App().
	Credits Credits
	// Platform is the user-facing platform name. It defaults to runtime.GOOS.
	Platform string
	// OS is the operating system and version, such as one built from core.Env.OSVersion(). The row is hidden when empty.
	OS        string
	OnCredits func()
	// OnBack runs when Back is activated or NavBack is handled.
	OnBack func()
	// Text localizes the panel's strings.
	Text  CreditsText
	Theme *Theme
}

// AboutPanel displays app identity and build information and links to Credits.
type AboutPanel struct {
	root    *Root
	nav     *SpatialNavigator
	onBack  func()
	credits *Button
	back    *Button
	lines   []*Label
}

// NewAboutPanel constructs an AboutPanel. Platform and OS are supplied by the host because
// projects often expose a user-facing platform name instead of a raw runtime enum.
func NewAboutPanel(cfg AboutPanelConfig) *AboutPanel {
	txt := resolveCreditsText(cfg.Text)
	credits := withAppDefaults(cfg.Credits)
	platform := cfg.Platform
	if platform == "" {
		platform = runtime.GOOS
	}
	build := credits.Build
	if build == "" {
		build = txt.Development
	}
	a := &AboutPanel{onBack: cfg.OnBack}
	a.lines = []*Label{
		creditsLine(credits.Title, 22),
		creditsLine(txt.Version+" "+credits.Version, 0),
		creditsLine(txt.Build+" "+build, 0),
		creditsLine(txt.Platform+" "+platform, 0),
	}
	if cfg.OS != "" {
		a.lines = append(a.lines, creditsLine(txt.OS+" "+cfg.OS, 0))
	}
	children := make([]Widget, 0, len(a.lines)+2)
	for _, l := range a.lines {
		children = append(children, l)
	}
	a.credits = &Button{Text: txt.Credits, Width: 140, Height: 36, Align: AlignStart, OnClick: cfg.OnCredits}
	a.back = &Button{Text: txt.Back, Width: 120, Height: 36, Align: AlignStart, OnClick: a.Back}
	children = append(children, a.credits, a.back)
	a.root = NewRoot(&VBox{Children: children, Spacing: 8, Padding: core.Edges{Top: 16, Right: 16, Bottom: 16, Left: 16}, Align: AlignStretch})
	a.root.Theme = cfg.Theme
	a.nav = NewSpatialNavigator(a.root)
	a.nav.OnBack = a.Back
	return a
}

// Root returns the underlying gameui root.
func (a *AboutPanel) Root() *Root { return a.root }

// CreditsButton returns the button linking to the credits screen.
func (a *AboutPanel) CreditsButton() *Button { return a.credits }

// BackButton returns the panel's Back button.
func (a *AboutPanel) BackButton() *Button { return a.back }

// Lines returns the panel's information rows: title, version, build, platform and, when set, OS.
func (a *AboutPanel) Lines() []string {
	out := make([]string, len(a.lines))
	for i, l := range a.lines {
		out[i] = l.Text
	}
	return out
}

// Back activates the panel's Back action.
func (a *AboutPanel) Back() {
	if a.onBack != nil {
		a.onBack()
	}
}

// Layout lays out the panel inside bounds.
func (a *AboutPanel) Layout(bounds core.Bounds) { a.root.Layout(bounds) }

// Draw renders the panel inside bounds.
func (a *AboutPanel) Draw(d *core.Drawing, bounds core.Bounds) { a.root.Draw(d, bounds) }

// OnPointerMove forwards pointer movement.
func (a *AboutPanel) OnPointerMove(p core.Point) bool { return a.root.OnPointerMove(p) }

// OnPointerDown forwards pointer presses.
func (a *AboutPanel) OnPointerDown(p core.Point) bool { return a.root.OnPointerDown(p) }

// OnPointerUp forwards pointer releases.
func (a *AboutPanel) OnPointerUp(p core.Point) bool { return a.root.OnPointerUp(p) }

// OnPress forwards completed press events.
func (a *AboutPanel) OnPress(ev core.PressEvent) bool { return a.root.OnPress(ev) }

// OnKeyDown forwards keyboard navigation.
func (a *AboutPanel) OnKeyDown(ev core.KeyEvent) bool { return a.root.OnKeyDown(ev) }

// HandleAction forwards logical navigation actions.
func (a *AboutPanel) HandleAction(action NavAction) bool { return a.nav.HandleAction(action) }

// OnTouch forwards touch input.
func (a *AboutPanel) OnTouch(ev core.TouchEvent) bool { return a.root.OnTouch(ev) }
