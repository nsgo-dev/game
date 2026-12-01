package main

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/nsgo-dev/game/pkg/online/accounts"
	"github.com/nsgo-dev/game/pkg/online/accounts/authtoken"
	"github.com/nsgo-dev/game/pkg/online/admin"
	"github.com/nsgo-dev/game/pkg/online/admin/console"
	"github.com/nsgo-dev/game/pkg/online/audit"
	"github.com/nsgo-dev/game/pkg/online/cloudsave"
	"github.com/nsgo-dev/game/pkg/online/leaderboard/selfhost"
)

type endpoints struct {
	Accounts    string `json:"accounts"`
	Cloudsave   string `json:"cloudsave"`
	Leaderboard string `json:"leaderboard"`
	Player      string `json:"player"`
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	listeners := make([]net.Listener, 3)
	for i := range listeners {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			log.Fatal(err)
		}
		listeners[i] = l
		defer l.Close()
	}
	origins := make([]string, len(listeners))
	for i, l := range listeners {
		origins[i] = "http://" + l.Addr().String()
	}
	operators, err := operators()
	if err != nil {
		log.Fatal(err)
	}
	backend, err := newBackend()
	if err != nil {
		log.Fatal(err)
	}
	defer os.RemoveAll(backend.auditDir)
	consoleHandler, err := console.Handler(console.Options{
		Service: console.ServiceAccounts,
		Config: &console.Config{Version: console.Version, Title: "Browser smoke", Services: console.Services{
			Cloudsave: origins[1], Leaderboard: origins[2],
		}},
	})
	if err != nil {
		log.Fatal(err)
	}
	services := []struct {
		name  string
		route []admin.Route
	}{
		{name: "accounts", route: backend.accounts.AdminRoutes()},
		{name: "cloudsave", route: backend.saves.AdminRoutes()},
		{name: "leaderboard", route: backend.boards.AdminRoutes()},
	}
	for i, service := range services {
		allowed := []string(nil)
		var consoleRoute http.Handler
		if i != 0 {
			allowed = []string{origins[0]}
		} else {
			consoleRoute = consoleHandler
		}
		writer, err := audit.Open(audit.Options{Dir: filepath.Join(backend.auditDir, service.name)})
		if err != nil {
			log.Fatal(err)
		}
		defer writer.Close()
		srv, err := admin.New(admin.Options{Service: service.name, Operators: operators, Audit: writer, AuditDir: filepath.Join(backend.auditDir, service.name), AllowedOrigins: allowed, Console: consoleRoute})
		if err != nil {
			log.Fatal(err)
		}
		for _, route := range service.route {
			if err := srv.Handle(route); err != nil {
				log.Fatal(err)
			}
		}
		go func(l net.Listener, srv *admin.Server, name string) {
			h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				srv.ServeHTTP(w, r)
			})
			if err := http.Serve(l, h); err != nil && !errors.Is(err, net.ErrClosed) {
				log.Printf("admin %s: %v", name, err)
			}
		}(listeners[i], srv, service.name)
	}
	data, _ := json.Marshal(endpoints{Accounts: origins[0], Cloudsave: origins[1], Leaderboard: origins[2], Player: backend.player})
	fmt.Println(string(data))
	<-ctx.Done()
}

type smokeBackend struct {
	accounts *accounts.Service
	saves    *cloudsave.Service
	boards   *selfhost.Service
	player   string
	auditDir string
}

func newBackend() (*smokeBackend, error) {
	ctx := context.Background()
	cfg := accounts.DefaultConfig("https://accounts.example.com", "my-game")
	key := ed25519.NewKeyFromSeed(bytes.Repeat([]byte{7}, ed25519.SeedSize))
	accountStore := accounts.NewMemoryStore()
	acc, err := accounts.New(cfg, accounts.Options{Store: accountStore, Key: key})
	if err != nil {
		return nil, err
	}
	creds, err := acc.Register(ctx, "player@example.com", "player password 1")
	if err != nil {
		return nil, err
	}
	verifier, err := authtoken.NewVerifierFor(acc.KeySet(), cloudsave.DefaultConfig().TokenAudience())
	if err != nil {
		return nil, err
	}
	saveCfg := cloudsave.DefaultConfig()
	saves, err := cloudsave.New(saveCfg, cloudsave.Options{Store: cloudsave.NewMemoryStore(), Tokens: verifier})
	if err != nil {
		return nil, err
	}
	for _, data := range []string{"level one", "level two"} {
		if _, err := saves.Save(ctx, creds.AccountID, "main", []byte(data), cloudsave.MatchAny); err != nil {
			return nil, err
		}
	}
	boardCfg, err := selfhost.ParseConfig([]byte("version: 1\nboards:\n  - name: high-score\n    order: descending\n    reset: allTime\n"))
	if err != nil {
		return nil, err
	}
	boards, err := selfhost.New(ctx, boardCfg, selfhost.Options{Store: selfhost.NewMemoryStore()})
	if err != nil {
		return nil, err
	}
	if _, err := boards.Submit(ctx, selfhost.Submission{Board: "high-score", Account: creds.AccountID, Score: 4200}); err != nil {
		return nil, err
	}
	auditDir, err := os.MkdirTemp("", "nsgo-admin-smoke-audit-")
	if err != nil {
		return nil, err
	}
	return &smokeBackend{accounts: acc, saves: saves, boards: boards, player: creds.AccountID, auditDir: auditDir}, nil
}

func operators() (*admin.Operators, error) {
	hash, err := admin.HashPassword("browser smoke password 1", rand.Reader)
	if err != nil {
		return nil, err
	}
	return admin.ParseOperators([]byte("version: 1\noperators:\n  - id: ada\n    role: owner\n    password: " + hash + "\n"))
}
