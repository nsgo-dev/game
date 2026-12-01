//go:build !js && !wasip1

// Command economyd is experimental: its command-line interface may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Command economyd runs the economy wallet and inventory service as a standalone HTTP server, with server-owned records in SQLite or Postgres.
//
//	economyd init   -config economy.yaml
//	economyd genkey -key server.pem
//	economyd serve  -config economy.yaml -keyset keys.yaml -sqlite economy.db -addr :8083
//	ECONOMY_POSTGRES_DSN=postgres://... economyd serve -config economy.yaml -keyset keys.yaml -postgres
//
// init writes a starter configuration. genkey writes an Ed25519 private key for game servers or backend services to sign tokens for Config.ServerTokenAudience ("economy-server" by default) and prints the serverKeys entry for economy.yaml. serve runs the service until SIGINT or SIGTERM, verifying player tokens against the account service key set (Config.TokenAudience, "economy" by default) and refusing to start if either audience matches the key set's game-server audience.
//
// With metrics set in the configuration, serve also answers GET /healthz, GET /readyz and GET /metrics on that address. With an admin: block, serve runs the operator admin listener (package admin) with economy.Service.AdminRoutes.
package main

import (
	"context"
	"crypto/ed25519"
	"database/sql"
	"encoding/base64"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/nsgo-dev/game/pkg/online/accounts/authtoken"
	"github.com/nsgo-dev/game/pkg/online/admin"
	"github.com/nsgo-dev/game/pkg/online/admin/console"
	"github.com/nsgo-dev/game/pkg/online/economy"
	"github.com/nsgo-dev/game/pkg/online/economy/pgstore"
	"github.com/nsgo-dev/game/pkg/online/economy/sqlitestore"
	"github.com/nsgo-dev/game/pkg/online/economy/sqlstore"
	"github.com/nsgo-dev/game/pkg/online/servicehealth"
)

const dsnEnv = "ECONOMY_POSTGRES_DSN"

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Args[1:], os.Stdout, os.Stderr, nil); err != nil {
		fmt.Fprintln(os.Stderr, "economyd:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer, ready func(addr string)) error {
	if len(args) == 0 {
		return errors.New("usage: economyd init|genkey|serve [flags]")
	}
	switch args[0] {
	case "init":
		return runInit(args[1:], stderr)
	case "genkey":
		return runGenkey(args[1:], stdout, stderr)
	case "serve":
		return runServe(ctx, args[1:], stderr, ready)
	}
	return fmt.Errorf("unknown command %q: want init, genkey or serve", args[0])
}

func newFlags(name string, stderr io.Writer) *flag.FlagSet {
	fl := flag.NewFlagSet("economyd "+name, flag.ContinueOnError)
	fl.SetOutput(stderr)
	return fl
}

func runInit(args []string, stderr io.Writer) error {
	fl := newFlags("init", stderr)
	configPath := fl.String("config", "economy.yaml", "configuration file to write")
	if err := fl.Parse(args); err != nil {
		return err
	}
	data, err := economy.DefaultConfig().Marshal()
	if err != nil {
		return err
	}
	return writeNew(*configPath, data, 0o644)
}

func runGenkey(args []string, stdout, stderr io.Writer) error {
	fl := newFlags("genkey", stderr)
	keyPath := fl.String("key", "server.pem", "private key file to write; it must not exist")
	if err := fl.Parse(args); err != nil {
		return err
	}
	key, err := authtoken.GenerateKey(nil)
	if err != nil {
		return err
	}
	pemData, err := authtoken.MarshalPrivateKey(key)
	if err != nil {
		return err
	}
	if err := writeNew(*keyPath, pemData, 0o600); err != nil {
		return err
	}
	pub := key.Public().(ed25519.PublicKey)
	_, err = fmt.Fprintf(stdout, "# Add to serverKeys in economy.yaml:\n  - id: %s\n    key: %s\n", authtoken.KeyID(pub), base64.StdEncoding.EncodeToString(pub))
	return err
}

func runServe(ctx context.Context, args []string, stderr io.Writer, ready func(string)) error {
	fl := newFlags("serve", stderr)
	configPath := fl.String("config", "economy.yaml", "configuration file")
	keySetPath := fl.String("keyset", "keys.yaml", "account service key set file for verifying player tokens")
	serverKeySetPath := fl.String("server-keyset", "", "optional key set file for verifying server/service tokens (overrides serverKeys in config)")
	sqlitePath := fl.String("sqlite", "", "SQLite database file")
	usePostgres := fl.Bool("postgres", false, "use the Postgres database in $"+dsnEnv)
	addr := fl.String("addr", ":8083", "address to listen on")
	if err := fl.Parse(args); err != nil {
		return err
	}
	data, err := os.ReadFile(*configPath)
	if err != nil {
		return err
	}
	cfg, err := economy.ParseConfig(data)
	if err != nil {
		return fmt.Errorf("%s: %w", *configPath, err)
	}
	ksData, err := os.ReadFile(*keySetPath)
	if err != nil {
		return err
	}
	ks, err := authtoken.ParseKeySet(ksData)
	if err != nil {
		return fmt.Errorf("%s: %w", *keySetPath, err)
	}
	audience := cfg.TokenAudience()
	if audience == ks.Audience {
		return fmt.Errorf("%s: audience %q is the game servers' audience in %s; set audience to one the account service lists in its audiences, such as %q", *configPath, audience, *keySetPath, economy.DefaultAudience)
	}
	serverAudience := cfg.ServerTokenAudience()
	if serverAudience == ks.Audience {
		return fmt.Errorf("%s: serverAudience %q must differ from the game servers' audience in %s", *configPath, serverAudience, *keySetPath)
	}
	playerVerifier, err := authtoken.NewVerifierFor(ks, audience)
	if err != nil {
		return fmt.Errorf("%s: %w", *keySetPath, err)
	}
	var serverVerifier *authtoken.Verifier
	if *serverKeySetPath != "" {
		sksData, err := os.ReadFile(*serverKeySetPath)
		if err != nil {
			return err
		}
		sks, err := authtoken.ParseKeySet(sksData)
		if err != nil {
			return fmt.Errorf("%s: %w", *serverKeySetPath, err)
		}
		serverVerifier, err = authtoken.NewVerifierFor(sks, serverAudience)
		if err != nil {
			return fmt.Errorf("%s: %w", *serverKeySetPath, err)
		}
	}

	var store *sqlstore.Store
	switch {
	case *sqlitePath != "" && *usePostgres:
		return errors.New("choose -sqlite or -postgres, not both")
	case *sqlitePath != "":
		store, err = sqlitestore.Open(ctx, *sqlitePath)
	case *usePostgres:
		dsn := os.Getenv(dsnEnv)
		if dsn == "" {
			return fmt.Errorf("-postgres needs $%s", dsnEnv)
		}
		store, err = pgstore.Open(ctx, dsn)
	default:
		return errors.New("choose a database with -sqlite or -postgres")
	}
	if err != nil {
		return err
	}
	defer func() { _ = store.Close() }()

	probe := store.DB()
	if (cfg.Metrics != "" || cfg.Admin != nil) && *sqlitePath != "" && *sqlitePath != ":memory:" {
		reader, err := sqlitestore.OpenReader(ctx, *sqlitePath)
		if err != nil {
			return fmt.Errorf("metrics: %w", err)
		}
		defer func() { _ = reader.Close() }()
		probe = reader
	}

	log := slog.New(slog.NewJSONHandler(stderr, nil))
	svc, err := newService(cfg, store, playerVerifier, serverVerifier, probe, log)
	if err != nil {
		return err
	}
	requests := new(servicehealth.Requests)
	errorLog := slog.NewLogLogger(log.Handler(), slog.LevelWarn)
	health := newHealth(probe, requests, log)
	adm, err := startAdmin(ctx, cfg.Admin, *configPath, *addr, ks, svc.AdminRoutes(), health, log)
	if err != nil {
		return err
	}
	srv := &http.Server{
		Handler:           requests.Wrap(svc.Handler()),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          errorLog,
	}
	ln, err := new(net.ListenConfig).Listen(ctx, "tcp", *addr)
	if err != nil {
		if adm != nil {
			_ = adm.Shutdown(context.Background())
		}
		return err
	}
	errc := make(chan error, 2)
	var metrics *servicehealth.Server
	if cfg.Metrics != "" {
		if metrics, err = servicehealth.Listen(ctx, cfg.Metrics, health, errorLog); err != nil {
			_ = ln.Close()
			if adm != nil {
				_ = adm.Shutdown(context.Background())
			}
			return fmt.Errorf("metrics: %w", err)
		}
		go func() { errc <- metrics.Serve() }()
		log.Info("economyd: serving metrics", "addr", metrics.Addr())
		if !servicehealth.Loopback(cfg.Metrics) {
			log.Warn("economyd: the metrics listener is reachable beyond localhost; keep it off the public proxy", "addr", cfg.Metrics)
		}
	}
	go func() { errc <- srv.Serve(ln) }()
	log.Info("economyd: serving", "addr", ln.Addr().String(), "currencies", len(cfg.Currencies), "items", len(cfg.Items))
	if ready != nil {
		ready(ln.Addr().String())
	}
	return waitAndShutdown(ctx, srv, metrics, errc, adm)
}

func newService(cfg economy.Config, store *sqlstore.Store, playerVerifier, serverVerifier *authtoken.Verifier, probe *sql.DB, log *slog.Logger) (*economy.Service, error) {
	return economy.New(cfg, economy.Options{
		Store:        store,
		Tokens:       playerVerifier,
		ServerTokens: serverVerifier,
		Logger:       log,
		Stats: func(ctx context.Context) (economy.Stats, error) {
			return sqlstore.ReadStats(ctx, probe)
		},
	})
}

func startAdmin(ctx context.Context, c *admin.Config, configPath, playerAddr string, ks *authtoken.KeySet, routes []admin.Route, health admin.HealthSource, log *slog.Logger) (*admin.Listener, error) {
	if c == nil {
		return nil, nil
	}
	if c.Addr == playerAddr {
		return nil, fmt.Errorf("%s: admin.addr %s is the player-facing -addr; give the admin listener an address of its own", configPath, playerAddr)
	}
	tokens, err := authtoken.NewVerifierFor(ks, authtoken.AdminAudience)
	if err != nil {
		return nil, err
	}
	l, err := admin.Listen(ctx, *c, filepath.Dir(configPath), admin.ListenOptions{
		Service: "economy",
		Tokens:  tokens,
		Routes:  routes,
		Logger:  log,
		Health:  health,
		Console: console.Serve,
	})
	if err != nil {
		return nil, fmt.Errorf("%s: admin: %w", configPath, err)
	}
	return l, nil
}

func waitAndShutdown(ctx context.Context, srv *http.Server, metrics *servicehealth.Server, errc <-chan error, adm *admin.Listener) error {
	var adminErr <-chan error
	if adm != nil {
		adminErr = adm.Err()
	}
	var serveErr error
	select {
	case serveErr = <-errc:
	case serveErr = <-adminErr:
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if metrics != nil {
		_ = metrics.Shutdown(shutdown)
	}
	err := srv.Shutdown(shutdown)
	if adm != nil {
		err = errors.Join(err, adm.Shutdown(shutdown))
	}
	if serveErr != nil {
		return serveErr
	}
	return err
}

func writeNew(path string, data []byte, perm fs.FileMode) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
