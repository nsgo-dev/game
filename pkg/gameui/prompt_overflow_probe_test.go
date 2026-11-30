package gameui_test

import (
	"testing"

	"github.com/nsgo-dev/game/pkg/gameui"
	"github.com/nsgo-dev/game/pkg/input"
	"github.com/nsgo-dev/nsgo/core"
)

func TestPromptOverflowProbe(t *testing.T) {
	doc := &gameui.ScreenDoc{Version: 1, DesignWidth: 640, DesignHeight: 360, Nodes: []gameui.ScreenNodeDoc{{ID: "hint", Type: gameui.NodePrompt, Width: 40, Action: "jump", Label: "hud.jump"}}}
	actions := input.NewActions()
	actions.Bind("jump", input.Key("space"))
	table := input.NewPromptTable()
	table.SetGlyphSet(&input.GlyphSet{Version: 1, Devices: map[string]map[string]input.Prompt{"keyboard": {"space": {Label: "[Space]"}}}})
	iconIssues := gameui.CheckScreen(doc, gameui.ScreenCheckOptions{Locales: map[string]map[string]string{"en": {"hud.jump": "Go"}}})
	for _, issue := range iconIssues {
		if issue.Code == gameui.IssueTextOverflow {
			t.Fatal("checker reported an icon prompt as overflowing")
		}
	}
	issues := gameui.CheckScreen(doc, gameui.ScreenCheckOptions{
		Locales:        map[string]map[string]string{"en": {"hud.jump": "Go"}},
		PromptFallback: func(string) string { return "[Space] " },
	})
	found := false
	for _, issue := range issues {
		if issue.Code == gameui.IssueTextOverflow {
			found = true
		}
	}
	if !found {
		t.Fatal("checker missed the runtime prompt fallback overflow")
	}
	built, err := gameui.BuildScreen(doc, gameui.ScreenBuildOptions{Actions: actions, Prompts: table, Text: func(string) string { return "Go" }})
	if err != nil {
		t.Fatal(err)
	}
	built.Root.Layout(core.Bounds{Size: core.Size{Width: 640, Height: 360}})
	if got := built.Widget("hint").(*gameui.HBox).Children[1].(*gameui.Label).Text; got != "[Space] Go" {
		t.Fatalf("runtime prompt text = %q", got)
	}
	hint := built.Widget("hint").(*gameui.HBox)
	label := hint.Children[1].(*gameui.Label)
	needed, _ := gameui.MeasureScreenText(label.Text, 14)
	if needed <= float32(hint.Bounds().Size.Width) {
		t.Fatalf("runtime text width %v fits prompt width %v", needed, hint.Bounds().Size.Width)
	}
}
