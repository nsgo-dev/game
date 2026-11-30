package save_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/save"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestSavePreservesDamagedPrimary(t *testing.T) {
	const (
		slot      = "slot.1"
		damaged   = "{damaged primary\n"
		badBackup = "{damaged backup\n"
	)
	t.Run("File", func(t *testing.T) {
		dir := t.TempDir()
		store := save.NewFileStore(dir)
		primary := filepath.Join(dir, slot+".json")
		backup := filepath.Join(dir, slot+".json.bak")
		quarantine := filepath.Join(dir, slot+".json.damaged")
		for path, data := range map[string]string{primary: damaged, backup: badBackup} {
			if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		neighbor := slot + ".damaged"
		if err := store.Save(neighbor, playerState{Name: "Neighbor"}); err != nil {
			t.Fatal(err)
		}
		assertDamagedSave(t, store, slot, func() string {
			data, err := os.ReadFile(quarantine)
			if err != nil {
				t.Fatal(err)
			}
			return string(data)
		}, damaged, []string{neighbor})
		var got playerState
		if err := store.Load(neighbor, &got); err != nil || got.Name != "Neighbor" {
			t.Fatalf("Load neighbor = (%+v, %v), want Neighbor", got, err)
		}
	})
	t.Run("Storage", func(t *testing.T) {
		app, store, _ := startStorageApp(t)
		st := app.Storage()
		for key, data := range map[string]string{"save.slot.slot%2E1": damaged, "save.bak.slot%2E1": badBackup} {
			if err := st.SetItem(key, data); err != nil {
				t.Fatal(err)
			}
		}
		assertDamagedSave(t, store, slot, func() string {
			data, _ := st.GetItem("save.damaged.slot%2E1")
			return data
		}, damaged, nil)
	})
}

func assertDamagedSave(t *testing.T, store *save.Store, slot string, readDamaged func() string, expected string, remaining []string) {
	t.Helper()
	var got playerState
	if err := store.Load(slot, &got); !errors.Is(err, save.ErrCorrupt) {
		t.Fatalf("Load damaged slot = %v, want ErrCorrupt", err)
	}
	if err := store.Save(slot, playerState{Name: "Fresh"}); err != nil {
		t.Fatal(err)
	}
	if result, err := store.LoadInfo(slot, &got, nil); err != nil || result != (save.LoadResult{}) || got.Name != "Fresh" {
		t.Fatalf("LoadInfo fresh primary = (%+v, %+v, %v)", got, result, err)
	}
	if err := store.Save(slot, playerState{Name: "Later"}); err != nil {
		t.Fatal(err)
	}
	if data := readDamaged(); data != expected {
		t.Fatalf("quarantined bytes = %q, want %q", data, expected)
	}
	if err := store.Delete(slot); err != nil {
		t.Fatal(err)
	}
	if slots, err := store.Slots(); err != nil || !slices.Equal(slots, remaining) || store.Exists(slot) {
		t.Fatalf("Slots after Delete = (%v, %v), Exists = %t", slots, err, store.Exists(slot))
	}
	if slots, err := store.Damaged(); err != nil || !slices.Equal(slots, []string{slot}) {
		t.Fatalf("Damaged = (%v, %v), want [%s]", slots, err, slot)
	}
	if err := store.DiscardDamaged(slot); err != nil {
		t.Fatal(err)
	}
	if slots, err := store.Damaged(); err != nil || len(slots) != 0 {
		t.Fatalf("Damaged after discarding = (%v, %v), want empty", slots, err)
	}
}

func TestSaveKeepsPrimaryWhenQuarantineFails(t *testing.T) {
	t.Run("File", func(t *testing.T) {
		dir := t.TempDir()
		store := save.NewFileStore(dir)
		primary := filepath.Join(dir, "slot.json")
		damaged := filepath.Join(dir, "slot.json.damaged")
		if err := os.WriteFile(primary, []byte("{broken"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(damaged, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := store.Save("slot", playerState{Name: "Fresh"}); err == nil {
			t.Fatal("Save succeeded with quarantine blocked")
		}
		if data, err := os.ReadFile(primary); err != nil || string(data) != "{broken" {
			t.Fatalf("primary after failed save = (%q, %v)", data, err)
		}
		if err := os.Remove(damaged); err != nil {
			t.Fatal(err)
		}
		if err := store.Save("slot", playerState{Name: "Fresh"}); err != nil {
			t.Fatal(err)
		}
		if data, err := os.ReadFile(damaged); err != nil || string(data) != "{broken" {
			t.Fatalf("quarantine after retry = (%q, %v)", data, err)
		}
	})
	t.Run("Storage", func(t *testing.T) {
		var st core.Storage
		nsgotest.Start(t, func(cx *core.Scope) core.Node {
			cx.ProvideStorage("tight-quarantine-quota", 120)
			st = cx.Storage()
			return core.View{}
		})
		store := save.NewStorageStore(st, "save")
		raw := strings.Repeat("broken", 14)
		if err := st.SetItem("save.slot.slot", raw); err != nil {
			t.Fatal(err)
		}
		if err := store.Save("slot", playerState{Name: "Fresh"}); !errors.Is(err, save.ErrStorageFull) {
			t.Fatalf("Save = %v, want ErrStorageFull", err)
		}
		if got, ok := st.GetItem("save.slot.slot"); !ok || got != raw {
			t.Fatalf("primary after failed save = (%q, %t)", got, ok)
		}
	})
}
