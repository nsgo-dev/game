package l10n

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var updateExchangeGolden = flag.Bool("update-exchange", false, "update exchange CSV/PO/POT golden files in testdata")

func checkExchangeGolden(t *testing.T, name string, got []byte) {
	t.Helper()
	p := filepath.Join("testdata", name)
	if *updateExchangeGolden {
		if err := os.WriteFile(p, got, 0o644); err != nil {
			t.Fatalf("write golden %s: %v", p, err)
		}
		return
	}
	want, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("read golden %s: %v (run with -update-exchange to create)", p, err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("golden %s mismatch:\n--- got ---\n%s\n--- want ---\n%s", name, got, want)
	}
}

func sampleExchangeTables() (en, ja, ru *StringTable) {
	en = &StringTable{
		Version: StringTableVersion,
		Locale:  "en",
		Strings: map[string]string{
			"hud.score":   "Score: {score}",
			"intro.lines": "Welcome, {player}!\nPress \"Start\" to play.\nGood luck!",
			"menu.play":   "Play",
			"stat.bonus":  "+{bonus} ATK",
		},
		Plurals: map[string]PluralForms{
			"coins": {
				Zero:  "No coins",
				One:   "{count} coin",
				Other: "{count} coins",
			},
		},
	}
	ja = &StringTable{
		Version: StringTableVersion,
		Locale:  "ja",
		Strings: map[string]string{
			"hud.score":   "スコア：{score}",
			"intro.lines": "ようこそ、{player}！\n\"Start\"を押して開始。\n頑張って！",
			"menu.play":   "プレイ",
			"stat.bonus":  "+{bonus} 攻撃力",
		},
		Plurals: map[string]PluralForms{
			"coins": {
				Zero:  "コインなし",
				Other: "{count} 枚のコイン",
			},
		},
	}
	ru = &StringTable{
		Version: StringTableVersion,
		Locale:  "ru",
		Strings: map[string]string{
			"hud.score":   "Счёт: {score}",
			"intro.lines": "Добро пожаловать, {player}!\nНажмите \"Start\".\nУдачи!",
			"menu.play":   "Играть",
			"stat.bonus":  "+{bonus} АТК",
		},
		Plurals: map[string]PluralForms{
			"coins": {
				Zero: "Нет монет",
				One:  "{count} монета",
				Few:  "{count} монеты",
				Many: "{count} монет",
			},
		},
	}
	return en, ja, ru
}

func TestCSVTablesRoundTripAndGolden(t *testing.T) {
	en, ja, ru := sampleExchangeTables()
	ctx := map[string]string{
		"coins":     "HUD coin counter",
		"hud.score": "Top-right HUD score readout",
	}

	// 1. Plain strings only -> header is key,context,en,ja.
	enPlain := &StringTable{Version: 1, Locale: "en", Strings: en.Strings}
	jaPlain := &StringTable{Version: 1, Locale: "ja", Strings: ja.Strings}
	var plainBuf bytes.Buffer
	if err := ExportTablesCSV(&plainBuf, []*StringTable{enPlain, jaPlain}, CSVOptions{Context: ctx}); err != nil {
		t.Fatalf("ExportTablesCSV plain: %v", err)
	}
	checkExchangeGolden(t, "exchange_strings.csv", plainBuf.Bytes())

	resPlain, err := ImportTablesCSV(bytes.NewReader(plainBuf.Bytes()), CSVOptions{})
	if err != nil {
		t.Fatalf("ImportTablesCSV plain: %v", err)
	}
	if !slices.Equal(resPlain.Locales, []string{"en", "ja"}) {
		t.Fatalf("plain locales = %v, want [en ja]", resPlain.Locales)
	}
	if resPlain.Context["hud.score"] != "Top-right HUD score readout" {
		t.Fatalf("context = %v", resPlain.Context)
	}
	var plainAgain bytes.Buffer
	if err := ExportTablesCSV(&plainAgain, []*StringTable{resPlain.Tables["en"], resPlain.Tables["ja"]}, CSVOptions{Context: resPlain.Context}); err != nil {
		t.Fatalf("ExportTablesCSV plain round trip: %v", err)
	}
	if !bytes.Equal(plainAgain.Bytes(), plainBuf.Bytes()) {
		t.Fatalf("plain CSV round trip not byte-stable:\ngot:\n%s\nwant:\n%s", plainAgain.String(), plainBuf.String())
	}

	// 2. Strings + CLDR plurals + multi-line + formula-leading "+{bonus}" -> header is key,plural,context,en,ja,ru.
	var fullBuf bytes.Buffer
	if err := ExportTablesCSV(&fullBuf, []*StringTable{en, ja, ru}, CSVOptions{Context: ctx}); err != nil {
		t.Fatalf("ExportTablesCSV full: %v", err)
	}
	// Verify spreadsheet formula injection neutralization on "+{bonus} ATK".
	if !strings.Contains(fullBuf.String(), "'+{bonus} ATK") {
		t.Fatalf("expected formula-guarded cell for '+{bonus} ATK', got:\n%s", fullBuf.String())
	}
	checkExchangeGolden(t, "exchange_plurals.csv", fullBuf.Bytes())

	// Also test UTF-8 BOM tolerance on import.
	withBOM := append([]byte{0xEF, 0xBB, 0xBF}, fullBuf.Bytes()...)
	resFull, err := ImportTablesCSV(bytes.NewReader(withBOM), CSVOptions{})
	if err != nil {
		t.Fatalf("ImportTablesCSV full: %v", err)
	}
	for _, orig := range []*StringTable{en, ja, ru} {
		origYAML, err := EncodeYAML(orig)
		if err != nil {
			t.Fatal(err)
		}
		gotYAML, err := EncodeYAML(resFull.Tables[orig.Locale])
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(gotYAML, origYAML) {
			t.Fatalf("locale %q YAML changed after CSV round trip:\ngot:\n%s\nwant:\n%s", orig.Locale, gotYAML, origYAML)
		}
	}
	var fullAgain bytes.Buffer
	if err := ExportTablesCSV(&fullAgain, []*StringTable{resFull.Tables["en"], resFull.Tables["ja"], resFull.Tables["ru"]}, CSVOptions{Context: resFull.Context}); err != nil {
		t.Fatalf("ExportTablesCSV full round trip: %v", err)
	}
	if !bytes.Equal(fullAgain.Bytes(), fullBuf.Bytes()) {
		t.Fatalf("full CSV round trip not byte-stable:\ngot:\n%s\nwant:\n%s", fullAgain.String(), fullBuf.String())
	}
}

func TestCSVFormulaGuardBijection(t *testing.T) {
	samples := []string{
		"",
		"Plain text",
		"'Single quoted'",
		"''Double single quoted",
		"=SUM(A1:A2)",
		"+10 HP",
		"-5 MP",
		"@player",
		"\tindented",
		"\rleading cr",
		"'=already quoted",
		"''+double quoted plus",
		"'''-triple quoted minus",
	}
	for _, s := range samples {
		guarded := guardCSVFormula(s)
		if len(guarded) > 0 && isFormulaTrigger(guarded[0]) {
			t.Errorf("guardCSVFormula(%q) = %q still starts with formula char", s, guarded)
		}
		if got := unguardCSVFormula(guarded); got != s {
			t.Errorf("unguardCSVFormula(guardCSVFormula(%q)) = %q (via %q)", s, got, guarded)
		}
	}
}

func TestImportTablesCSVRefusesInvalidInputs(t *testing.T) {
	cases := map[string]string{
		"missing key column":      "id,en\na,A\n",
		"no locales":              "key,context\na,note\n",
		"duplicate context":       "key,context,context,en\na,x,y,A\n",
		"duplicate plural":        "key,plural,plural,en\na,,,A\n",
		"metadata after locale":   "key,en,context\na,A,note\n",
		"non-canonical locale":    "key,zh_hans\na,A\n",
		"duplicate locale":        "key,en,en\na,A,B\n",
		"unknown plural form":     "key,plural,en\ncoins,seven,7\n",
		"mixed string and plural": "key,plural,en\ncoins,,A\ncoins,one,B\n",
		"duplicate plural row":    "key,plural,en\ncoins,one,A\ncoins,one,B\n",
		"wrong column count":      "key,en,ja\na,A\n",
		"padded key":              "key,en\n a ,A\n",
		"broken template":         "key,en\na,{unclosed\n",
	}
	for name, in := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := ImportTablesCSV(strings.NewReader(in), CSVOptions{}); err == nil {
				t.Errorf("ImportTablesCSV accepted invalid input %q", in)
			}
		})
	}
}

func TestPORoundTripAndGolden(t *testing.T) {
	en, ja, ru := sampleExchangeTables()
	opts := POOptions{
		Project: "caverun",
		Comments: map[string]string{
			"coins":     "HUD coin counter\nShown at top-left",
			"hud.score": "Top-right HUD score readout",
		},
		References: map[string][]string{
			"coins":     {"hud.go:42"},
			"hud.score": {"hud.go:18", "screens/hud.screen.yaml:12"},
			"menu.play": {"screens/title.screen.yaml:8"},
		},
	}

	for _, tc := range []struct {
		name   string
		target *StringTable
		golden string
	}{
		{"en", en, "exchange_en.po"},
		{"ja", ja, "exchange_ja.po"},
		{"ru", ru, "exchange_ru.po"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var poBuf bytes.Buffer
			if err := ExportPO(&poBuf, en, tc.target, opts); err != nil {
				t.Fatalf("ExportPO(%s): %v", tc.name, err)
			}
			checkExchangeGolden(t, tc.golden, poBuf.Bytes())

			// Round-trip via ImportPO -> EncodeYAML -> compare with original YAML byte for byte.
			res, err := ImportPO(bytes.NewReader(poBuf.Bytes()), "")
			if err != nil {
				t.Fatalf("ImportPO(%s): %v", tc.name, err)
			}
			if res.Locale != tc.target.Locale {
				t.Fatalf("Locale = %q, want %q", res.Locale, tc.target.Locale)
			}
			if res.Comments["coins"] != opts.Comments["coins"] {
				t.Fatalf("Comments[coins] = %q, want %q", res.Comments["coins"], opts.Comments["coins"])
			}

			origYAML, err := EncodeYAML(tc.target)
			if err != nil {
				t.Fatal(err)
			}
			gotYAML, err := EncodeYAML(res.Table)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(gotYAML, origYAML) {
				t.Fatalf("YAML mismatch after PO round trip for %s:\ngot:\n%s\nwant:\n%s", tc.name, gotYAML, origYAML)
			}

			// Re-export PO and verify byte-for-byte stability.
			var again bytes.Buffer
			reOpts := opts
			reOpts.Comments = res.Comments
			if err := ExportPO(&again, en, res.Table, reOpts); err != nil {
				t.Fatalf("re-ExportPO(%s): %v", tc.name, err)
			}
			if !bytes.Equal(again.Bytes(), poBuf.Bytes()) {
				t.Fatalf("PO round trip not byte-stable for %s:\ngot:\n%s\nwant:\n%s", tc.name, again.String(), poBuf.String())
			}
		})
	}

	// Test Arabic (6 CLDR plural forms) round trip.
	ar := &StringTable{
		Version: 1,
		Locale:  "ar",
		Strings: map[string]string{"hud.score": "النقاط: {score}"},
		Plurals: map[string]PluralForms{
			"coins": {
				Zero:  "لا عملات",
				One:   "عملة واحدة ({count})",
				Two:   "عملتان ({count})",
				Few:   "{count} عملات",
				Many:  "{count} عملة",
				Other: "{count} عملة",
			},
		},
	}
	var arPO bytes.Buffer
	if err := ExportPO(&arPO, en, ar, POOptions{}); err != nil {
		t.Fatalf("ExportPO(ar): %v", err)
	}
	if !strings.Contains(arPO.String(), "nplurals=6;") || !strings.Contains(arPO.String(), "msgstr[5]") {
		t.Fatalf("expected 6 Arabic plural forms in PO:\n%s", arPO.String())
	}
	arRes, err := ImportPO(bytes.NewReader(arPO.Bytes()), "ar")
	if err != nil {
		t.Fatalf("ImportPO(ar): %v", err)
	}
	arOrigYAML, _ := EncodeYAML(ar)
	arGotYAML, _ := EncodeYAML(arRes.Table)
	if !bytes.Equal(arGotYAML, arOrigYAML) {
		t.Fatalf("ar YAML mismatch:\ngot:\n%s\nwant:\n%s", arGotYAML, arOrigYAML)
	}

	// Test .pot template generation with extra extracted keys.
	var potBuf bytes.Buffer
	potOpts := opts
	potOpts.References = map[string][]string{
		"coins":          {"hud.go:42"},
		"hud.score":      {"hud.go:18", "screens/hud.screen.yaml:12"},
		"menu.play":      {"screens/title.screen.yaml:8"},
		"new.banner":     {"screens/title.screen.yaml:22"},
		"new.item_count": {"inventory.go:19"},
	}
	potOpts.PluralKeys = map[string]bool{"new.item_count": true}
	if err := ExportPOT(&potBuf, en, []string{"new.banner", "new.item_count"}, potOpts); err != nil {
		t.Fatalf("ExportPOT: %v", err)
	}
	checkExchangeGolden(t, "exchange.pot", potBuf.Bytes())
}

func TestImportPOFuzzyAndSecurityValidation(t *testing.T) {
	// Fuzzy entries are recorded and skipped from Table.
	fuzzyPO := `msgid ""
msgstr ""
"Language: ja\n"
"Plural-Forms: nplurals=1; plural=0;\n"

#, fuzzy
msgctxt "menu.play"
msgid "Play"
msgstr "遊ぶ？"

msgctxt "hud.score"
msgid "Score: {score}"
msgstr "スコア：{score}"
`
	res, err := ImportPO(strings.NewReader(fuzzyPO), "")
	if err != nil {
		t.Fatalf("ImportPO fuzzy: %v", err)
	}
	if !slices.Equal(res.Fuzzy, []string{"menu.play"}) {
		t.Fatalf("Fuzzy = %v, want [menu.play]", res.Fuzzy)
	}
	if _, ok := res.Table.Strings["menu.play"]; ok {
		t.Fatal("fuzzy key menu.play should not be merged into Table")
	}
	if res.Table.Strings["hud.score"] != "スコア：{score}" {
		t.Fatalf("hud.score = %q", res.Table.Strings["hud.score"])
	}

	// Malformed PO files must be refused.
	badCases := map[string]string{
		"invalid escape":            "msgid \"\"\nmsgstr \"Language: ja\\n\"\n\nmsgctxt \"k\"\nmsgid \"a\"\nmsgstr \"bad\\qescape\"\n",
		"unterminated escape":       "msgid \"\"\nmsgstr \"Language: ja\\n\"\n\nmsgctxt \"k\"\nmsgid \"a\"\nmsgstr \"bad\\",
		"unclosed quote":            "msgid \"\"\nmsgstr \"Language: ja\\n\"\n\nmsgctxt \"k\"\nmsgid \"a\"\nmsgstr \"oops\n",
		"unknown keyword":           "msgid \"\"\nmsgstr \"Language: ja\\n\"\n\nfoo \"bar\"\n",
		"msgstr[n] without plural":  "msgid \"\"\nmsgstr \"Language: ja\\n\"\n\nmsgctxt \"k\"\nmsgid \"a\"\nmsgstr[0] \"x\"\n",
		"out of range plural index": "msgid \"\"\nmsgstr \"Language: ja\\n\"\n\nmsgctxt \"coins\"\nmsgid \"1\"\nmsgid_plural \"2\"\nmsgstr[0] \"a\"\nmsgstr[5] \"b\"\n",
		"negative plural index":     "msgid \"\"\nmsgstr \"Language: ja\\n\"\n\nmsgctxt \"coins\"\nmsgid \"1\"\nmsgid_plural \"2\"\nmsgstr[-1] \"a\"\n",
		"plus plural index":         "msgid \"\"\nmsgstr \"Language: ja\\n\"\n\nmsgctxt \"coins\"\nmsgid \"1\"\nmsgid_plural \"2\"\nmsgstr[+0] \"a\"\n",
		"overflow plural index":     "msgid \"\"\nmsgstr \"Language: ja\\n\"\n\nmsgctxt \"coins\"\nmsgid \"1\"\nmsgid_plural \"2\"\nmsgstr[99999999999999999999999999] \"a\"\n",
		"conflicting plural form":   "msgid \"\"\nmsgstr \"Language: en\\n\"\n\n#. nsgo-plural-form: one\nmsgctxt \"coins\"\nmsgid \"1\"\nmsgstr \"one A\"\n\nmsgctxt \"coins\"\nmsgid \"1\"\nmsgid_plural \"2\"\nmsgstr[0] \"one B\"\nmsgstr[1] \"other B\"\n",
		"header without msgstr":     "msgid \"\"\n\nmsgctxt \"k\"\nmsgid \"a\"\nmsgstr \"1\"\n",
		"duplicate key":             "msgid \"\"\nmsgstr \"Language: ja\\n\"\n\nmsgctxt \"k\"\nmsgid \"a\"\nmsgstr \"1\"\n\nmsgctxt \"k\"\nmsgid \"a\"\nmsgstr \"2\"\n",
		"missing language":          "msgctxt \"k\"\nmsgid \"a\"\nmsgstr \"1\"\n",
		"conflicting language":      "msgid \"\"\nmsgstr \"Language: fr\\n\"\n\nmsgctxt \"k\"\nmsgid \"a\"\nmsgstr \"1\"\n",
		"unescaped control char":    "msgid \"\"\nmsgstr \"Language: ja\\n\"\n\nmsgctxt \"k\"\nmsgid \"a\"\nmsgstr \"hi\x07\"\n",
		"orphan continuation":       "\"orphan\"\n",
	}
	for name, in := range badCases {
		t.Run(name, func(t *testing.T) {
			loc := ""
			if name == "conflicting language" {
				loc = "ja"
			}
			if _, err := ImportPO(strings.NewReader(in), loc); err == nil {
				t.Errorf("ImportPO accepted invalid PO (%s)", name)
			}
		})
	}
}

func TestValidateTablePlaceholdersReportsKeyAndLocale(t *testing.T) {
	en, ja, _ := sampleExchangeTables()
	if err := ValidateTablePlaceholders(en, ja); err != nil {
		t.Fatalf("valid tables failed: %v", err)
	}

	// Dropped placeholder in plain string must name key and locale.
	badStr := &StringTable{
		Version: 1,
		Locale:  "ja",
		Strings: map[string]string{
			"hud.score": "スコア：", // dropped {score}
		},
	}
	err := ValidateTablePlaceholders(en, badStr)
	if err == nil {
		t.Fatal("expected error for dropped {score}")
	}
	if !strings.Contains(err.Error(), "hud.score") || !strings.Contains(err.Error(), "ja") {
		t.Fatalf("error %q must name both key \"hud.score\" and locale \"ja\"", err)
	}

	// Dropped placeholder in plural form must name key and locale.
	badPlural := &StringTable{
		Version: 1,
		Locale:  "ja",
		Plurals: map[string]PluralForms{
			"coins": {Other: "枚のコイン"}, // dropped {count}
		},
	}
	err = ValidateTablePlaceholders(en, badPlural)
	if err == nil {
		t.Fatal("expected error for dropped {count}")
	}
	if !strings.Contains(err.Error(), "coins") || !strings.Contains(err.Error(), "ja") {
		t.Fatalf("error %q must name both key \"coins\" and locale \"ja\"", err)
	}

	// Style mismatch must name key and locale.
	enStyled := &StringTable{
		Version: 1,
		Locale:  "en",
		Strings: map[string]string{"hud.gold": "Gold: {gold, number}"},
	}
	deBadStyle := &StringTable{
		Version: 1,
		Locale:  "de",
		Strings: map[string]string{"hud.gold": "Gold: {gold, percent}"},
	}
	err = ValidateTablePlaceholders(enStyled, deBadStyle)
	if err == nil || !strings.Contains(err.Error(), "hud.gold") || !strings.Contains(err.Error(), "de") {
		t.Fatalf("expected style mismatch naming hud.gold and de, got %v", err)
	}

	// Branching template style mismatch with non-English source exercises CheckPlaceholderStyles
	// and must still blame target locale and cite source locale.
	jaStyled := &StringTable{
		Version: 1,
		Locale:  "ja",
		Strings: map[string]string{"hud.gold": "{g, select, other {ゴールド：{gold, number}}}"},
	}
	enBadStyle := &StringTable{
		Version: 1,
		Locale:  "en",
		Strings: map[string]string{"hud.gold": "{g, select, other {Gold: {gold, percent}}}"},
	}
	err = ValidateTablePlaceholders(jaStyled, enBadStyle)
	if err == nil || !strings.Contains(err.Error(), `locale "en"`) || !strings.Contains(err.Error(), `uses style "percent", want "number" (from source locale "ja")`) {
		t.Fatalf("unexpected non-English source style mismatch error: %v", err)
	}
}

func TestExportPOTNonEnglishSourcePluralSlots(t *testing.T) {
	// Japanese source (nplurals=1): only msgstr[0] should be emitted, plus companion zero.
	ja := &StringTable{
		Version: 1,
		Locale:  "ja",
		Plurals: map[string]PluralForms{
			"coins": {Zero: "コインなし", Other: "{count} 枚"},
		},
	}
	var jaPot bytes.Buffer
	if err := ExportPOT(&jaPot, ja, nil, POOptions{}); err != nil {
		t.Fatalf("ExportPOT(ja): %v", err)
	}
	if !strings.Contains(jaPot.String(), "msgstr[0] \"\"") || strings.Contains(jaPot.String(), "msgstr[1]") {
		t.Fatalf("ja POT should emit only msgstr[0]:\n%s", jaPot.String())
	}
	if !strings.Contains(jaPot.String(), "#. nsgo-plural-form: zero") {
		t.Fatalf("ja POT missing companion zero:\n%s", jaPot.String())
	}

	// Arabic source (nplurals=6, includes zero): msgstr[0..5], no companion zero entry.
	ar := &StringTable{
		Version: 1,
		Locale:  "ar",
		Plurals: map[string]PluralForms{
			"coins": {Zero: "لا عملات", One: "1", Two: "2", Few: "3", Many: "11", Other: "100"},
		},
	}
	var arPot bytes.Buffer
	if err := ExportPOT(&arPot, ar, nil, POOptions{}); err != nil {
		t.Fatalf("ExportPOT(ar): %v", err)
	}
	if !strings.Contains(arPot.String(), "msgstr[5] \"\"") {
		t.Fatalf("ar POT missing msgstr[5]:\n%s", arPot.String())
	}
	if strings.Contains(arPot.String(), "nsgo-plural-form: zero") {
		t.Fatalf("ar POT should not emit duplicate companion zero:\n%s", arPot.String())
	}
}

func TestMergeStringTablePreservesUntouchedEntriesAndYAML(t *testing.T) {
	_, ja, _ := sampleExchangeTables()
	origYAML, err := EncodeYAML(ja)
	if err != nil {
		t.Fatal(err)
	}

	// Merging an identical copy produces byte-identical YAML.
	mergedSame, err := MergeStringTable(ja, ja)
	if err != nil {
		t.Fatalf("MergeStringTable same: %v", err)
	}
	sameYAML, err := EncodeYAML(mergedSame)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(sameYAML, origYAML) {
		t.Fatalf("merging unchanged table changed YAML:\ngot:\n%s\nwant:\n%s", sameYAML, origYAML)
	}

	// Merging a partial update preserves untouched keys and plural forms.
	partial := &StringTable{
		Version: 1,
		Locale:  "ja",
		Strings: map[string]string{"menu.play": "スタート"},
	}
	merged, err := MergeStringTable(ja, partial)
	if err != nil {
		t.Fatalf("MergeStringTable partial: %v", err)
	}
	if merged.Strings["menu.play"] != "スタート" || merged.Strings["hud.score"] != ja.Strings["hud.score"] {
		t.Fatalf("unexpected merged strings: %+v", merged.Strings)
	}
	if merged.Plurals["coins"] != ja.Plurals["coins"] {
		t.Fatalf("unexpected merged plurals: %+v", merged.Plurals)
	}
}

func TestGettextPluralFormsHeaderMatchesAllCLDRRules(t *testing.T) {
	// Every rule ID 0..29 must have nplurals matching len(PluralCategories) for a locale using it.
	seen := make(map[uint8]string)
	for loc, id := range cldrPluralRuleIndex {
		if _, ok := seen[id]; !ok {
			seen[id] = loc
		}
	}
	if len(seen) != len(cldrGettextPluralForms) {
		t.Fatalf("covered %d rules, want %d", len(seen), len(cldrGettextPluralForms))
	}
	for id, loc := range seen {
		hdr := gettextPluralFormsHeader(loc)
		cats := PluralCategories(loc)
		wantPrefix := "nplurals=" + string(rune('0'+len(cats))) + ";"
		if !strings.HasPrefix(hdr, wantPrefix) {
			t.Errorf("rule %d (%s): header %q does not start with %q (categories: %v)", id, loc, hdr, wantPrefix, cats)
		}
	}
}
