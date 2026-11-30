package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/nsgotest"

	"github.com/nsgo-dev/game/pkg/online/accounts"
	"github.com/nsgo-dev/game/pkg/online/accounts/authtoken"
	"github.com/nsgo-dev/game/pkg/online/admin"
	"github.com/nsgo-dev/game/pkg/online/admin/console"
	"github.com/nsgo-dev/game/pkg/online/audit"
	"github.com/nsgo-dev/game/pkg/online/cloudsave"
)

func TestMain(m *testing.M) { nsgotest.Main(m) }

// The origins of the two admin listeners the smoke test runs: the account service's, which serves the console, and the cloud save service's, which the console calls across origins.
const (
	accountsOrigin  = "http://accounts.admin.test"
	cloudsaveOrigin = "http://cloudsave.admin.test"
)

const (
	operatorPassword = "operator password 1"
	playerEmail      = "player@example.com"
)

// listeners routes the console's requests to in-process admin servers by host, as a browser on accountsOrigin sends them: with that Origin, so the servers' CSRF and CORS checks run as they do for the page.
type listeners map[string]http.Handler

func (l listeners) RoundTrip(req *http.Request) (*http.Response, error) {
	h, ok := l[req.URL.Host]
	if !ok {
		return nil, &apiError{Status: http.StatusBadGateway, Code: "no listener for " + req.URL.Host}
	}
	in := req.Clone(req.Context())
	in.Host = req.URL.Host
	in.RequestURI = req.URL.RequestURI()
	in.RemoteAddr = "192.0.2.10:40000"
	in.Header.Set("Origin", accountsOrigin)
	if in.Body == nil {
		in.Body = http.NoBody
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, in)
	resp := rec.Result()
	resp.Request = req
	return resp, nil
}

// smokeBackend is the account and cloud save services with their admin servers, an operator, a player with an account and two versions of a save, and the audit directories.
type smokeBackend struct {
	accounts     *accounts.MemoryStore
	saves        *cloudsave.Service
	accountAudit string
	saveAudit    string
	player       string
}

func newSmokeBackend(t *testing.T) (*smokeBackend, listeners) {
	t.Helper()
	ctx := context.Background()
	dir := t.TempDir()
	hash, err := admin.HashPassword(operatorPassword, rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	ops, err := admin.ParseOperators([]byte("version: 1\noperators:\n  - id: ada\n    role: owner\n    password: " + hash + "\n"))
	if err != nil {
		t.Fatal(err)
	}

	cfg, err := accounts.ParseConfig([]byte("version: 1\nissuer: https://accounts.example.com\naudience: my-game\ntokenTTL: 15m\npassword:\n  minLength: 10\n  argon2id:\n    time: 1\n    memoryKiB: 64\n    threads: 1\n"))
	if err != nil {
		t.Fatal(err)
	}
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{7}, ed25519.SeedSize))
	accountStore := accounts.NewMemoryStore()
	acc, err := accounts.New(cfg, accounts.Options{Store: accountStore, Key: key})
	if err != nil {
		t.Fatal(err)
	}
	creds, err := acc.Register(ctx, playerEmail, "player password 1")
	if err != nil {
		t.Fatal(err)
	}

	verifier, err := authtoken.NewVerifierFor(acc.KeySet(), cloudsave.DefaultConfig().TokenAudience())
	if err != nil {
		t.Fatal(err)
	}
	store := cloudsave.NewMemoryStore()
	saves, err := cloudsave.New(cloudsave.DefaultConfig(), cloudsave.Options{Store: store, Tokens: verifier, Stats: func(context.Context) (cloudsave.Stats, error) {
		return cloudsave.Stats{Accounts: 1, Slots: 1, Bytes: 9}, nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	for _, data := range []string{"level one", "level two"} {
		if _, err := saves.Save(ctx, creds.AccountID, "main", []byte(data), cloudsave.MatchAny); err != nil {
			t.Fatal(err)
		}
	}

	b := &smokeBackend{accounts: accountStore, saves: saves, accountAudit: filepath.Join(dir, "audit-accounts"), saveAudit: filepath.Join(dir, "audit-cloudsave"), player: creds.AccountID}
	consoleHandler, err := console.Handler(console.Options{Service: console.ServiceAccounts, Config: &console.Config{Version: console.Version, Title: "Smoke Test", Services: console.Services{Cloudsave: cloudsaveOrigin}}})
	if err != nil {
		t.Fatal(err)
	}
	newServer := func(service, auditDir string, routes []admin.Route, origins []string, consoleHandler http.Handler) http.Handler {
		w, err := audit.Open(audit.Options{Dir: auditDir})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = w.Close() })
		srv, err := admin.New(admin.Options{Service: service, Operators: ops, Audit: w, AuditDir: auditDir, AllowedOrigins: origins, Console: consoleHandler})
		if err != nil {
			t.Fatal(err)
		}
		for _, rt := range routes {
			if err := srv.Handle(rt); err != nil {
				t.Fatal(err)
			}
		}
		return srv
	}
	return b, listeners{
		"accounts.admin.test":  newServer("accounts", b.accountAudit, acc.AdminRoutes(), nil, consoleHandler),
		"cloudsave.admin.test": newServer("cloudsave", b.saveAudit, saves.AdminRoutes(), []string{accountsOrigin}, nil),
	}
}

// auditHolds reports whether the audit log in dir has a line holding every one of parts.
func auditHolds(dir string, parts ...string) bool {
	files, _ := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		for line := range strings.SplitSeq(string(data), "\n") {
			all := line != ""
			for _, p := range parts {
				all = all && strings.Contains(line, p)
			}
			if all {
				return true
			}
		}
	}
	return false
}

// TestSmokeSignInSuspendAuditRestore drives the console as an operator does against the real admin servers of the account and cloud save services: it signs in to both, finds the seeded player, suspends it with a reason, sees the suspension's audit record, and restores an earlier version of the player's save.
func TestSmokeSignInSuspendAuditRestore(t *testing.T) {
	b, routes := newSmokeBackend(t)
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	httpClient = &http.Client{Transport: routes, Jar: jar, Timeout: requestTimeout}
	pageOrigin = accountsOrigin
	t.Cleanup(func() {
		httpClient = &http.Client{Timeout: requestTimeout}
		pageOrigin = ""
	})
	const wait = 20 * time.Second

	app := nsgotest.Start(t, Root, nsgotest.Size(1280, 900))
	app.WaitFor("id:operator", wait)
	app.Type("id:operator", "ada")
	app.Type("id:password", operatorPassword)
	app.Press("id:signin")
	// The console signs in to both listeners; the cloud save page shows once the second session is open.
	app.WaitFor("id:nav-saves", wait)

	// Search for the seeded player and suspend it.
	app.Press("id:nav-players")
	app.Type("id:search", "player@")
	app.Press("id:search-button")
	app.WaitFor("id:open-"+b.player, wait)
	app.Press("id:open-" + b.player)
	app.WaitFor("id:suspend", wait)
	app.Press("id:suspend")
	app.WaitFor("id:confirm-reason", wait)
	app.Type("id:confirm-reason", "chargeback fraud report 42")
	app.Press("id:confirm")
	app.WaitFor("id:unsuspend", wait)
	if got := app.Find("id:suspension").Text; got != "Suspended" {
		t.Fatalf("suspension = %q, want Suspended", got)
	}
	if acct, err := b.accounts.Account(context.Background(), b.player); err != nil || acct.Suspension == nil {
		t.Fatalf("the account service holds no suspension for %s: %+v, %v", b.player, acct, err)
	}

	// The audit log page shows the suspension with its reason.
	app.WaitUntil(wait, func() bool { return auditHolds(b.accountAudit, `"accounts.suspend"`, "chargeback fraud report 42") })
	app.Press("id:nav-audit")
	app.WaitFor("text:/suspend reason=chargeback fraud report 42 /", wait)

	// Restore the first version of the player's save; the slot's newest version holds its bytes again.
	app.Press("id:nav-saves")
	app.Type("id:save-account", b.player)
	app.Press("id:save-open")
	app.WaitFor("id:slot-main", wait)
	app.Press("id:slot-main")
	app.WaitFor("id:restore-1", wait)
	app.Press("id:restore-1")
	app.Type("id:confirm-reason", "player lost progress, ticket 7")
	app.Press("id:confirm")
	app.WaitFor("text:Restored version 1 of main as version 3.", wait)
	v, err := b.saves.Load(context.Background(), b.player, "main")
	if err != nil || string(v.Data) != "level one" || v.Number != 3 {
		t.Fatalf("slot main after the restore = %q version %d, %v; want level one as version 3", v.Data, v.Number, err)
	}
	app.WaitUntil(wait, func() bool {
		return auditHolds(b.saveAudit, `"cloudsave.restore"`, "player lost progress, ticket 7")
	})
}
