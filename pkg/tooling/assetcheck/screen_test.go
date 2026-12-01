package assetcheck_test

import (
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/game/pkg/tooling/assetcheck"
)

func TestCheckScreenReportsOverflowTouchMissingKeyAndContrast(t *testing.T) {
	hudScreen := `# yaml-language-server: $schema=https://nsgo.games/schemas/screen.v1.json
version: 1
name: hud
designWidth: 640
designHeight: 360
nodes:
  - id: floor_label
    type: label
    anchor: top_center
    sizeMode: fit_text
    height: 18
    textKey: hud.floor
    textColor: '#8a7d62'
    background: '#1c2230'
  - id: hint
    type: label
    anchor: bottom_center
    offset:
      "y": 70
    width: 160
    height: 22
    padding:
      left: 6
      right: 6
    textKey: hud.hint.lever
    textColor: '#ffffff'
    background: rgba(16,18,22,0.78)
  - id: only_en
    type: label
    anchor: top_left
    sizeMode: fit_text
    height: 16
    textKey: hud.only_en
  - id: attack
    type: touch_button
    anchor: bottom_right
    offset:
      x: 92
      "y": 20
    width: 36
    height: 36
    touchHitSize: 36
    deviceClasses:
      - phone
      - tablet
  - id: hearts
    type: sprite_row
    anchor: top_left
    width: 52
    height: 14
    sprite: art/missing_heart.png
    spriteCount: 3
  - id: boss_bar
    type: image_progress
    anchor: top_center
    width: 300
    height: 24
    under: art/ui/bar_back.png
    progress: art/missing_fill.png
    fill: clockwise
    startAngle: -90
`
	enTable := `version: 1
locale: en
strings:
  hud.floor: Floor 1
  hud.hint.lever: Jump at levers to pull
  hud.only_en: English only
`
	zhTable := `version: 1
locale: zh
strings:
  hud.floor: 第一层 · 地窖
  hud.hint.lever: 靠近拉杆时按下跳跃键即可拉动
`
	fsys := fstest.MapFS{
		"game.yaml":               {Data: []byte("version: 1\nname: Test\nid: dev.nsgo.test\nappVersion: 0.1.0\nwindow:\n  width: 640\n  height: 360\n")},
		"screens/hud.screen.yaml": {Data: []byte(hudScreen)},
		"locales/en.yaml":         {Data: []byte(enTable)},
		"locales/zh.yaml":         {Data: []byte(zhTable)},
		"art/ui/bar_back.png":     {Data: pngBytes(t, 16, 16)},
	}

	report, err := assetcheck.Check(fsys)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if report.Screens != 1 {
		t.Fatalf("Screens = %d, want 1", report.Screens)
	}

	var lines []string
	for _, p := range report.Problems {
		lines = append(lines, p.String())
	}
	joined := strings.Join(lines, "\n")

	wants := []struct {
		desc string
		sub  string
	}{
		{"chinese overflow with file, line, node and locale", `screens/hud.screen.yaml:20: node "hint" (locale "zh"): text for key "hud.hint.lever" overflows 160 pt box`},
		{"touch area under 44 pt with file, line and node", `screens/hud.screen.yaml:42: node "attack": touch area is 36 pt (minimum 44 pt`},
		{"missing key in zh with file, line and node", `screens/hud.screen.yaml:33: node "only_en" (locale "zh"): textKey "hud.only_en" is missing from locale "zh"`},
		{"low contrast with file, line and node", `screens/hud.screen.yaml:13: node "floor_label": text contrast`},
		{"missing sprite file", `screens/hud.screen.yaml:51: sprite "art/missing_heart.png": not found`},
		{"missing image_progress progress layer", `screens/hud.screen.yaml:59: progress "art/missing_fill.png": not found`},
	}
	for _, w := range wants {
		if !strings.Contains(joined, w.sub) {
			t.Errorf("missing %s (%q) in problems:\n%s", w.desc, w.sub, joined)
		}
	}
}

func TestCheckScreenPassesWhenClean(t *testing.T) {
	hudScreen := `# yaml-language-server: $schema=https://nsgo.games/schemas/screen.v1.json
version: 1
name: hud
designWidth: 640
designHeight: 360
nodes:
  - id: hearts
    type: sprite_row
    anchor: top_left
    offset:
      x: 12
      "y": 12
    width: 52
    height: 14
    sprite: art/heart.png
    spriteCount: 3
  - id: hint
    type: label
    anchor: bottom_center
    offset:
      "y": 70
    sizeMode: fit_text
    height: 22
    padding:
      left: 6
      right: 6
    textKey: hud.hint.lever
    textColor: '#ffffff'
    background: '#101216'
  - id: jump
    type: touch_button
    anchor: bottom_right
    offset:
      x: 24
      "y": 28
    width: 52
    height: 52
    touchHitSize: 64
    deviceClasses:
      - phone
      - tablet
`
	fsys := fstest.MapFS{
		"screens/hud.screen.yaml": {Data: []byte(hudScreen)},
		"art/heart.png":           {Data: pngBytes(t, 16, 16)},
		"locales/en.yaml":         {Data: []byte("version: 1\nlocale: en\nstrings:\n  hud.hint.lever: Jump at levers to pull\n")},
		"locales/zh.yaml":         {Data: []byte("version: 1\nlocale: zh\nstrings:\n  hud.hint.lever: 靠近拉杆时按下跳跃键即可拉动\n")},
	}

	report, err := assetcheck.Check(fsys)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if !report.OK() {
		t.Fatalf("expected no problems, got:\n%v", report.Problems)
	}
	if !strings.Contains(report.Summary(), "1 screen") {
		t.Fatalf("Summary = %q, want 1 screen", report.Summary())
	}
}

func TestCheckReportsUnusedPluralFormsInLocaleTables(t *testing.T) {
	enTable := `version: 1
locale: en
plurals:
  coins:
    zero: No coins
    one: '{count} coin'
    few: '{count} coins (dead)'
    other: '{count} coins'
`
	csTable := `version: 1
locale: cs
plurals:
  coins:
    one: '{count} mince'
    few: '{count} mince'
    many: '{count} mince (decimal only)'
    other: '{count} mincí'
`
	ruTable := `version: 1
locale: ru
plurals:
  coins:
    one: '{count} монета'
    few: '{count} монеты'
    many: '{count} монет'
    other: '{count} монет'
`
	fsys := fstest.MapFS{
		"locales/en.yaml": {Data: []byte(enTable)},
		"locales/cs.yaml": {Data: []byte(csTable)},
		"locales/ru.yaml": {Data: []byte(ruTable)},
	}

	report, err := assetcheck.Check(fsys)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if len(report.Problems) != 2 {
		t.Fatalf("got %d problems, want 2:\n%v", len(report.Problems), report.Problems)
	}
	got := report.Problems[0].String() + "\n" + report.Problems[1].String()
	for _, sub := range []string{
		`locales/cs.yaml:7: plural "coins" (locale "cs"): CLDR category "many" is never selected for integer counts`,
		`locales/en.yaml:7: plural "coins" (locale "en"): CLDR category "few" is never selected for integer counts`,
	} {
		if !strings.Contains(got, sub) {
			t.Errorf("missing expected problem %q in:\n%s", sub, got)
		}
	}
}

func TestCheckScreenValidatesPromptActionsAgainstOwningProject(t *testing.T) {
	const hud = `version: 1
designWidth: 640
designHeight: 360
nodes:
  - id: hint
    type: prompt
    action: leap
  - id: shortcuts
    type: action_bar
    actions:
      - jump
      - pause
`
	fsys := fstest.MapFS{
		"game.yaml":               {Data: []byte(gameHead + "input:\n  actions:\n    - name: leap\n    - name: pause\n")},
		"demo/game.yaml":          {Data: []byte(gameHead + "input:\n  actions:\n    - name: jump\n")},
		"demo/ui/hud.screen.yaml": {Data: []byte(hud)},
	}
	report, err := assetcheck.Check(fsys)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, problem := range report.Problems {
		got = append(got, problem.String())
	}
	want := []string{
		`demo/ui/hud.screen.yaml:7: node "hint": input action "leap" is not declared in game.yaml input.actions`,
		`demo/ui/hud.screen.yaml:12: node "shortcuts": input action "pause" is not declared in game.yaml input.actions`,
	}
	for _, issue := range want {
		if !slices.Contains(got, issue) {
			t.Errorf("missing %q in %v", issue, got)
		}
	}
	if len(got) != len(want) {
		t.Errorf("problems = %v, want %d", got, len(want))
	}
}

func TestCheckScreenContrastUsesOutlineColor(t *testing.T) {
	const screenYAML = `version: 1
name: hud
designWidth: 640
designHeight: 360
nodes:
  - id: good_outlined
    type: label
    anchor: top_left
    offset:
      x: 12
      y: 40
    width: 140
    height: 24
    textKey: hud.score
    textColor: "#ffffff"
    background: "#eef4ff"
    outline: 2
    outlineColor: "#000000"
  - id: bad_outlined
    type: label
    anchor: bottom_left
    offset:
      x: 12
      y: 12
    width: 140
    height: 24
    textKey: hud.score
    textColor: "#222222"
    background: "#ffffff"
    outline: 2
    outlineColor: "#000000"
`
	fsys := fstest.MapFS{
		"locales/en.yaml":    {Data: []byte("version: 1\nlocale: en\nstrings:\n  hud.score: Score\n")},
		"ui/hud.screen.yaml": {Data: []byte(screenYAML)},
	}
	report, err := assetcheck.Check(fsys)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Problems) != 1 {
		t.Fatalf("problems = %v, want 1 (only bad_outlined)", report.Problems)
	}
	if !strings.Contains(report.Problems[0].Message, `node "bad_outlined"`) || !strings.Contains(report.Problems[0].Message, "outline") {
		t.Fatalf("unexpected problem: %v", report.Problems[0])
	}
}
