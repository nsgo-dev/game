//go:build !js && !wasip1

package main

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// serving is a running serve: the player listener's address and the metrics listener's, empty when it has none.
type serving struct {
	addr, metrics string
}

// startServe runs serve with args until the test ends and returns the addresses it logs.
func startServe(t *testing.T, args []string) serving {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	pr, pw := io.Pipe()
	done := make(chan struct{})
	var runErr error
	go func() {
		runErr = run(ctx, args, pw)
		_ = pw.Close()
		close(done)
	}()
	t.Cleanup(func() {
		cancel()
		go func() { _, _ = io.Copy(io.Discard, pr) }()
		<-done
		if runErr != nil {
			t.Errorf("serve after shutdown = %v", runErr)
		}
	})
	var s serving
	sc := bufio.NewScanner(pr)
	for s.addr == "" && sc.Scan() {
		var line struct{ Msg, Addr string }
		if err := json.Unmarshal(sc.Bytes(), &line); err != nil {
			t.Fatalf("log line %q: %v", sc.Text(), err)
		}
		switch line.Msg {
		case "accountsd: serving metrics":
			s.metrics = line.Addr
		case "accountsd: serving":
			s.addr = line.Addr
		}
	}
	if s.addr == "" {
		<-done
		t.Fatalf("serve stopped before it served: %v", runErr)
	}
	go func() { _, _ = io.Copy(io.Discard, pr) }()
	return s
}

func call(t *testing.T, method, url, body string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(data)
}

// setUp writes a configuration, with extra appended, and a signing key, and returns serve's arguments on a new SQLite database.
func setUp(t *testing.T, extra string) []string {
	t.Helper()
	dir := t.TempDir()
	cfg := filepath.Join(dir, "accounts.yaml")
	key := filepath.Join(dir, "key.pem")
	ctx := context.Background()
	if err := run(ctx, []string{"init", "-config", cfg, "-issuer", "https://accounts.example.com", "-audience", "my-game"}, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := run(ctx, []string{"genkey", "-config", cfg, "-key", key, "-keyset", filepath.Join(dir, "keys.yaml")}, io.Discard); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(cfg, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(extra); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return []string{"serve", "-config", cfg, "-key", key, "-sqlite", filepath.Join(dir, "accounts.db"), "-addr", "127.0.0.1:0"}
}

func TestServeExportsHealthAndMetrics(t *testing.T) {
	s := startServe(t, setUp(t, "metrics: 127.0.0.1:0\n"))
	if s.metrics == "" {
		t.Fatal("serve logged no metrics listener")
	}
	if code, body := call(t, http.MethodPost, "http://"+s.addr+"/v1/guest", "{}"); code != http.StatusCreated {
		t.Fatalf("guest sign-in = %d %s", code, body)
	}
	if code, body := call(t, http.MethodPost, "http://"+s.addr+"/v1/signin/email", `{"email":"nobody@example.com","password":"not-the-password"}`); code != http.StatusUnauthorized {
		t.Fatalf("email sign-in with a wrong password = %d %s", code, body)
	}
	for _, p := range []string{"/healthz", "/readyz"} {
		if code, body := call(t, http.MethodGet, "http://"+s.metrics+p, ""); code != http.StatusOK {
			t.Errorf("GET %s = %d %s", p, code, body)
		}
	}
	code, body := call(t, http.MethodGet, "http://"+s.metrics+"/metrics", "")
	if code != http.StatusOK {
		t.Fatalf("GET /metrics = %d", code)
	}
	for _, line := range []string{
		`nsgo_http_requests_total{route="POST /v1/guest",code="201"} 1`,
		`nsgo_http_requests_total{route="POST /v1/signin/email",code="401"} 1`,
		`nsgo_http_request_duration_seconds_count{route="POST /v1/guest"} 1`,
		`nsgo_accounts_signins_total{method="guest"} 1`,
		`nsgo_accounts_signins_total{method="email"} 0`,
		`nsgo_accounts_signin_failures_total{method="email"} 1`,
		`nsgo_accounts_signin_failures_total{method="guest"} 0`,
		`nsgo_accounts_accounts 1`,
		`nsgo_accounts_sessions 1`,
	} {
		if !strings.Contains(body, line+"\n") {
			t.Errorf("/metrics is missing %q:\n%s", line, body)
		}
	}
	// The player listener never carries the probes.
	if code, _ := call(t, http.MethodGet, "http://"+s.addr+"/metrics", ""); code != http.StatusNotFound {
		t.Errorf("GET /metrics on the player listener = %d", code)
	}
}

func TestServeWithoutMetricsServesNoProbes(t *testing.T) {
	s := startServe(t, setUp(t, ""))
	if s.metrics != "" {
		t.Fatalf("serve started a metrics listener at %s without metrics in the configuration", s.metrics)
	}
	for _, p := range []string{"/healthz", "/readyz", "/metrics"} {
		if code, _ := call(t, http.MethodGet, "http://"+s.addr+p, ""); code != http.StatusNotFound {
			t.Errorf("GET %s on the player listener = %d", p, code)
		}
	}
}

func TestServeRefusesAMetricsAddressInUse(t *testing.T) {
	s := startServe(t, setUp(t, "metrics: 127.0.0.1:0\n"))
	args := setUp(t, "metrics: "+s.metrics+"\n")
	if err := run(context.Background(), args, io.Discard); err == nil || !strings.Contains(err.Error(), "metrics") {
		t.Fatalf("serve on a metrics address in use = %v", err)
	}
}
