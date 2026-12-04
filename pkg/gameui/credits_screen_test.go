package gameui_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gameui"
	"github.com/nsgo-dev/nsgo/core"
)

// creditsTexts returns the text of every label in the credits screen's scroll body, in order.
func creditsTexts(t *testing.T, s *gameui.CreditsScreen) []string {
	t.Helper()
	body, ok := s.Content().ChildWidgets()[0].(*gameui.VBox)
	if !ok {
		t.Fatalf("credits body is %T, want *gameui.VBox", s.Content().ChildWidgets()[0])
	}
	var out []string
	for _, c := range body.Children {
		if l, ok := c.(*gameui.Label); ok {
			out = append(out, l.Text)
		}
	}
	return out
}

func TestCreditsScreenSortsEntriesAndShowsEmptyNotices(t *testing.T) {
	s := gameui.NewCreditsScreen(gameui.CreditsScreenConfig{
		Credits: gameui.Credits{Title: "Demo", Version: "1.2", Entries: []gameui.CreditEntry{{Name: "zeta"}, {Name: "alpha", Author: "Ann", License: "MIT"}}},
	})
	texts := creditsTexts(t, s)
	alpha, zeta := slices.Index(texts, "alpha — Ann (MIT)"), slices.Index(texts, "zeta")
	if alpha < 0 || zeta < 0 || alpha > zeta {
		t.Fatalf("entries not shown in name order: %q", texts)
	}
	if !slices.Contains(texts, gameui.DefaultCreditsText().NoNotices) {
		t.Fatalf("empty notices should show the placeholder line, got %q", texts)
	}
}

func TestCreditsScreenFallsBackToAppMetadata(t *testing.T) {
	app := core.App()
	s := gameui.NewCreditsScreen(gameui.CreditsScreenConfig{})
	texts := creditsTexts(t, s)
	if texts[0] != app.Name {
		t.Fatalf("title = %q, want core.App().Name %q", texts[0], app.Name)
	}
	if !strings.HasPrefix(texts[1], "Version "+app.Version) {
		t.Fatalf("version line = %q, want core.App().Version %q", texts[1], app.Version)
	}
}

func TestCreditsScreenNavigationReachesEndOfLongNotices(t *testing.T) {
	var notices strings.Builder
	for range 200 {
		notices.WriteString("Copyright (c) 2009 The Go Authors. All rights reserved. Redistribution and use in source and binary forms, with or without modification, are permitted.\n")
	}
	back := false
	s := gameui.NewCreditsScreen(gameui.CreditsScreenConfig{
		Credits: gameui.Credits{Title: "Demo", Version: "1.2"},
		Notices: notices.String(),
		OnBack:  func() { back = true },
	})
	s.Layout(core.Bounds{Size: core.Size{Width: 360, Height: 640}})
	sc := s.Content()
	if sc.MaxScrollY() <= 0 {
		t.Fatalf("long notices should be scrollable, got max scroll %v", sc.MaxScrollY())
	}
	if !s.Root().SetFocus(sc) {
		t.Fatal("the notice scroll should be focusable")
	}
	for i := 0; i < 10000 && sc.ScrollOffsetY() < sc.MaxScrollY(); i++ {
		if !s.HandleAction(gameui.NavDown) {
			t.Fatalf("NavDown stopped at offset %v of %v", sc.ScrollOffsetY(), sc.MaxScrollY())
		}
	}
	if sc.ScrollOffsetY() != sc.MaxScrollY() {
		t.Fatalf("NavDown never reached the end: offset %v of %v", sc.ScrollOffsetY(), sc.MaxScrollY())
	}
	if !s.HandleAction(gameui.NavDown) || s.Root().Focused() != s.BackButton() {
		t.Fatalf("NavDown past the end should focus Back, focused %T", s.Root().Focused())
	}
	if !s.HandleAction(gameui.NavBack) || !back {
		t.Fatal("NavBack should run OnBack")
	}
}

func TestCreditsScreenWrapsLongLinesOnNarrowScreens(t *testing.T) {
	long := strings.Repeat("https://example.com/a/very/long/module/path ", 4)
	s := gameui.NewCreditsScreen(gameui.CreditsScreenConfig{
		Credits: gameui.Credits{Title: "Demo", Version: "1.2"},
		Notices: long,
	})
	const width = 320
	s.Layout(core.Bounds{Size: core.Size{Width: width, Height: 480}})
	body := s.Content().ChildWidgets()[0].(*gameui.VBox)
	for _, c := range body.Children {
		l := c.(*gameui.Label)
		if r := l.Bounds().Origin.X + l.Bounds().Size.Width; r > width {
			t.Fatalf("label %q ends at x=%v, past the %v-wide screen", l.Text, r, width)
		}
	}
	last := body.Children[len(body.Children)-1].(*gameui.Label)
	if last.Text != strings.TrimSpace(long) {
		t.Fatalf("last line = %q", last.Text)
	}
	if h := last.Bounds().Size.Height; h < 2*body.Children[1].Bounds().Size.Height {
		t.Fatalf("long notice line height %v: expected it to wrap onto several lines", h)
	}
}

func TestAboutPanelButtonsInvokeCallbacks(t *testing.T) {
	var credits, back bool
	a := gameui.NewAboutPanel(gameui.AboutPanelConfig{
		Credits:   gameui.Credits{Title: "Demo", Version: "1.2", Build: "42"},
		Platform:  "web",
		OS:        "browser",
		OnCredits: func() { credits = true },
		OnBack:    func() { back = true },
	})
	a.CreditsButton().OnClick()
	if !credits {
		t.Fatal("Credits callback was not invoked")
	}
	a.Layout(core.Bounds{Size: core.Size{Width: 800, Height: 600}})
	if !a.HandleAction(gameui.NavBack) || !back {
		t.Fatal("NavBack should run OnBack")
	}
	want := []string{"Demo", "Version 1.2", "Build 42", "Platform web", "OS browser"}
	if got := a.Lines(); !slices.Equal(got, want) {
		t.Fatalf("Lines() = %q, want %q", got, want)
	}
}

func TestAboutPanelShowsAppMetadataAndLocalizedText(t *testing.T) {
	app := core.App()
	a := gameui.NewAboutPanel(gameui.AboutPanelConfig{Platform: "web", Text: gameui.CreditsText{Version: "バージョン", Back: "戻る"}})
	lines := a.Lines()
	if len(lines) != 4 {
		t.Fatalf("Lines() = %q: the OS row should be hidden when OS is empty", lines)
	}
	if lines[0] != app.Name || lines[1] != "バージョン "+app.Version {
		t.Fatalf("Lines() = %q, want core.App() name %q and version %q", lines, app.Name, app.Version)
	}
	if a.BackButton().Text != "戻る" || a.CreditsButton().Text != "Credits" {
		t.Fatalf("buttons = %q, %q: partial text should keep defaults for unset fields", a.BackButton().Text, a.CreditsButton().Text)
	}
}

func TestSettingsMenuOptionalAboutButton(t *testing.T) {
	called := false
	m := gameui.NewSettingsMenu(gameui.SettingsMenuConfig{OnAbout: func() { called = true }})
	if m.AboutButton() == nil {
		t.Fatal("expected optional About button")
	}
	m.AboutButton().OnClick()
	if !called {
		t.Fatal("About callback was not invoked")
	}
	if gameui.NewSettingsMenu(gameui.SettingsMenuConfig{}).AboutButton() != nil {
		t.Fatal("About button should be absent without OnAbout")
	}
}

func TestSettingsMenuAboutButtonReachableByNavigation(t *testing.T) {
	m := gameui.NewSettingsMenu(gameui.SettingsMenuConfig{OnAbout: func() {}})
	m.Layout(core.Bounds{Size: core.Size{Width: 1280, Height: 720}})
	_, _, reset, back := m.FooterButtons()
	if !m.Root().SetFocus(reset) {
		t.Fatal("could not focus Reset")
	}
	m.HandleAction(gameui.NavRight)
	if m.Root().Focused() != m.AboutButton() {
		t.Fatalf("NavRight from Reset focused %v, want About", m.Root().Focused())
	}
	m.HandleAction(gameui.NavRight)
	if m.Root().Focused() != back {
		t.Fatalf("NavRight from About focused %v, want Back", m.Root().Focused())
	}
	m.HandleAction(gameui.NavLeft)
	if m.Root().Focused() != m.AboutButton() {
		t.Fatalf("NavLeft from Back focused %v, want About", m.Root().Focused())
	}
}

func TestSettingsMenuAboutButtonFollowsText(t *testing.T) {
	m := gameui.NewSettingsMenu(gameui.SettingsMenuConfig{OnAbout: func() {}, Text: gameui.SettingsText{About: "关于"}})
	if got := m.AboutButton().Text; got != "关于" {
		t.Fatalf("About label = %q, want 关于", got)
	}
	m.SetText(gameui.SettingsText{About: "情報"})
	if got := m.AboutButton().Text; got != "情報" {
		t.Fatalf("About label after SetText = %q, want 情報", got)
	}
	m.SetText(gameui.SettingsText{})
	if got := m.AboutButton().Text; got != "About" {
		t.Fatalf("About label with default text = %q, want About", got)
	}
}
