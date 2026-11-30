package main

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

// The storage keys of the game's save slots, as save.NewStorageStore names them.
const (
	recordsKey = savePrefix + ".slot." + recordsSlot
	tableKey   = savePrefix + ".slot." + tableSlot
)

// recordsJSON is the stored form of records r, as the game writes it.
func recordsJSON(t *testing.T, r records) string {
	t.Helper()
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	return `{"version":1,"data":` + string(data) + `}`
}

func TestSnapshotRestoresEveryPile(t *testing.T) {
	tb := newTestTable(t, winDeal)
	for range 25 {
		m, _ := nextMove(tb)
		apply(tb, m)
	}
	want := tb.snapshot()
	data, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	var got tableSave
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	other := newTestTable(t, 99)
	if err := other.restore(got); err != nil {
		t.Fatal(err)
	}
	if again := other.snapshot(); !reflect.DeepEqual(again, want) {
		t.Fatalf("restored\n%+v\nwant\n%+v", again, want)
	}
	checkConserved(t, other)
	// The restored game plays on exactly as the saved one.
	if a, b := playOut(t, tb, nextMove), playOut(t, other, nextMove); a != b {
		t.Fatalf("the saved game ended %v and the restored one %v", a, b)
	}
}

func TestRestoreRefusesGamesTheRulesCannotReach(t *testing.T) {
	base := newTestTable(t, winDeal)
	for range 25 {
		m, _ := nextMove(base)
		apply(base, m)
	}
	for name, edit := range map[string]func(*tableSave){
		"no deal":          func(s *tableSave) { s.Deal = 0 },
		"too many redeals": func(s *tableSave) { s.Redeals = 3 },
		"negative redeals": func(s *tableSave) { s.Redeals = -1 },
		"missing ladder":   func(s *tableSave) { s.Ladders = s.Ladders[:3] },
		"unknown card":     func(s *tableSave) { s.Deck[0] = "wind-1" },
		"card twice":       func(s *tableSave) { s.Deck[0] = s.Deck[1] },
		"card missing":     func(s *tableSave) { s.Deck = s.Deck[1:] },
		"hand too big": func(s *tableSave) {
			for len(s.Hand) <= base.hand.Capacity {
				s.Hand, s.Deck = append(s.Hand, s.Deck[0]), s.Deck[1:]
			}
		},
		"ladder out of turn": func(s *tableSave) {
			s.Ladders[0] = append(s.Ladders[0], s.Deck...)
			s.Deck = nil
		},
		"game over": func(s *tableSave) {
			for i, suit := range base.rules.Suits {
				s.Ladders[i] = nil
				for r := 1; r <= base.rules.Ranks; r++ {
					s.Ladders[i] = append(s.Ladders[i], cardID(suit.Name, r))
				}
			}
			s.Deck, s.Hand, s.Discard = nil, nil, nil
		},
	} {
		s := base.snapshot()
		s.Deck, s.Hand, s.Discard = slices.Clone(s.Deck), slices.Clone(s.Hand), slices.Clone(s.Discard)
		for i := range s.Ladders {
			s.Ladders[i] = slices.Clone(s.Ladders[i])
		}
		edit(&s)
		tb := newTestTable(t, 99)
		before := tb.snapshot()
		if err := tb.restore(s); err == nil {
			t.Errorf("%s: restore accepted it", name)
		} else if after := tb.snapshot(); !reflect.DeepEqual(after, before) {
			t.Errorf("%s: a refused restore changed the table", name)
		}
	}
}

// TestGameResumesAfterARestart plays a few moves, starts the app again on the same storage and checks that the same game comes back.
func TestGameResumesAfterARestart(t *testing.T) {
	app, g := startGame(t, map[string]string{recordsKey: recordsJSON(t, records{NextDeal: winDeal})})
	keys := keyControls{app: app, g: g}
	for range 6 {
		m, _ := nextMove(g.table)
		keys.make(m)
	}
	want := g.table.snapshot()
	saved := map[string]string{}
	for _, key := range []string{recordsKey, tableKey} {
		v, ok := app.Storage().GetItem(key)
		if !ok {
			t.Fatalf("nothing saved under %s", key)
		}
		saved[key] = v
	}

	again, g2 := startGame(t, saved)
	if got := g2.table.snapshot(); !reflect.DeepEqual(got, want) {
		t.Fatalf("resumed\n%+v\nwant\n%+v", got, want)
	}
	if got := again.Find("id:deal").Text; got != "Deal 1" {
		t.Fatalf("deal = %q, want Deal 1", got)
	}
	if g2.records.NextDeal != winDeal+1 {
		t.Fatalf("next deal %d, want %d", g2.records.NextDeal, winDeal+1)
	}
}

// TestDamagedRecordsNumberOnFromTheResumedDeal starts on a game in progress whose records slot is damaged and checks that the next deal follows the resumed one rather than starting again at deal 1.
func TestDamagedRecordsNumberOnFromTheResumedDeal(t *testing.T) {
	app, g := startGame(t, map[string]string{recordsKey: recordsJSON(t, records{NextDeal: 4})})
	keys := keyControls{app: app, g: g}
	m, _ := nextMove(g.table)
	keys.make(m)
	table, ok := app.Storage().GetItem(tableKey)
	if !ok {
		t.Fatal("nothing saved under " + tableKey)
	}

	again, g2 := startGame(t, map[string]string{recordsKey: `{"version":1,"data":`, tableKey: table})
	if got := again.Find("id:deal").Text; got != "Deal 4" {
		t.Fatalf("deal = %q, want Deal 4", got)
	}
	if g2.records.NextDeal != 5 {
		t.Fatalf("next deal %d, want 5", g2.records.NextDeal)
	}
	again.Press("role:button New deal")
	if got := again.Find("id:deal").Text; got != "Deal 5" {
		t.Fatalf("after New deal, deal = %q, want Deal 5", got)
	}
}

// TestDamagedTableSaveDealsAgain starts on a table slot that does not hold a game and checks that the next deal is dealt instead.
func TestDamagedTableSaveDealsAgain(t *testing.T) {
	app, _ := startGame(t, map[string]string{
		recordsKey: recordsJSON(t, records{NextDeal: 5, Wins: 2, Losses: 1}),
		tableKey:   `{"version":1,"data":{"deal":4,"redeals":2,"deck":["flame-1"],"hand":[],"discard":[],"ladders":[[],[],[],[]]}}`,
	})
	if got := app.Find("id:deal").Text; got != "Deal 5" {
		t.Fatalf("deal = %q, want Deal 5", got)
	}
	if got := app.Find("id:record").Text; got != "Won 2 · Lost 1" {
		t.Fatalf("record = %q", got)
	}
}

// TestNewerSaveIsNotOverwritten checks the two slots that can put a session in read-only mode.
func TestNewerSaveIsNotOverwritten(t *testing.T) {
	const newer = `{"version":2,"data":{"unrecognizedField":3}}`
	for _, tc := range []struct {
		slot, key, otherKey, locale, title, message, details, copy string
	}{
		{recordsSlot, recordsKey, tableKey, "en", "This save needs a newer version", "Update the game to keep saving. Progress in this session will not be saved.", "Save details", "Copy details"},
		{tableSlot, tableKey, recordsKey, "zh-CN", "该存档需要更新的游戏版本", "请更新游戏以继续保存。本次游玩的进度不会保存。", "存档详情", "复制详情"},
	} {
		t.Run(tc.slot, func(t *testing.T) {
			app, g := startGame(t, map[string]string{tc.key: newer}, nsgotest.Environment(core.Environment{Locale: tc.locale}))
			app.Find("text:" + tc.title)
			app.Find("text:" + tc.message)
			if app.Exists("id:save-diagnostics") {
				t.Fatal("technical details were visible before the player opened them")
			}
			if app.Exists("role:button Retry save") || app.Exists("role:button 重试保存") {
				t.Fatal("a newer save offered to retry writing")
			}
			app.Press("role:button " + tc.details)
			payload := app.Find("id:save-diagnostics").Text
			if !strings.Contains(payload, tc.slot+":") || !strings.Contains(payload, "save version 2") || !strings.Contains(payload, Project.AppVersion) {
				t.Fatalf("unexpected diagnostics %q", payload)
			}
			app.Press("role:button " + tc.copy)
			if got := app.Clipboard; got != payload {
				t.Fatalf("copied diagnostics = %q, want %q", got, payload)
			}
			app.Press("role:button " + tc.details)
			keys := keyControls{app: app, g: g}
			m, _ := nextMove(g.table)
			keys.make(m)
			app.Press("role:button New deal")
			app.Find("text:Deal 2")
			app.Find("text:" + tc.message)
			if raw, _ := app.Storage().GetItem(tc.key); raw != newer {
				t.Fatalf("%s = %q, want the newer save left alone", tc.key, raw)
			}
			if _, ok := app.Storage().GetItem(tc.otherKey); ok {
				t.Fatalf("saved %s beside the newer slot", tc.otherKey)
			}
		})
	}
}

func TestSaveDetailsKeyboardDoesNotPlayOrDrawACard(t *testing.T) {
	// Resume a table where playing the selected card and drawing are both legal.
	tb := newTestTable(t, winDeal)
	selected := -1
	for range 100 {
		m, ok := nextMove(tb)
		if !ok {
			break
		}
		if m.kind == movePlay && tb.canDraw() {
			selected = slices.Index(tb.hand.Cards(), m.card)
			break
		}
		apply(tb, m)
	}
	if selected < 0 {
		t.Fatal("fixture has no hand that can play and draw")
	}
	fixture := tb.snapshot()
	fixture.Hand[0], fixture.Hand[selected] = fixture.Hand[selected], fixture.Hand[0]
	data, err := json.Marshal(fixture)
	if err != nil {
		t.Fatal(err)
	}
	app, g := startGame(t, map[string]string{
		recordsKey: `{"version":2,"data":{}}`, tableKey: `{"version":1,"data":` + string(data) + `}`,
	}, nsgotest.Environment(core.Environment{OS: core.OSMacOS, Locale: "en"}))
	if card := g.selectedCard(); card == nil || !g.table.fits(card) || !g.table.canDraw() {
		t.Fatal("fixture did not restore the playable hand")
	}
	keys := keyControls{app: app, g: g}
	app.Focus("role:button Save details")
	before := g.table.snapshot()
	keys.press("enter")
	payload := app.Find("save-diagnostics").Text
	if !reflect.DeepEqual(g.table.snapshot(), before) {
		t.Fatal("opening Save details played the selected card")
	}

	app.Focus("role:button Copy details")
	keys.press("space")
	if app.Clipboard != payload || !reflect.DeepEqual(g.table.snapshot(), before) {
		t.Fatal("copying details failed or changed the table")
	}
}

const storageFiller = "test-fill-storage"

func fillSaveStorage(t *testing.T, storage core.Storage) {
	t.Helper()
	remaining := core.StorageQuota - len(storageFiller)
	for _, key := range storage.Keys() {
		value, _ := storage.GetItem(key)
		remaining -= len(key) + len(value)
	}
	if err := storage.SetItem(storageFiller, strings.Repeat("x", remaining)); err != nil {
		t.Fatal(err)
	}
}

func TestStorageFullNoticeKeepsBothSlotsUntilRetry(t *testing.T) {
	app, g := startGame(t, nil, nsgotest.Environment(core.Environment{Locale: "en"}))
	storage := app.Storage()
	beforeRecords, _ := storage.GetItem(recordsKey)
	beforeTable, _ := storage.GetItem(tableKey)
	if beforeRecords == "" || beforeTable == "" {
		t.Fatal("expected both slots to be saved before filling storage")
	}
	fillSaveStorage(t, storage)
	keys := keyControls{app: app, g: g}
	m, _ := nextMove(g.table)
	keys.make(m)
	app.Find("text:Storage is full")
	app.Find("text:Free up space for this game, then try saving again.")
	app.Press("role:button New deal")
	app.Find("text:Deal 2")
	app.Press("role:button Retry save")
	if got, _ := storage.GetItem(recordsKey); got != beforeRecords {
		t.Fatalf("records changed during failed save: %q", got)
	}
	if got, _ := storage.GetItem(tableKey); got != beforeTable {
		t.Fatalf("table changed during failed save: %q", got)
	}
	app.Press("role:button Save details")
	if details := app.Find("id:save-diagnostics").Text; !strings.Contains(details, "records:") || !strings.Contains(details, "table:") || !strings.Contains(details, "storage is full") {
		t.Fatalf("expected both slot errors in details, got %q", details)
	}
	app.Press("role:button Save details")

	storage.RemoveItem(storageFiller)
	app.Press("role:button Retry save")
	if app.Exists("id:save-notice") {
		t.Fatal("save failure remained visible after both slots were saved")
	}
	var savedRecords records
	if err := g.store.Load(recordsSlot, &savedRecords); err != nil || savedRecords != g.records {
		t.Fatalf("retried records = %+v, err = %v, want %+v", savedRecords, err, g.records)
	}
	var savedTable tableSave
	if err := g.store.Load(tableSlot, &savedTable); err != nil || !reflect.DeepEqual(savedTable, g.table.snapshot()) {
		t.Fatalf("retried table = %+v, err = %v, want deal %d", savedTable, err, g.table.deal)
	}
}

func TestStorageFullKeepsTheTableUntilTheResultIsSaved(t *testing.T) {
	// The tenth win needs one more byte even if the records backup fits.
	app, g := startGame(t, map[string]string{recordsKey: recordsJSON(t, records{NextDeal: winDeal, Wins: 9})}, nsgotest.Environment(core.Environment{Locale: "en"}))
	storage := app.Storage()
	beforeTable, _ := storage.GetItem(tableKey)
	if beforeTable == "" {
		t.Fatal("expected a saved table before filling storage")
	}
	fillSaveStorage(t, storage)
	if got := playThrough(t, g, keyControls{app: app, g: g}, nextMove); got != won {
		t.Fatalf("result = %v, want won", got)
	}
	app.Find("text:Storage is full")
	if table, _ := storage.GetItem(tableKey); table != beforeTable {
		t.Fatal("finishing the game discarded the table before the result was saved")
	}
	storage.RemoveItem(storageFiller)
	app.Press("role:button Retry save")
	if app.Exists("id:save-notice") || g.store.Exists(tableSlot) {
		t.Fatal("saving the result should clear the notice and remove the saved table")
	}
	var saved records
	if err := g.store.Load(recordsSlot, &saved); err != nil || saved.Wins != 10 {
		t.Fatalf("saved result = %+v, err = %v, want ten wins", saved, err)
	}
}

func TestNewerSaveNoticeScreenshots(t *testing.T) {
	app, _ := startGame(t, map[string]string{recordsKey: `{"version":2,"data":{"nextDeal":40,"wins":30,"losses":9}}`}, nsgotest.Environment(core.Environment{Locale: "en"}))
	app.Screenshot("cards2d-save-newer-after")
	app.Press("role:button Save details")
	app.Screenshot("cards2d-save-newer-details")
}

func TestStorageFullNoticeScreenshot(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		cx.ProvideStorage("save-notice", 1)
		return Root(cx)
	}, nsgotest.Size(360, 640), nsgotest.Environment(core.Environment{Locale: "en"}))
	app.Find("text:Storage is full")
	app.Screenshot("cards2d-save-storage-full")
}
