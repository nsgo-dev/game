package main

import (
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

const (
	progressKey       = progressPrefix + ".slot." + progressSlot
	progressBackupKey = progressPrefix + ".bak." + progressSlot
	newerProgress     = `{"version":2,"data":{"stars":{"first-light":3}}}`
	olderProgress     = `{"version":1,"data":{"stars":{"first-light":1}}}`
)

func winLevel(t *testing.T, app *nsgotest.App, level int) {
	t.Helper()
	_, path := solve(NewBoard(&Levels.Levels[level]))
	for _, d := range path {
		key(app, keyFor[d])
	}
	expectText(t, app, "result-title", "Level clear")
}

func TestUnreadableProgressStaysIntactAfterAWin(t *testing.T) {
	for _, tc := range []struct {
		name, primary, backup, locale, title, message, details string
	}{
		{
			name: "newer", primary: newerProgress, backup: olderProgress, locale: "en",
			title: "This save needs a newer version", message: "Update the game to keep saving. Progress in this session will not be saved.",
			details: "save version 2",
		},
		{
			name: "damaged", primary: `{"version":1,`, backup: "damaged backup", locale: "zh-CN",
			title: "进度存档已损坏", message: "已保留原有存档。本次游玩的进度不会保存。",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, _ := startGame(t, nsgotest.Storage(map[string]string{
				progressKey: tc.primary, progressBackupKey: tc.backup,
			}), nsgotest.Environment(core.Environment{Locale: tc.locale}))
			expectText(t, app, "level-1-stars", "☆☆☆")
			expectText(t, app, "save-notice-title", tc.title)
			expectText(t, app, "save-notice-message", tc.message)
			if app.Exists("save-diagnostics") || app.Exists("save-retry") {
				t.Fatal("expected collapsed details and no write retry for an unreadable save")
			}
			app.Press("save-details-toggle")
			payload := app.Find("save-diagnostics").Text
			if !strings.Contains(payload, progressSlot+":") || !strings.Contains(payload, Project.AppVersion) || !strings.Contains(payload, tc.details) {
				t.Fatalf("unexpected diagnostics %q", payload)
			}
			app.Press("save-details-copy")
			if got := app.Clipboard; got != payload {
				t.Fatalf("copied diagnostics = %q, want %q", got, payload)
			}
			app.Press("save-details-toggle")
			app.Press("level-1")
			winLevel(t, app, 0)
			expectText(t, app, "save-notice-title", tc.title)
			key(app, "escape")
			expectText(t, app, "level-1-stars", "★★★")
			expectText(t, app, "level-2-stars", "☆☆☆")
			for key, want := range map[string]string{progressKey: tc.primary, progressBackupKey: tc.backup} {
				if got, _ := app.Storage().GetItem(key); got != want {
					t.Errorf("%s = %q, want original %q", key, got, want)
				}
			}
		})
	}
}

func TestProgressCanStillSaveAfterBackupRecovery(t *testing.T) {
	app, g := startGame(t, nsgotest.Storage(map[string]string{
		progressKey: "damaged", progressBackupKey: olderProgress,
	}))
	expectText(t, app, "level-1-stars", "★☆☆")
	if app.Exists("save-notice") {
		t.Fatal("a usable backup should not block saving")
	}
	app.Press("level-2")
	winLevel(t, app, 1)
	if saved, err := g.store.Load(); err != nil || saved.Stars[Levels.Levels[1].ID] != 3 {
		t.Fatalf("progress after recovery = %+v, err = %v", saved, err)
	}
}

func TestKeyboardCanOpenAndCopySaveDetails(t *testing.T) {
	app, g := startGame(t, nsgotest.Storage(map[string]string{progressKey: newerProgress}),
		nsgotest.Environment(core.Environment{OS: core.OSMacOS}))
	key(app, "tab")
	if !app.Find("save-details-toggle").Focused {
		t.Fatal("Tab did not focus Save details")
	}
	key(app, "enter")
	if g.screen.Get() != screenLevels {
		t.Fatal("activating Save details started a level")
	}
	payload := app.Find("save-diagnostics").Text
	key(app, "tab")
	if !app.Find("save-details-copy").Focused {
		t.Fatal("Tab did not focus Copy details")
	}
	key(app, "space")
	if got := app.Clipboard; g.screen.Get() != screenLevels || got != payload {
		t.Fatalf("copy left screen %v and clipboard %q, want level select and %q", g.screen.Get(), got, payload)
	}
}

func TestStorageFullKeepsSavedProgressUntilRetry(t *testing.T) {
	app, g := startGame(t, nsgotest.Storage(map[string]string{progressKey: olderProgress}),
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

	app.Press("level-2")
	winLevel(t, app, 1)
	expectText(t, app, "save-notice-title", "Storage is full")
	expectText(t, app, "save-notice-message", "Free up space for this game, then try saving again.")
	app.Screenshot("puzzle2d-save-storage-full")
	key(app, "enter")
	winLevel(t, app, 2)
	app.Press("save-retry")
	expectText(t, app, "save-notice-title", "Storage is full")
	if got, _ := st.GetItem(progressKey); got != olderProgress {
		t.Fatalf("progress during failed write = %q, want %q", got, olderProgress)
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
	saved, err := g.store.Load()
	if err != nil || saved.Stars[Levels.Levels[0].ID] != 1 || saved.Stars[Levels.Levels[1].ID] != 3 || saved.Stars[Levels.Levels[2].ID] != 3 {
		t.Fatalf("progress after retry = %+v, err = %v, want both new wins", saved, err)
	}
}

func TestNewerProgressNoticeScreenshots(t *testing.T) {
	app, _ := startGame(t, nsgotest.Size(390, 700), nsgotest.Storage(map[string]string{progressKey: newerProgress}),
		nsgotest.Environment(core.Environment{Locale: "en"}))
	app.Screenshot("puzzle2d-save-newer-after")
	app.Press("save-details-toggle")
	app.Screenshot("puzzle2d-save-newer-details")
}
