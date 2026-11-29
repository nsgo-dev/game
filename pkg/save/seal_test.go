package save

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func sealOpts(bind string) Option {
	return WithSeal(SealOptions{Key: func() ([]byte, error) { return []byte("test secret"), nil }, Bind: bind})
}
func TestSealDetectsEditedDataAndBind(t *testing.T) {
	dir := t.TempDir()
	s := NewFileStore(dir, sealOpts("acct-a"))
	if err := s.Save("slot", map[string]int{"coins": 1}); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "slot.json")
	raw, _ := os.ReadFile(p)
	var env map[string]any
	_ = json.Unmarshal(raw, &env)
	env["data"] = map[string]int{"coins": 999}
	raw, _ = json.Marshal(env)
	_ = os.WriteFile(p, raw, 0600)
	var out map[string]int
	if err := s.Load("slot", &out); !errors.Is(err, ErrTampered) || !errors.Is(err, ErrCorrupt) {
		t.Fatalf("edited err=%v", err)
	}
}

func TestSealDetectsEditedVersionAndRecoversBackup(t *testing.T) {
	dir := t.TempDir()
	s := NewFileStore(dir, sealOpts("acct-a"))
	if err := s.Save("slot", map[string]int{"coins": 1}); err != nil {
		t.Fatal(err)
	}
	if err := s.Save("slot", map[string]int{"coins": 2}); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "slot.json")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var env map[string]any
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	env["version"] = float64(2)
	if raw, err = json.Marshal(env); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	var out map[string]int
	if err := s.Load("slot", &out); err != nil || out["coins"] != 1 {
		t.Fatalf("backup load=%v %#v", err, out)
	}
}

func TestSealReportLoadsAndCallsHook(t *testing.T) {
	dir := t.TempDir()
	var reported error
	s := NewFileStore(dir, WithSeal(SealOptions{Key: func() ([]byte, error) { return []byte("test secret"), nil }, OnMismatch: SealReport, Report: func(err error) { reported = err }}))
	if err := s.Save("slot", map[string]int{"coins": 3}); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "slot.json")
	raw, _ := os.ReadFile(p)
	var env map[string]any
	_ = json.Unmarshal(raw, &env)
	env["data"] = map[string]int{"coins": 4}
	raw, _ = json.Marshal(env)
	_ = os.WriteFile(p, raw, 0o600)
	var out map[string]int
	if err := s.Load("slot", &out); err != nil || out["coins"] != 4 {
		t.Fatalf("report load=%v %#v", err, out)
	}
	if !errors.Is(reported, ErrTampered) || !errors.Is(reported, ErrCorrupt) {
		t.Fatalf("reported=%v", reported)
	}
}
func TestSealRoundTripAndBind(t *testing.T) {
	dir := t.TempDir()
	s := NewFileStore(dir, sealOpts("acct-a"))
	if err := s.Save("slot", map[string]int{"coins": 2}); err != nil {
		t.Fatal(err)
	}
	var out map[string]int
	if err := s.Load("slot", &out); err != nil || out["coins"] != 2 {
		t.Fatalf("load=%v %#v", err, out)
	}
	wrong := NewFileStore(dir, sealOpts("acct-b"))
	if err := wrong.Load("slot", &out); !errors.Is(err, ErrTampered) {
		t.Fatalf("bind err=%v", err)
	}
}

func TestSealUpgradesUnsealedAndMigrationKeepsSealValid(t *testing.T) {
	dir := t.TempDir()
	legacy := NewFileStore(dir)
	if err := legacy.Save("slot", map[string]int{"coins": 5}); err != nil {
		t.Fatal(err)
	}
	migrate := func(raw json.RawMessage) (json.RawMessage, error) { return json.RawMessage(`{"coins":6}`), nil }
	s := NewFileStore(dir, WithSeal(SealOptions{Key: func() ([]byte, error) { return []byte("test secret"), nil }, Bind: "acct-a", AcceptUnsealed: true}), WithVersion(2), WithMigration(1, migrate))
	var out map[string]int
	if err := s.Load("slot", &out); err != nil || out["coins"] != 6 {
		t.Fatalf("migration load=%v %#v", err, out)
	}
	if err := s.Save("slot", out); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "slot.json"))
	if !bytes.Contains(raw, []byte(`"seal":"hmac-sha256:`)) {
		t.Fatalf("upgraded envelope has no seal: %s", raw)
	}
	var again map[string]int
	if err := s.Load("slot", &again); err != nil || again["coins"] != 6 {
		t.Fatalf("sealed migration reload=%v %#v", err, again)
	}
}

func TestSealOutputIsDeterministic(t *testing.T) {
	key := func() ([]byte, error) { return []byte("test secret"), nil }
	dir1, dir2 := t.TempDir(), t.TempDir()
	first := NewFileStore(dir1, WithSeal(SealOptions{Key: key, Bind: "acct-a"}))
	second := NewFileStore(dir2, WithSeal(SealOptions{Key: key, Bind: "acct-a"}))
	value := map[string]any{"coins": 7, "name": "Hero"}
	if err := first.Save("slot", value); err != nil {
		t.Fatal(err)
	}
	if err := second.Save("slot", value); err != nil {
		t.Fatal(err)
	}
	a, _ := os.ReadFile(filepath.Join(dir1, "slot.json"))
	b, _ := os.ReadFile(filepath.Join(dir2, "slot.json"))
	if !bytes.Equal(a, b) {
		t.Fatalf("sealed output differs:\n%s\n%s", a, b)
	}
}

func TestSealRefusesStrippedSealUnlessUnsealedAccepted(t *testing.T) {
	dir := t.TempDir()
	s := NewFileStore(dir, sealOpts("acct-a"))
	if err := s.Save("slot", map[string]int{"coins": 1}); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "slot.json")
	raw, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var env map[string]any
	if err := json.Unmarshal(raw, &env); err != nil {
		t.Fatal(err)
	}
	delete(env, "seal")
	env["data"] = map[string]int{"coins": 999}
	if raw, err = json.Marshal(env); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	var out map[string]int
	if err := s.Load("slot", &out); !errors.Is(err, ErrTampered) || !errors.Is(err, ErrCorrupt) {
		t.Fatalf("stripped seal Load err = %v, want ErrTampered", err)
	}
	upgrading := NewFileStore(dir, WithSeal(SealOptions{Key: func() ([]byte, error) { return []byte("test secret"), nil }, Bind: "acct-a", AcceptUnsealed: true}))
	if err := upgrading.Load("slot", &out); err != nil || out["coins"] != 999 {
		t.Fatalf("AcceptUnsealed Load = (%v, %v), want the unsealed copy", out, err)
	}
}
