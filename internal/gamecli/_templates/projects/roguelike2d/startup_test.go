package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

const (
	runBackupKey     = savePrefix + ".bak." + runSlot
	recordsBackupKey = savePrefix + ".bak." + recordsSlot
)

func checkSlotBytes(t *testing.T, storage core.Storage, key, want string) {
	t.Helper()
	if got, ok := storage.GetItem(key); !ok || got != want {
		t.Fatalf("%s = %q (exists %v), want %q", key, got, ok, want)
	}
}

func runEnvelope(t *testing.T, snapshot runSave) string {
	t.Helper()
	payload, err := json.Marshal(struct {
		Version int     `json:"version"`
		Data    runSave `json:"data"`
	}{Version: saveVersion, Data: snapshot})
	if err != nil {
		t.Fatal(err)
	}
	return string(payload)
}

func TestUnreadableRecordsStayIntactWhenRunEnds(t *testing.T) {
	for _, tc := range []struct{ name, primary, backup, title string }{
		{"damaged", "unreadable records", "damaged backup", "战绩存档已损坏"},
		{"newer", `{"version":2,"data":{"runs":12}}`, `{"version":1,"data":{"runs":1}}`, "战绩存档需要更新的游戏版本"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app, g := startGame(t, []uint64{loseSeed}, nsgotest.Storage(map[string]string{
				recordsKey: tc.primary, recordsBackupKey: tc.backup,
			}), nsgotest.Environment(core.Environment{Locale: "zh-CN"}))
			app.Find("text:" + tc.title)
			if _, ok := app.Storage().GetItem(runKey); !ok {
				t.Fatal("a protected records slot prevented saving the run")
			}
			play(t, g, keyboard{app}, botDive, 5000)
			if g.run.state != lost || g.records.Runs != 1 {
				t.Fatal("the run result was not tracked in memory")
			}
			if _, ok := app.Storage().GetItem(runKey); ok {
				t.Fatal("the ordinary run slot survived permadeath")
			}
			checkSlotBytes(t, app.Storage(), recordsKey, tc.primary)
			checkSlotBytes(t, app.Storage(), recordsBackupKey, tc.backup)
		})
	}
}

func TestUnreadableRunSurvivesPermadeathAndRecordsStillSave(t *testing.T) {
	const raw, backup = "unreadable run", "unreadable backup"
	app, g := startGame(t, []uint64{loseSeed}, nsgotest.Storage(map[string]string{runKey: raw, runBackupKey: backup}))
	play(t, g, keyboard{app}, botDive, 5000)
	if g.run.state != lost {
		t.Fatal("the run did not end")
	}
	if saved, _ := app.Storage().GetItem(recordsKey); !strings.Contains(saved, `"runs":1`) {
		t.Fatalf("the records slot did not count the loss: %q", saved)
	}
	checkSlotBytes(t, app.Storage(), runKey, raw)
	checkSlotBytes(t, app.Storage(), runBackupKey, backup)
}

func TestStartupRecoversReadableBackupsBeforeSaving(t *testing.T) {
	backupRun, err := newRun(mustLoadData(), loseSeed, nil)
	if err != nil {
		t.Fatal(err)
	}
	const invalidRun = `{"version":1,"data":{"seed":1,"floor":42,"health":5,"level":1}}`
	const recordsBackup = `{"version":1,"data":{"runs":3,"wins":1}}`
	runBackup := runEnvelope(t, backupRun.save())
	app, g := startGame(t, []uint64{winSeed}, nsgotest.Storage(map[string]string{
		runKey: invalidRun, runBackupKey: runBackup,
		recordsKey: `{"version":1,"data":{"runs":"invalid"}}`, recordsBackupKey: recordsBackup,
	}), nsgotest.Environment(core.Environment{Locale: "en"}))
	app.Find("text:Run restored from a backup")
	app.Find("text:Records restored from a backup")
	if g.run.seed != loseSeed || g.records.Runs != 3 {
		t.Fatal("the game did not use the readable backups")
	}
	storage := app.Storage()
	checkSlotBytes(t, storage, runKey, invalidRun)
	// A failed first write must leave the readable backup available to retry.
	const filler = "test-fill-storage"
	remaining := core.StorageQuota - len(filler)
	for _, key := range storage.Keys() {
		value, _ := storage.GetItem(key)
		remaining -= len(key) + len(value)
	}
	if err := storage.SetItem(filler, strings.Repeat("x", remaining)); err != nil {
		t.Fatal(err)
	}
	keyboard{app}.perform(action{kind: actWait})
	checkSlotBytes(t, storage, runKey, invalidRun)
	checkSlotBytes(t, storage, runBackupKey, runBackup)
	storage.RemoveItem(filler)
	keyboard{app}.perform(action{kind: actWait})
	if got, _ := storage.GetItem(runKey); got == invalidRun || !strings.Contains(got, `"turns":2`) {
		t.Fatalf("the resumed run did not save its next turn: %q", got)
	}
	checkSlotBytes(t, storage, runBackupKey, runBackup)
	play(t, g, keyboard{app}, botDive, 5000)
	if g.run.state != lost || g.records.Runs != 4 {
		t.Fatal("the recovered records did not count the run")
	}
	if got, _ := storage.GetItem(recordsKey); !strings.Contains(got, `"runs":4`) {
		t.Fatalf("the recovered records did not save the result: %q", got)
	}
	checkSlotBytes(t, storage, recordsBackupKey, recordsBackup)
}

func TestStartupNoticeDetailsAndScreenshots(t *testing.T) {
	var g *roguelikeGame
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return newRoot(cx, options{seed: func() uint64 { return winSeed }, hook: func(game *roguelikeGame) { g = game }})
	}, nsgotest.Size(844, 390), nsgotest.Environment(core.Environment{Locale: "en", OS: core.OSMacOS}),
		nsgotest.Storage(map[string]string{runKey: "broken run", recordsKey: `{"version":2,"data":{"runs":9}}`}))
	app.Find("text:Run save is damaged")
	app.Find("text:Records save needs a newer version")
	if size := app.Find("game-view").Frame.Size; size != (core.Size{Width: 844, Height: 390}) {
		t.Fatalf("notice resized the playfield to %+v", size)
	}
	if app.Exists("save-diagnostics") {
		t.Fatal("technical details were shown before opening them")
	}
	app.Screenshot("roguelike2d-save-damaged-after")
	app.Focus("save-details-toggle")
	app.Key("space")
	app.Advance(2 * frame)
	payload := app.Find("save-diagnostics").Text
	for _, want := range []string{"run:", "records:", "save version 2", Project.AppVersion} {
		if !strings.Contains(payload, want) {
			t.Fatalf("save details lack %q: %s", want, payload)
		}
	}
	app.Focus("save-details-copy")
	app.Key("space")
	app.Advance(2 * frame)
	if app.Clipboard != payload || g.run.turns != 0 {
		t.Fatal("copying save details failed or used a turn")
	}
	app.Screenshot("roguelike2d-save-damaged-details")
}
