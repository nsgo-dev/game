package gameui_test

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/game/pkg/gameui"
	"github.com/nsgo-dev/nsgo/core"
)

const themedScreenYAML = `version: 2
name: pause
theme: themes/forest.theme.yaml
designWidth: 640
designHeight: 360
nodes:
  - id: panel
    type: vbox
    anchor: center
    width: 200
    children:
      - id: title
        type: label
        textKey: pause.title
        variation: title
      - id: resume
        type: button
        textKey: pause.resume
        states:
          armed:
            default: idle
            values:
              idle: {}
              armed:
                resume: {variation: danger_button}
      - id: quit
        type: button
        textKey: pause.quit
        variation: danger_button
`

// forestTheme is a theme with a style per widget type and two variations, as resource.Theme.Apply builds one from a theme file.
func forestTheme() *gameui.Theme {
	th := gameui.DefaultTheme()
	normal := &gameui.StyleBox{Kind: gameui.StyleBoxFlat, Fill: core.RGB(0x2b3a2e)}
	danger := &gameui.StyleBox{Kind: gameui.StyleBoxFlat, Fill: core.RGB(0x7a1f1f)}
	th.Styles = map[string]gameui.WidgetStyle{
		gameui.StyleTypeButton: {Normal: gameui.StateStyle{Box: normal, TextColor: core.RGB(0xe8f0e0)}},
		gameui.StyleTypeLabel:  {Normal: gameui.StateStyle{TextColor: core.RGB(0xe8f0e0)}},
		"danger_button":        {Base: gameui.StyleTypeButton, Normal: gameui.StateStyle{Box: danger}},
		"title":                {Base: gameui.StyleTypeLabel, Font: core.Font{Size: 20}},
	}
	return &th
}

func TestScreenThemeAndVariationRoundTrip(t *testing.T) {
	doc, err := gameui.ParseScreen([]byte(themedScreenYAML))
	if err != nil {
		t.Fatalf("ParseScreen: %v", err)
	}
	if doc.Theme != "themes/forest.theme.yaml" {
		t.Fatalf("Theme = %q", doc.Theme)
	}
	quit := doc.Nodes[0].Children[2]
	if quit.Variation != "danger_button" {
		t.Fatalf("quit variation = %q", quit.Variation)
	}
	first, err := gameui.EncodeScreen(doc)
	if err != nil {
		t.Fatalf("EncodeScreen: %v", err)
	}
	for _, want := range []string{"theme: themes/forest.theme.yaml\n", "variation: danger_button\n", "variation: title\n"} {
		if !strings.Contains(string(first), want) {
			t.Fatalf("encoded screen lacks %q:\n%s", want, first)
		}
	}
	again, err := gameui.ParseScreen(first)
	if err != nil {
		t.Fatalf("ParseScreen(encoded): %v", err)
	}
	second, err := gameui.EncodeScreen(again)
	if err != nil {
		t.Fatalf("EncodeScreen(again): %v", err)
	}
	if string(first) != string(second) {
		t.Fatalf("round trip changed the file:\n%s\n---\n%s", first, second)
	}
}

func TestScreenVariationRefused(t *testing.T) {
	const head = "version: 1\ndesignWidth: 640\ndesignHeight: 360\n"
	cases := map[string]struct {
		yaml string
		want string
	}{
		"variation on a box": {
			yaml: head + "nodes:\n  - id: row\n    type: hbox\n    variation: wide\n",
			want: `does not support variation`,
		},
		"blank variation": {
			yaml: head + "nodes:\n  - id: ok\n    type: button\n    variation: ' danger'\n",
			want: `invalid variation`,
		},
		"theme outside the project": {
			yaml: head + "theme: ../themes/forest.theme.yaml\nnodes:\n  - id: ok\n    type: button\n",
			want: `invalid theme path`,
		},
		"state variation on a box": {
			yaml: head + "nodes:\n  - id: row\n    type: hbox\n    states:\n      mode:\n        default: a\n        values:\n          a: {}\n          b:\n            row: {variation: wide}\n",
			want: `does not support variation`,
		},
		"unknown field": {
			yaml: head + "nodes:\n  - id: ok\n    type: button\n    themeStyle: danger\n",
			want: `themeStyle`,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := gameui.ParseScreen([]byte(tc.yaml))
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("ParseScreen error = %v, want it to mention %q", err, tc.want)
			}
		})
	}
}

func TestResolveScreenVariationOverride(t *testing.T) {
	fsys := fstest.MapFS{
		"screens/parts/menu_button.screen.yaml": {Data: []byte("version: 1\ndesignWidth: 200\ndesignHeight: 40\nnodes:\n  - id: button\n    type: button\n    textKey: menu.item\n  - id: hint\n    type: sprite_row\n")},
	}
	host := func(target string) string {
		return "version: 2\ndesignWidth: 640\ndesignHeight: 360\nnodes:\n  - id: quit\n    screen: screens/parts/menu_button.screen.yaml\n    overrides:\n      " + target + ": {variation: danger_button}\n"
	}
	doc, err := gameui.ParseScreen([]byte(host("button")))
	if err != nil {
		t.Fatalf("ParseScreen: %v", err)
	}
	resolved, err := gameui.ResolveScreen(doc, fsys)
	if err != nil {
		t.Fatalf("ResolveScreen: %v", err)
	}
	built, err := gameui.BuildScreen(resolved, gameui.ScreenBuildOptions{Theme: forestTheme()})
	if err != nil {
		t.Fatalf("BuildScreen: %v", err)
	}
	if got := built.Nodes["quit/button"].(*gameui.Button).Variation; got != "danger_button" {
		t.Fatalf("instanced button variation = %q, want danger_button", got)
	}

	doc, err = gameui.ParseScreen([]byte(host("hint")))
	if err != nil {
		t.Fatalf("ParseScreen: %v", err)
	}
	if _, err := gameui.ResolveScreen(doc, fsys); err == nil || !strings.Contains(err.Error(), "does not support variation") {
		t.Fatalf("ResolveScreen error = %v, want a variation on a sprite_row refused", err)
	}
}

func TestBuildScreenLoadsTheme(t *testing.T) {
	doc, err := gameui.ParseScreen([]byte(themedScreenYAML))
	if err != nil {
		t.Fatalf("ParseScreen: %v", err)
	}
	var loaded []string
	built, err := gameui.BuildScreen(doc, gameui.ScreenBuildOptions{
		Themes: func(path string) (*gameui.Theme, error) {
			loaded = append(loaded, path)
			return forestTheme(), nil
		},
	})
	if err != nil {
		t.Fatalf("BuildScreen: %v", err)
	}
	if !slices.Equal(loaded, []string{"themes/forest.theme.yaml"}) {
		t.Fatalf("Themes called with %q", loaded)
	}
	if _, ok := built.Root.Theme.Styles["danger_button"]; !ok {
		t.Fatalf("Root.Theme lacks the loaded theme's styles: %v", built.Root.Theme.Styles)
	}
	if got := built.Nodes["title"].(*gameui.Label).Variation; got != "title" {
		t.Fatalf("title variation = %q", got)
	}
	resume := built.Nodes["resume"].(*gameui.Button)
	if resume.Variation != "" {
		t.Fatalf("resume variation = %q before its state changes", resume.Variation)
	}
	if err := built.SetState("resume", "armed", "armed"); err != nil {
		t.Fatalf("SetState: %v", err)
	}
	if resume.Variation != "danger_button" {
		t.Fatalf("resume variation = %q in state armed, want danger_button", resume.Variation)
	}
	if err := built.SetState("resume", "armed", "idle"); err != nil {
		t.Fatalf("SetState: %v", err)
	}
	if resume.Variation != "" {
		t.Fatalf("resume variation = %q back in state idle, want none", resume.Variation)
	}

	// Without a loader, the screen draws with ScreenBuildOptions.Theme.
	base := gameui.DefaultTheme()
	base.Accent = core.RGB(0x123456)
	built, err = gameui.BuildScreen(doc, gameui.ScreenBuildOptions{Theme: &base})
	if err != nil {
		t.Fatalf("BuildScreen without Themes: %v", err)
	}
	if built.Root.Theme.Accent != base.Accent || len(built.Root.Theme.Styles) != 0 {
		t.Fatalf("Root.Theme = %+v, want ScreenBuildOptions.Theme", built.Root.Theme)
	}

	errMissing := errors.New("no such theme")
	_, err = gameui.BuildScreen(doc, gameui.ScreenBuildOptions{Themes: func(string) (*gameui.Theme, error) { return nil, errMissing }})
	if !errors.Is(err, errMissing) || !strings.Contains(err.Error(), "themes/forest.theme.yaml") {
		t.Fatalf("BuildScreen error = %v, want the loader's error naming the theme path", err)
	}
}

func TestCheckScreenVariations(t *testing.T) {
	const raw = `version: 1
theme: themes/forest.theme.yaml
designWidth: 640
designHeight: 360
nodes:
  - id: panel
    type: vbox
    anchor: center
    width: 240
    background: "#10141c"
    children:
      - id: caption
        type: label
        textKey: pause.title
        variation: danger_button
      - id: missing
        type: button
        textKey: pause.quit
        variation: huge_button
      - id: typed
        type: button
        textKey: pause.quit
        variation: button
      - id: fine
        type: button
        textKey: pause.quit
        variation: danger_button
        states:
          mode:
            default: a
            values:
              a: {}
              b:
                fine: {variation: ghost_button}
`
	doc, err := gameui.ParseScreen([]byte(raw))
	if err != nil {
		t.Fatalf("ParseScreen: %v", err)
	}
	if issues := variationIssues(gameui.CheckScreen(doc, gameui.ScreenCheckOptions{})); len(issues) != 0 {
		t.Fatalf("CheckScreen without a theme reported variations: %v", issues)
	}
	issues := variationIssues(gameui.CheckScreen(doc, gameui.ScreenCheckOptions{Theme: forestTheme()}))
	want := map[string]string{
		"caption": `variation "danger_button" extends button, not label`,
		"missing": `the theme defines no variation "huge_button"`,
		"typed":   `variation "button" is a widget type`,
		"fine":    `the theme defines no variation "ghost_button"`,
	}
	if len(issues) != len(want) {
		t.Fatalf("got %d variation issues, want %d: %v", len(issues), len(want), issues)
	}
	for _, is := range issues {
		if !strings.Contains(is.Message, want[is.NodeID]) {
			t.Errorf("node %q: message %q, want it to contain %q", is.NodeID, is.Message, want[is.NodeID])
		}
		if last := is.NodePath[len(is.NodePath)-1]; last != "variation" {
			t.Errorf("node %q: path %v, want it to end at variation", is.NodeID, is.NodePath)
		}
	}
	for _, is := range issues {
		if is.NodeID == "fine" && (is.State != "fine.mode=b" || !slices.Contains(is.NodePath, "states")) {
			t.Errorf("state override issue = %+v, want it in state fine.mode=b at the override", is)
		}
	}
}

func variationIssues(issues []gameui.ScreenIssue) []gameui.ScreenIssue {
	var out []gameui.ScreenIssue
	for _, is := range issues {
		if is.Code == gameui.IssueUnknownVariation {
			out = append(out, is)
		}
	}
	return out
}

func TestCheckScreenContrastPerState(t *testing.T) {
	const raw = `version: 1
designWidth: 640
designHeight: 360
nodes:
  - id: panel
    type: vbox
    anchor: center
    width: 240
    background: "#10141c"
    children:
      - id: plain
        type: button
        textKey: pause.resume
      - id: ghost
        type: button
        textKey: pause.quit
        variation: ghost_button
      - id: title
        type: label
        textKey: pause.title
        variation: faint_title
`
	doc, err := gameui.ParseScreen([]byte(raw))
	if err != nil {
		t.Fatalf("ParseScreen: %v", err)
	}
	th := gameui.DefaultTheme()
	th.Styles = map[string]gameui.WidgetStyle{
		gameui.StyleTypeButton: {
			Normal: gameui.StateStyle{Box: &gameui.StyleBox{Kind: gameui.StyleBoxFlat, Fill: core.RGB(0x2b3a2e)}, TextColor: core.RGB(0xf0f0f0)},
		},
		// A light hover box under the button's light text: readable at rest, not under the pointer.
		"ghost_button": {Base: gameui.StyleTypeButton, Hover: gameui.StateStyle{Box: &gameui.StyleBox{Kind: gameui.StyleBoxFlat, Fill: core.RGB(0xe0e0e0)}}},
		"faint_title":  {Base: gameui.StyleTypeLabel, Normal: gameui.StateStyle{TextColor: core.RGB(0x222831)}},
	}
	var contrast []gameui.ScreenIssue
	for _, is := range gameui.CheckScreen(doc, gameui.ScreenCheckOptions{Theme: &th}) {
		if is.Code == gameui.IssueLowContrast {
			contrast = append(contrast, is)
		}
	}
	byNode := make(map[string]gameui.ScreenIssue)
	for _, is := range contrast {
		byNode[is.NodeID] = is
	}
	if len(contrast) != 2 {
		t.Fatalf("got %d contrast issues, want ghost and title: %v", len(contrast), contrast)
	}
	if is := byNode["ghost"]; !strings.Contains(is.Message, "against hover fill") || is.NodePath[len(is.NodePath)-1] != "variation" {
		t.Errorf("ghost issue = %+v, want its hover look at its variation", is)
	}
	if is := byNode["title"]; !strings.Contains(is.Message, "against fill") || is.NodePath[len(is.NodePath)-1] != "variation" {
		t.Errorf("title issue = %+v, want its normal look at its variation", is)
	}
}
