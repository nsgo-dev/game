package gamecli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRemoteConfigCLIKeygenSignCheckAndDiff(t *testing.T) {
	dir := t.TempDir()
	keyPath := filepath.Join(dir, "signing.pem")

	// 1. keygen writes PEM file and outputs key_id + public_key.
	a, stdout, stderr := newTestApp(t)
	if code := run([]string{"remoteconfig", "keygen", "-out", keyPath}, a); code != 0 {
		t.Fatalf("keygen exit %d: %s", code, stderr)
	}
	var pubKey string
	for line := range strings.SplitSeq(stdout.String(), "\n") {
		if after, ok := strings.CutPrefix(line, "public_key: "); ok {
			pubKey = strings.TrimSpace(after)
		}
	}
	if pubKey == "" {
		t.Fatalf("keygen did not print public_key:\n%s", stdout)
	}

	// 2. check unsigned file succeeds without -verify and fails with -verify.
	cfgV1 := filepath.Join(dir, "v1.yaml")
	rawV1 := []byte(`version: 1
serial: 1
keys:
  - name: starter_price
    type: int
    default: 499
experiments:
  - id: holiday
    salt: holiday-2026
    event: winter-2026
    variants:
      - id: control
        weight: 5000
      - id: sale
        weight: 5000
        values:
          starter_price: 299
`)
	if err := os.WriteFile(cfgV1, rawV1, 0o644); err != nil {
		t.Fatal(err)
	}

	a, stdout, stderr = newTestApp(t)
	if code := run([]string{"remoteconfig", "check", cfgV1}, a); code != 0 {
		t.Fatalf("check unsigned exit %d: %s", code, stderr)
	}
	if !strings.Contains(stdout.String(), "signature=unsigned") {
		t.Errorf("check output = %q, want signature=unsigned", stdout)
	}

	a, _, _ = newTestApp(t)
	if code := run([]string{"remoteconfig", "check", "-verify", "-key", pubKey, cfgV1}, a); code == 0 {
		t.Fatal("check -verify accepted unsigned file")
	}

	// 3. check -schedule validates experiment event windows.
	schedPath := filepath.Join(dir, "schedule.yaml")
	if err := os.WriteFile(schedPath, []byte("version: 1\nevents:\n  - id: winter-2026\n    start: 2026-12-01T00:00:00Z\n    end: 2026-12-31T00:00:00Z\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a, _, stderr = newTestApp(t)
	if code := run([]string{"remoteconfig", "check", "-schedule", schedPath, cfgV1}, a); code != 0 {
		t.Fatalf("check -schedule valid exit %d: %s", code, stderr)
	}

	// 4. sign writes a signed file that check -verify accepts.
	signedV1 := filepath.Join(dir, "v1.signed.yaml")
	a, stdout, stderr = newTestApp(t)
	if code := run([]string{"remoteconfig", "sign", "-key", keyPath, "-serial", "2", "-out", signedV1, cfgV1}, a); code != 0 {
		t.Fatalf("sign exit %d: %s", code, stderr)
	}
	if !strings.Contains(stdout.String(), "serial=2") {
		t.Errorf("sign output = %q, want serial=2", stdout)
	}

	a, stdout, stderr = newTestApp(t)
	if code := run([]string{"remoteconfig", "check", "-key", pubKey, signedV1}, a); code != 0 {
		t.Fatalf("check signed exit %d: %s", code, stderr)
	}
	if !strings.Contains(stdout.String(), "signature=verified") {
		t.Errorf("check signed output = %q, want signature=verified", stdout)
	}

	// Tampered signed file fails check -key.
	tamperedBytes, err := os.ReadFile(signedV1)
	if err != nil {
		t.Fatal(err)
	}
	tamperedPath := filepath.Join(dir, "v1.tampered.yaml")
	if err := os.WriteFile(tamperedPath, []byte(strings.Replace(string(tamperedBytes), "499", "1", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	a, _, _ = newTestApp(t)
	if code := run([]string{"remoteconfig", "check", "-key", pubKey, tamperedPath}, a); code == 0 {
		t.Fatal("check -key accepted tampered file")
	}

	// 5. diff compares v1.yaml and v1.signed.yaml (serial changed from 1 -> 2).
	a, stdout, stderr = newTestApp(t)
	if code := run([]string{"remoteconfig", "diff", cfgV1, signedV1}, a); code != 0 {
		t.Fatalf("diff exit %d: %s", code, stderr)
	}
	if !strings.Contains(stdout.String(), "~ serial: 1 -> 2") {
		t.Errorf("diff output = %q, want serial change", stdout)
	}
}
