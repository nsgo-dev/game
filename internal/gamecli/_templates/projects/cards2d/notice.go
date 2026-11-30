package main

import (
	_ "embed"
	"fmt"
	"strings"

	"github.com/nsgo-dev/game/pkg/l10n"
	"github.com/nsgo-dev/game/pkg/save"
	"github.com/nsgo-dev/nsgo/core"
)

//go:embed strings/en.yaml
var noticeEnglish []byte

//go:embed strings/zh.yaml
var noticeChinese []byte

var noticeStrings = func() *l10n.Catalog {
	c := l10n.NewCatalog("en")
	for _, data := range [][]byte{noticeEnglish, noticeChinese} {
		if err := c.LoadYAML(data); err != nil {
			panic(err)
		}
	}
	return c
}()

// newerSaveNotice stays visible above the playable table for the whole unsaved session.
func newerSaveNotice(cx *core.Scope, diagnostics []save.LoadDiagnostic) core.Node {
	locale := l10n.TemplateLocale(cx.Env().Locale(), []string{"en", "zh"})
	text := func(key string, args ...l10n.Arg) string { return noticeStrings.T(locale, key, args...) }
	app := core.App()
	if app.Version == "" {
		app.Version = Project.AppVersion
	}
	if app.Build == "" {
		app.Build = app.Version
	}
	version := text("save.version", l10n.Param("version", app.Version), l10n.Param("build", app.Build))
	var details strings.Builder
	details.WriteString(version)
	for _, d := range diagnostics {
		fmt.Fprintf(&details, "\n%s: %s", d.Slot, d.Message)
	}
	payload := details.String()
	open := core.NewSignal(cx, false)
	return core.View{
		TestID: "save-notice",
		Style: core.Style{
			Background: panelColor,
			Padding:    core.Symmetric(10, 14),
			PaddingEnv: core.EnvEdges{Top: core.EnvSafeArea, Left: core.EnvSafeArea, Right: core.EnvSafeArea},
			Gap:        6,
		},
		Children: []core.Node{
			core.Text{TestID: "save-notice-title", Content: text("save.newer"), Style: core.Style{Color: textColor, FontSize: 16, FontWeight: core.FontWeightBold}},
			core.Text{TestID: "save-notice-message", Content: text("save.update"), Style: core.Style{Color: textColor, FontSize: 14}},
			core.View{Style: core.Style{AlignItems: core.AlignStart}, Children: []core.Node{
				buttonWith("save-details-toggle", text("save.details"), func() { open.Set(!open.Get()) }, func() string { return text("save.details") }),
			}},
			core.Show{
				When: open.Get,
				Then: func(*core.Scope) core.Node {
					return core.View{Style: core.Style{Gap: 6, AlignItems: core.AlignStart}, Children: []core.Node{
						core.Text{TestID: "save-diagnostics", Content: payload, Style: core.Style{Color: textColor, FontSize: 13}},
						button(text("save.copy"), func() { cx.SetClipboard(payload) }),
					}}
				},
			},
		},
	}
}
