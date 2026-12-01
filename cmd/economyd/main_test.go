//go:build !js && !wasip1

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/online/accounts/authtoken"
	"github.com/nsgo-dev/game/pkg/online/economy"
)

func TestInitGenkeyAndServe(t *testing.T) {
	dir := t.TempDir()
	cfgPath := filepath.Join(dir, "economy.yaml")
	var out, errBuf bytes.Buffer
	if err := run(context.Background(), []string{"init", "-config", cfgPath}, &out, &errBuf, nil); err != nil {
		t.Fatalf("init: %v", err)
	}
	// Init must not overwrite existing config.
	if err := run(context.Background(), []string{"init", "-config", cfgPath}, &out, &errBuf, nil); err == nil {
		t.Fatal("init overwrote existing file")
	}

	srvKeyPath := filepath.Join(dir, "server.pem")
	out.Reset()
	if err := run(context.Background(), []string{"genkey", "-key", srvKeyPath}, &out, &errBuf, nil); err != nil {
		t.Fatalf("genkey: %v", err)
	}
	if !strings.Contains(out.String(), "serverKeys") {
		t.Fatalf("genkey stdout = %q", out.String())
	}
	srvPEM, err := os.ReadFile(srvKeyPath)
	if err != nil {
		t.Fatal(err)
	}
	srvPriv, err := authtoken.ParsePrivateKey(srvPEM)
	if err != nil {
		t.Fatalf("ParsePrivateKey: %v", err)
	}
	srvSigner, err := authtoken.NewSigner(srvPriv, economy.DefaultServerIssuer, economy.DefaultServerAudience, 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}

	pPriv, err := authtoken.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	pSigner, err := authtoken.NewSigner(pPriv, "https://accounts.example.com", "my-game", 15*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	ksYAML, err := pSigner.KeySet().Marshal()
	if err != nil {
		t.Fatal(err)
	}
	ksPath := filepath.Join(dir, "keys.yaml")
	if err := os.WriteFile(ksPath, ksYAML, 0o644); err != nil {
		t.Fatal(err)
	}

	// Add server key to economy.yaml.
	cfgData, err := os.ReadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := economy.ParseConfig(cfgData)
	if err != nil {
		t.Fatal(err)
	}
	cfg.ServerKeys = srvSigner.KeySet().Keys
	newCfgData, err := cfg.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfgPath, newCfgData, 0o644); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	addrCh := make(chan string, 1)
	errCh := make(chan error, 1)
	dbPath := filepath.Join(dir, "economy.db")
	go func() {
		errCh <- run(ctx, []string{"serve", "-config", cfgPath, "-keyset", ksPath, "-sqlite", dbPath, "-addr", "127.0.0.1:0"}, &out, &errBuf, func(addr string) {
			addrCh <- addr
		})
	}()

	var addr string
	select {
	case addr = <-addrCh:
	case err := <-errCh:
		t.Fatalf("serve exited early: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for economyd")
	}

	srvTok, _, err := srvSigner.IssueFor("node-1", economy.DefaultServerAudience)
	if err != nil {
		t.Fatal(err)
	}
	playerTok, _, err := pSigner.IssueFor("acct-1", economy.DefaultAudience)
	if err != nil {
		t.Fatal(err)
	}

	// Server grants coins.
	body, _ := json.Marshal(map[string]any{"currency": "coins", "amount": 50, "key": "k1"})
	req, _ := http.NewRequest(http.MethodPost, "http://"+addr+"/v1/server/accounts/acct-1/grant", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+srvTok)
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("grant status = %d", resp.StatusCode)
	}

	// Player reads wallet.
	req, _ = http.NewRequest(http.MethodGet, "http://"+addr+"/v1/wallet", nil)
	req.Header.Set("Authorization", "Bearer "+playerTok)
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("wallet status = %d", resp.StatusCode)
	}
	var wallet struct {
		Balances map[string]int64 `json:"balances"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&wallet); err != nil {
		t.Fatal(err)
	}
	if wallet.Balances["coins"] != 50 {
		t.Fatalf("coins = %d, want 50", wallet.Balances["coins"])
	}

	cancel()
	if err := <-errCh; err != nil {
		t.Fatalf("serve shutdown: %v", err)
	}
}

func TestServeRefusesGameServerAudience(t *testing.T) {
	dir := t.TempDir()
	pPriv, _ := authtoken.GenerateKey(nil)
	pSigner, _ := authtoken.NewSigner(pPriv, "https://accounts.example.com", "economy", 15*time.Minute)
	ksYAML, _ := pSigner.KeySet().Marshal()
	ksPath := filepath.Join(dir, "keys.yaml")
	_ = os.WriteFile(ksPath, ksYAML, 0o644)

	cfgPath := filepath.Join(dir, "economy.yaml")
	cfgData, _ := economy.DefaultConfig().Marshal()
	_ = os.WriteFile(cfgPath, cfgData, 0o644)

	var out, errBuf bytes.Buffer
	err := run(context.Background(), []string{"serve", "-config", cfgPath, "-keyset", ksPath, "-sqlite", ":memory:", "-addr", "127.0.0.1:0"}, &out, &errBuf, nil)
	if err == nil || !strings.Contains(err.Error(), "game servers' audience") {
		t.Fatalf("serve with matching game server audience = %v", err)
	}
}
