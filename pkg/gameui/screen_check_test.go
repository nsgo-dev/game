package gameui_test

import (
	"strings"
	"sync"
	"testing"

	"github.com/nsgo-dev/game/pkg/gameui"
	"github.com/nsgo-dev/game/pkg/l10n"
)

func singleLabelScreen(t *testing.T, id, textKey string, width float32) *gameui.ScreenDoc {
	t.Helper()
	doc := &gameui.ScreenDoc{
		Version:      gameui.ScreenFormatVersion,
		Name:         "test",
		DesignWidth:  640,
		DesignHeight: 360,
		Nodes: []gameui.ScreenNodeDoc{
			{
				ID:         id,
				Type:       gameui.NodeLabel,
				Anchor:     gameui.AnchorCenter,
				Width:      width,
				Height:     20,
				TextKey:    textKey,
				TextColor:  "#ffffff",
				Background: "#101216",
			},
		},
	}
	return doc
}

func overflowIssues(issues []gameui.ScreenIssue) []gameui.ScreenIssue {
	var out []gameui.ScreenIssue
	for _, iss := range issues {
		if iss.Code == gameui.IssueTextOverflow {
			out = append(out, iss)
		}
	}
	return out
}

func TestCheckScreenTemplateSamplesDetectOverflow(t *testing.T) {
	// At 12 pt font, raw "{name} · {score}" is 16 chars (~90 pt) and fits inside 120 pt.
	// Filled "wwwwwwwwwwwwwwwwwwww · 36000" is 28 chars (~162 pt) and overflows 120 pt.
	doc := singleLabelScreen(t, "row", "leaderboard.row", 120)
	locales := map[string]map[string]string{
		"en": {
			"leaderboard.row": "{name} · {score}",
		},
	}

	// Without samples, default placeholder sample ("WWWWWW") gives "WWWWWW · WWWWWW" (~84 pt) -> fits.
	if got := overflowIssues(gameui.CheckScreen(doc, gameui.ScreenCheckOptions{Locales: locales})); len(got) != 0 {
		t.Fatalf("expected no overflow with default samples for 120 pt box, got %+v", got)
	}

	// With realistic worst-case samples, overflow is reported and names both placeholders.
	issues := overflowIssues(gameui.CheckScreen(doc, gameui.ScreenCheckOptions{
		Locales: locales,
		Samples: map[string]string{
			"name":  "wwwwwwwwwwwwwwwwwwww",
			"score": "36000",
		},
	}))
	if len(issues) != 1 {
		t.Fatalf("expected 1 overflow issue, got %+v", issues)
	}
	msg := issues[0].Message
	for _, want := range []string{
		`node "row"`,
		`key "leaderboard.row"`,
		`placeholders`,
		`{name}="wwwwwwwwwwwwwwwwwwww"`,
		`{score}="36000"`,
	} {
		if !strings.Contains(msg, want) {
			t.Errorf("overflow message %q missing %q", msg, want)
		}
	}
	if strings.Contains(msg, "(default)") {
		t.Errorf("overflow message %q should not mark explicit samples as (default)", msg)
	}
}

func TestCheckScreenLongPlaceholderNameNoFalseOverflow(t *testing.T) {
	// Raw "{extremely_long_placeholder_identifier_for_score}" is 49 chars (294 pt at 12 pt),
	// but with DefaultPlaceholderSample ("WWWWWW", 36 pt) it must fit cleanly inside 60 pt.
	doc := singleLabelScreen(t, "score", "hud.score", 60)
	locales := map[string]map[string]string{
		"en": {
			"hud.score": "{extremely_long_placeholder_identifier_for_score}",
		},
	}

	if got := overflowIssues(gameui.CheckScreen(doc, gameui.ScreenCheckOptions{Locales: locales})); len(got) != 0 {
		t.Fatalf("long placeholder name caused false overflow: %+v", got)
	}

	// In a box too narrow even for DefaultPlaceholderSample (24 pt < 36 pt), overflow IS reported
	// and names the placeholder and default fallback.
	narrowDoc := singleLabelScreen(t, "score", "hud.score", 24)
	issues := overflowIssues(gameui.CheckScreen(narrowDoc, gameui.ScreenCheckOptions{Locales: locales}))
	if len(issues) != 1 {
		t.Fatalf("expected 1 overflow issue in narrow box, got %+v", issues)
	}
	want := `placeholder {extremely_long_placeholder_identifier_for_score}="` + gameui.DefaultPlaceholderSample + `" (default)`
	if !strings.Contains(issues[0].Message, want) {
		t.Errorf("overflow message %q missing %q", issues[0].Message, want)
	}
}

func TestCheckScreenPlaceholderSampleOverrideAndEmptySample(t *testing.T) {
	doc := singleLabelScreen(t, "name_lbl", "hud.name", 70)
	locales := map[string]map[string]string{
		"en": {"hud.name": "Hi {name}!"},
	}

	// Configurable PlaceholderSample wider than the 70 pt box triggers overflow.
	issues := overflowIssues(gameui.CheckScreen(doc, gameui.ScreenCheckOptions{
		Locales:           locales,
		PlaceholderSample: "WWWWWWWWWWWW", // 12 chars = 72 pt; plus "Hi !" = 93 pt > 70 pt
	}))
	if len(issues) != 1 {
		t.Fatalf("expected 1 overflow with custom PlaceholderSample, got %+v", issues)
	}
	if !strings.Contains(issues[0].Message, `placeholder {name}="WWWWWWWWWWWW" (default)`) {
		t.Errorf("unexpected overflow message: %q", issues[0].Message)
	}

	// Explicit sample in Samples overrides PlaceholderSample.
	if got := overflowIssues(gameui.CheckScreen(doc, gameui.ScreenCheckOptions{
		Locales:           locales,
		PlaceholderSample: "WWWWWWWWWWWW",
		Samples:           map[string]string{"name": "Al"},
	})); len(got) != 0 {
		t.Fatalf("expected explicit sample to override PlaceholderSample, got %+v", got)
	}

	// Explicit empty string in Samples replaces placeholder with "" instead of falling back to default.
	tightDoc := singleLabelScreen(t, "tag_lbl", "hud.tag", 24)
	if got := overflowIssues(gameui.CheckScreen(tightDoc, gameui.ScreenCheckOptions{
		Locales: map[string]map[string]string{"en": {"hud.tag": "OK{tag}"}},
		Samples: map[string]string{"tag": ""},
	})); len(got) != 0 {
		t.Fatalf("expected explicit empty sample to prevent fallback width, got %+v", got)
	}
}

func TestCheckScreenPerKeySamplePrecedence(t *testing.T) {
	doc := &gameui.ScreenDoc{
		Version:      gameui.ScreenFormatVersion,
		Name:         "hud",
		DesignWidth:  640,
		DesignHeight: 360,
		Nodes: []gameui.ScreenNodeDoc{
			{
				ID:         "hp",
				Type:       gameui.NodeLabel,
				Anchor:     gameui.AnchorTopLeft,
				Width:      70,
				Height:     20,
				TextKey:    "hud.hp",
				TextColor:  "#ffffff",
				Background: "#101216",
			},
			{
				ID:         "score",
				Type:       gameui.NodeLabel,
				Anchor:     gameui.AnchorTopRight,
				Width:      70,
				Height:     20,
				TextKey:    "hud.score",
				TextColor:  "#ffffff",
				Background: "#101216",
			},
		},
	}

	issues := overflowIssues(gameui.CheckScreen(doc, gameui.ScreenCheckOptions{
		Locales: map[string]map[string]string{
			"en": {
				"hud.hp":    "{value}/{max}",
				"hud.score": "Pt {value}",
			},
			"zh": {
				"hud.hp":    "{value}/{max}",
				"hud.score": "总分：{value}",
			},
		},
		Samples: map[string]string{
			"hud.score.value": "9999999999", // 60 pt; with "Pt " (75 pt) and "总分：" (96 pt), overflows 70 pt
			"value":           "99",         // 12 pt; "99/99" = 30 pt fits in 70 pt
			"max":             "99",
		},
	}))

	if len(issues) != 2 {
		t.Fatalf("expected 2 overflow issues (score in en and zh, none for hp), got %+v", issues)
	}
	for _, iss := range issues {
		if iss.NodeID != "score" {
			t.Errorf("unexpected overflow on node %q: %s", iss.NodeID, iss.Message)
		}
		if !strings.Contains(iss.Message, `{value}="9999999999"`) {
			t.Errorf("expected per-key sample in message, got %q", iss.Message)
		}
	}
}

func TestCheckScreenPluralFormsExpandSamples(t *testing.T) {
	t.Run("samples widen shorter plural branch", func(t *testing.T) {
		doc := singleLabelScreen(t, "gift", "mail.gift", 100)
		plurals := map[string]map[string]l10n.PluralForms{
			"en": {
				"mail.gift": {
					Zero:  "No gifts",
					One:   "From {sender}", // raw 13 chars < other 15 chars, but filled is 25 chars (147 pt > 100 pt)
					Other: "{count} new gifts",
				},
			},
		}

		issues := overflowIssues(gameui.CheckScreen(doc, gameui.ScreenCheckOptions{
			Plurals: plurals,
			Samples: map[string]string{
				"sender": "WWWWWWWWWWWWWWWWWWWW",
				"count":  "99",
			},
		}))
		if len(issues) != 1 {
			t.Fatalf("expected 1 plural overflow issue, got %+v", issues)
		}
		if !strings.Contains(issues[0].Message, `{sender}="WWWWWWWWWWWWWWWWWWWW"`) {
			t.Errorf("expected {sender} in plural overflow message, got %q", issues[0].Message)
		}
	})

	t.Run("long placeholder name in plural branch causes no false overflow", func(t *testing.T) {
		doc := singleLabelScreen(t, "coins", "hud.coins", 90)
		plurals := map[string]map[string]l10n.PluralForms{
			"ru": {
				"hud.coins": {
					One:   "{extremely_long_placeholder_identifier_for_coin_count} монета",
					Few:   "{extremely_long_placeholder_identifier_for_coin_count} монеты",
					Many:  "{extremely_long_placeholder_identifier_for_coin_count} монет",
					Other: "{extremely_long_placeholder_identifier_for_coin_count} монет",
				},
			},
		}

		// Expanded with DefaultPlaceholderSample ("WWWWWW", 36 pt) + " монеты" (39 pt) = 75 pt <= 90 pt.
		if got := overflowIssues(gameui.CheckScreen(doc, gameui.ScreenCheckOptions{Plurals: plurals})); len(got) != 0 {
			t.Fatalf("expected no false overflow from long placeholder in plural forms, got %+v", got)
		}
	})
}

func TestCheckScreenInlineICUPluralSelectStyledAndRefs(t *testing.T) {
	t.Run("inline ICU plural expands # and nested placeholders", func(t *testing.T) {
		doc := singleLabelScreen(t, "loot", "hud.loot", 120)
		locales := map[string]map[string]string{
			"en": {
				"hud.loot": "{n, plural, =0 {No coins} one {# coin for {player}} other {# coins for {player}}}",
			},
		}

		issues := overflowIssues(gameui.CheckScreen(doc, gameui.ScreenCheckOptions{
			Locales: locales,
			Samples: map[string]string{
				"n":      "9999",
				"player": "WWWWWWWWWWWWWWWWWWWW",
			},
		}))
		if len(issues) != 1 {
			t.Fatalf("expected 1 overflow issue for inline ICU plural, got %+v", issues)
		}
		for _, want := range []string{`{n}="9999"`, `{player}="WWWWWWWWWWWWWWWWWWWW"`} {
			if !strings.Contains(issues[0].Message, want) {
				t.Errorf("inline plural overflow message %q missing %q", issues[0].Message, want)
			}
		}
	})

	t.Run("inline ICU plural with offset and nested select", func(t *testing.T) {
		doc := singleLabelScreen(t, "party", "hud.party", 110)
		locales := map[string]map[string]string{
			"en": {
				"hud.party": "{g, select, female {{n, plural, offset:1 =0 {Solo} one {You and # heroine} other {You and # heroines}}} other {{n, plural, offset:1 =0 {Solo} one {You and # hero} other {You and # heroes}}}}",
			},
		}

		// With n="9999", widest branch is "You and 9999 heroines" = 21 chars (~117 pt > 110 pt).
		issues := overflowIssues(gameui.CheckScreen(doc, gameui.ScreenCheckOptions{
			Locales: locales,
			Samples: map[string]string{"n": "9999"},
		}))
		if len(issues) != 1 {
			t.Fatalf("expected 1 overflow issue for nested select/plural, got %+v", issues)
		}
		if !strings.Contains(issues[0].Message, `{n}="9999"`) {
			t.Errorf("nested select/plural message %q missing {n}", issues[0].Message)
		}
	})

	t.Run("styled placeholders expand by placeholder name", func(t *testing.T) {
		doc := singleLabelScreen(t, "gold", "hud.gold", 80)
		locales := map[string]map[string]string{
			"en": {
				"hud.gold": "Gold: {gold, number, 2 latin}",
			},
		}
		// Raw template is 29 chars (168 pt), but expanded with default "WWWWWW" is "Gold: WWWWWW" (69 pt <= 80 pt).
		if got := overflowIssues(gameui.CheckScreen(doc, gameui.ScreenCheckOptions{Locales: locales})); len(got) != 0 {
			t.Fatalf("styled placeholder syntax caused false overflow: %+v", got)
		}
		// With wide sample, it overflows and names {gold}.
		issues := overflowIssues(gameui.CheckScreen(doc, gameui.ScreenCheckOptions{
			Locales: locales,
			Samples: map[string]string{"gold": "999,999,999.00"},
		}))
		if len(issues) != 1 || !strings.Contains(issues[0].Message, `{gold}="999,999,999.00"`) {
			t.Fatalf("expected styled placeholder overflow naming {gold}, got %+v", issues)
		}
	})

	t.Run("same-locale key refs expand and cycles terminate safely", func(t *testing.T) {
		doc := singleLabelScreen(t, "title", "hud.title", 80)
		locales := map[string]map[string]string{
			"en": {
				"brand.long_name": "Super Long Brand Title",
				"hud.title":       "{@brand.long_name}",
				"cycle.a":         "{@cycle.b}",
				"cycle.b":         "{@cycle.a}",
			},
		}
		// "Super Long Brand Title" is 22 chars (~123 pt > 80 pt).
		issues := overflowIssues(gameui.CheckScreen(doc, gameui.ScreenCheckOptions{Locales: locales}))
		if len(issues) != 1 {
			t.Fatalf("expected 1 overflow from expanded {@brand.long_name}, got %+v", issues)
		}

		// Cyclic refs must not hang or panic.
		cycDoc := singleLabelScreen(t, "cyc", "cycle.a", 200)
		_ = gameui.CheckScreen(cycDoc, gameui.ScreenCheckOptions{Locales: locales})
	})
}

func TestCheckScreenTemplateEdgeCases(t *testing.T) {
	t.Run("escaped braces are literal and not treated as placeholders", func(t *testing.T) {
		// "{{literal_long_escaped_token}}" expands to "{literal_long_escaped_token}" (28 chars = 168 pt > 80 pt).
		doc := singleLabelScreen(t, "esc", "hud.esc", 80)
		issues := overflowIssues(gameui.CheckScreen(doc, gameui.ScreenCheckOptions{
			Locales: map[string]map[string]string{
				"en": {"hud.esc": "{{literal_long_escaped_token}}"},
			},
			Samples: map[string]string{
				"literal_long_escaped_token": "x", // must NOT be applied to escaped braces
			},
		}))
		if len(issues) != 1 {
			t.Fatalf("expected escaped literal to overflow 80 pt box, got %+v", issues)
		}
		if strings.Contains(issues[0].Message, "placeholder") {
			t.Errorf("escaped literal overflow should not mention placeholders: %q", issues[0].Message)
		}

		// Triple braces "{{{name}}}" = literal '{' + placeholder {name} + literal '}'.
		tripleDoc := singleLabelScreen(t, "triple", "hud.triple", 40)
		if got := overflowIssues(gameui.CheckScreen(tripleDoc, gameui.ScreenCheckOptions{
			Locales: map[string]map[string]string{"en": {"hud.triple": "{{{name}}}"}},
			Samples: map[string]string{"name": "Hi"}, // "{Hi}" = 24 pt <= 40 pt
		})); len(got) != 0 {
			t.Fatalf("expected triple braces with short sample to fit, got %+v", got)
		}
	})

	t.Run("unmatched and empty braces are preserved literally", func(t *testing.T) {
		cases := []struct {
			name string
			tmpl string
		}{
			{"unclosed", "hello {unclosed"},
			{"unmatched_close", "hello}world"},
			{"empty_braces", "hello {} world"},
			{"space_braces", "hello {   } world"},
			{"non_template_prose", "press {A or B}"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				// Box width 30 pt guarantees overflow so we can assert no placeholder was extracted.
				doc := singleLabelScreen(t, "edge", "hud.edge", 30)
				issues := overflowIssues(gameui.CheckScreen(doc, gameui.ScreenCheckOptions{
					Locales: map[string]map[string]string{"en": {"hud.edge": tc.tmpl}},
				}))
				if len(issues) != 1 {
					t.Fatalf("expected 1 overflow for %q, got %+v", tc.tmpl, issues)
				}
				if strings.Contains(issues[0].Message, "placeholder") {
					t.Errorf("non-placeholder template %q should not report placeholders: %q", tc.tmpl, issues[0].Message)
				}
			})
		}
	})

	t.Run("repeated placeholders expand every occurrence and deduplicate in message", func(t *testing.T) {
		doc := singleLabelScreen(t, "vs", "hud.vs", 100)
		issues := overflowIssues(gameui.CheckScreen(doc, gameui.ScreenCheckOptions{
			Locales: map[string]map[string]string{
				"en": {"hud.vs": "{name} vs {name}"},
			},
			Samples: map[string]string{"name": "WWWWWWWWWW"}, // "WWWWWWWWWW vs WWWWWWWWWW" = 24 chars (~138 pt > 100 pt)
		}))
		if len(issues) != 1 {
			t.Fatalf("expected 1 overflow for repeated placeholder, got %+v", issues)
		}
		msg := issues[0].Message
		if count := strings.Count(msg, `{name}="WWWWWWWWWW"`); count != 1 {
			t.Errorf("expected {name} listed once in %q, got %d occurrences", msg, count)
		}
		if !strings.Contains(msg, `placeholder {name}="WWWWWWWWWW"`) {
			t.Errorf("expected singular placeholder wording in %q", msg)
		}
	})

	t.Run("concurrent CheckScreen calls sharing Samples are race-free", func(t *testing.T) {
		doc := singleLabelScreen(t, "row", "leaderboard.row", 120)
		opts := gameui.ScreenCheckOptions{
			Locales: map[string]map[string]string{
				"en": {"leaderboard.row": "{name} · {score}"},
				"zh": {"leaderboard.row": "{name} · {score}"},
			},
			Samples: map[string]string{
				"name":  "wwwwwwwwwwwwwwwwwwww",
				"score": "36000",
			},
		}
		var wg sync.WaitGroup
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				got := overflowIssues(gameui.CheckScreen(doc, opts))
				if len(got) != 2 {
					t.Errorf("expected 2 overflow issues, got %d", len(got))
				}
			}()
		}
		wg.Wait()
	})
}
