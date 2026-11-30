package main

import (
	"maps"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

const (
	recordsKey       = recordsPrefix + ".slot." + recordsSlot
	recordsBackupKey = recordsPrefix + ".bak." + recordsSlot
	newerRecords     = `{"version":2,"data":{"best":{"night-drive/easy":{"score":700000,"maxCombo":20}}}}`
	olderRecords     = `{"version":1,"data":{"best":{"night-drive/hard":{"score":700000,"maxCombo":20}}}}`
)

func clearChart(t *testing.T, app *nsgotest.App, g *rhythmGame, id string) {
	t.Helper()
	app.Press(id)
	app.Advance(stepTime)
	if g.screen.Get() != screenPlay {
		t.Fatal("chart did not start")
	}
	if app.Exists("save-notice") {
		t.Fatal("the notice displaced the playfield during a chart")
	}
	notes := g.run.Chart().Notes
	for i := 0; i < len(notes); {
		at := noteAt(g, i)
		advanceTo(app, at)
		for i < len(notes) && noteAt(g, i).Equal(at) {
			app.Key(laneKeys[notes[i].Lane])
			i++
		}
		app.Advance(stepTime)
	}
	finishChart(app, g)
	expectText(t, app, "result-title", "Cleared")
	app.Find("result-best")
}

func TestUnreadableRecordsStayIntactAfterAClear(t *testing.T) {
	for _, tc := range []struct {
		name, primary, backup, locale, title, message string
	}{
		{
			name: "newer", primary: newerRecords, backup: olderRecords, locale: "en",
			title: "This save needs a newer version", message: "Update the game to keep saving. Records from this session will not be saved.",
		},
		{
			name: "damaged", primary: `{"version":1,`, backup: "damaged backup", locale: "zh-CN",
			title: "成绩存档已损坏", message: "已保留原有存档。本次游玩获得的成绩不会保存。",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, g := startGame(t, nsgotest.Storage(map[string]string{
				recordsKey: tc.primary, recordsBackupKey: tc.backup,
			}), nsgotest.Environment(core.Environment{Locale: tc.locale}))
			expectText(t, app, "chart-night-drive-easy-detail", "Not cleared")
			expectText(t, app, "save-notice-title", tc.title)
			expectText(t, app, "save-notice-message", tc.message)
			if app.Exists("save-diagnostics") || app.Exists("save-retry") {
				t.Fatal("expected collapsed details and no write retry for unreadable records")
			}
			app.Press("save-details-toggle")
			payload := app.Find("save-diagnostics").Text
			if !strings.Contains(payload, recordsSlot+":") || !strings.Contains(payload, recordsKey) || !strings.Contains(payload, Project.AppVersion) {
				t.Fatalf("unexpected diagnostics %q", payload)
			}
			app.Press("save-details-copy")
			if got := app.Clipboard; got != payload {
				t.Fatalf("copied diagnostics = %q, want %q", got, payload)
			}
			app.Press("save-details-toggle")

			clearChart(t, app, g, "chart-night-drive-easy")
			expectText(t, app, "save-notice-title", tc.title)
			key(app, "escape")
			expectText(t, app, "chart-night-drive-easy-detail", "Best 1,000,000 S")
			for slotKey, want := range map[string]string{recordsKey: tc.primary, recordsBackupKey: tc.backup} {
				if got, _ := app.Storage().GetItem(slotKey); got != want {
					t.Errorf("%s = %q, want original %q", slotKey, got, want)
				}
			}
		})
	}
}

func TestRecordsCanStillSaveAfterBackupRecovery(t *testing.T) {
	app, g := startGame(t, nsgotest.Storage(map[string]string{recordsKey: "damaged", recordsBackupKey: olderRecords}))
	expectText(t, app, "chart-night-drive-hard-detail", "Best 700,000 D")
	if app.Exists("save-notice") {
		t.Fatal("a usable backup should not block saving")
	}
	clearChart(t, app, g, "chart-night-drive-easy")
	loaded, err := g.recordStore.Load()
	if err != nil || len(loaded.Best) != 2 || !maps.Equal(loaded.Best, g.records.Best) {
		t.Fatalf("records after recovery = %+v, err = %v, want %+v", loaded, err, g.records)
	}
}

func TestKeyboardCanOpenAndCopySaveDetails(t *testing.T) {
	app, g := startGame(t, nsgotest.Storage(map[string]string{recordsKey: newerRecords}),
		nsgotest.Environment(core.Environment{OS: core.OSMacOS}))
	key(app, "tab")
	if !app.Find("save-details-toggle").Focused {
		t.Fatal("Tab did not focus Save details")
	}
	key(app, "enter")
	if g.screen.Get() != screenMenu {
		t.Fatal("activating Save details started a chart")
	}
	payload := app.Find("save-diagnostics").Text
	key(app, "tab")
	if !app.Find("save-details-copy").Focused {
		t.Fatal("Tab did not focus Copy details")
	}
	key(app, "space")
	if got := app.Clipboard; g.screen.Get() != screenMenu || got != payload {
		t.Fatalf("copy left screen %v and clipboard %q, want menu and %q", g.screen.Get(), got, payload)
	}
}

func TestStorageFullKeepsSavedRecordsUntilRetry(t *testing.T) {
	app, g := startGame(t, nsgotest.Storage(map[string]string{recordsKey: olderRecords}),
		nsgotest.Environment(core.Environment{Locale: "en"}))
	st := app.Storage()
	const filler = "test-fill-storage"
	remaining := core.StorageQuota - len(filler)
	for _, key := range st.Keys() {
		value, _ := st.GetItem(key)
		remaining -= len(key) + len(value)
	}
	if err := st.SetItem(filler, strings.Repeat("x", remaining)); err != nil {
		t.Fatal(err)
	}

	clearChart(t, app, g, "chart-night-drive-easy")
	expectText(t, app, "save-notice-title", "Storage is full")
	expectText(t, app, "save-notice-message", "Free up space for this game, then try saving again.")
	key(app, "escape")
	clearChart(t, app, g, "chart-night-drive-hard")
	app.Press("save-retry")
	expectText(t, app, "save-notice-title", "Storage is full")
	if got, _ := st.GetItem(recordsKey); got != olderRecords {
		t.Fatalf("records during failed write = %q, want %q", got, olderRecords)
	}
	app.Press("save-details-toggle")
	if got := app.Find("save-diagnostics").Text; !strings.Contains(got, "storage is full") {
		t.Fatalf("unexpected diagnostics %q", got)
	}
	st.RemoveItem(filler)
	app.Press("save-retry")
	if app.Exists("save-notice") {
		t.Fatal("save notice remained after a successful retry")
	}
	loaded, err := g.recordStore.Load()
	if err != nil || len(loaded.Best) != 2 || !maps.Equal(loaded.Best, g.records.Best) || loaded.Best["night-drive/hard"].Score <= 700000 {
		t.Fatalf("records after retry = %+v, err = %v, want both new clears", loaded, err)
	}
}

func TestNewerRecordsNoticeScreenshots(t *testing.T) {
	app, _ := startGame(t, nsgotest.Size(390, 740), nsgotest.Storage(map[string]string{recordsKey: newerRecords}),
		nsgotest.Environment(core.Environment{Locale: "en"}))
	app.Screenshot("rhythm-save-newer-after")
	app.Press("save-details-toggle")
	app.Screenshot("rhythm-save-newer-details")
}

func TestStorageFullNoticeScreenshot(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		cx.ProvideStorage("record-notice", 1)
		g := newRhythmGame(cx)
		g.records.Record("night-drive/easy", 1000000, 28)
		g.saveRecords()
		g.result.Set(resultState{Status: Cleared, Score: 1000000, MaxCombo: 28, Counts: [len(grades)]int{28}, NewBest: true})
		g.screen.Set(screenResult)
		return g.view()
	}, nsgotest.Size(390, 740), nsgotest.Environment(core.Environment{Locale: "en"}))
	expectText(t, app, "save-notice-title", "Storage is full")
	app.Screenshot("rhythm-save-storage-full")
}
