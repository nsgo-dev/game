//go:build !js && !wasip1

package main

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/online/accounts/authtoken"
)

func TestAdminTokenIsForTheAdminAudience(t *testing.T) {
	dir := t.TempDir()
	cfg, key, keys := filepath.Join(dir, "accounts.yaml"), filepath.Join(dir, "key.pem"), filepath.Join(dir, "keys.yaml")
	ctx := context.Background()
	if err := run(ctx, []string{"init", "-config", cfg, "-issuer", "https://accounts.example.com", "-audience", "my-game"}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := run(ctx, []string{"genkey", "-config", cfg, "-key", key, "-keyset", keys}, io.Discard); err != nil {
		t.Fatal(err)
	}
	ops := filepath.Join(dir, "operators.yaml")
	if err := os.WriteFile(ops, []byte("version: 1\noperators:\n  - id: ci\n    role: viewer\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// Without an admin block, the operator is checked against -operators, which is then required.
	if err := runAdminToken([]string{"-config", cfg, "-key", key, "-operator", "ci"}, io.Discard, io.Discard); err == nil || !strings.Contains(err.Error(), "-operators") {
		t.Errorf("no admin block and no -operators: %v", err)
	}
	if err := runAdminToken([]string{"-config", cfg, "-key", key, "-operators", ops, "-operator", "ghost"}, io.Discard, io.Discard); err == nil || !strings.Contains(err.Error(), "ghost") {
		t.Errorf("-operators without the operator: %v", err)
	}
	var out bytes.Buffer
	if err := runAdminToken([]string{"-config", cfg, "-key", key, "-operators", ops, "-operator", "ci", "-ttl", "2h"}, &out, io.Discard); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(keys)
	if err != nil {
		t.Fatal(err)
	}
	ks, err := authtoken.ParseKeySet(data)
	if err != nil {
		t.Fatal(err)
	}
	tok := strings.TrimSpace(out.String())
	v, err := authtoken.NewVerifierFor(ks, authtoken.AdminAudience)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := v.Verify(tok)
	if err != nil || claims.Subject != "op:ci" || claims.Expires.Sub(claims.IssuedAt).Hours() != 2 {
		t.Fatalf("claims %+v, %v", claims, err)
	}
	game, err := authtoken.NewVerifier(ks)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := game.Verify(tok); err == nil {
		t.Error("a game server accepted an operator token")
	}

	for _, args := range [][]string{
		{"-config", cfg, "-key", key},
		{"-config", cfg, "-key", key, "-operators", ops, "-operator", "ci", "-ttl", "30s"},
		{"-config", cfg, "-key", key, "-operators", ops, "-operator", "ci", "-ttl", "721h"},
	} {
		if err := runAdminToken(args, io.Discard, io.Discard); err == nil {
			t.Errorf("%v accepted", args)
		}
	}

	// With an admin block, the operator must be in its operators file.
	data, err = os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, "admin:\n  addr: 127.0.0.1:9090\n  operators: operators.yaml\n  audit: audit\n"...)
	if err := os.WriteFile(cfg, data, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := runAdminToken([]string{"-config", cfg, "-key", key, "-operator", "ci"}, io.Discard, io.Discard); err != nil {
		t.Errorf("listed operator: %v", err)
	}
	if err := runAdminToken([]string{"-config", cfg, "-key", key, "-operator", "ghost"}, io.Discard, io.Discard); err == nil || !strings.Contains(err.Error(), "ghost") {
		t.Errorf("unlisted operator: %v", err)
	}
}
