// Package servicehealth is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package servicehealth serves the deployment endpoints of an online service: GET /healthz for liveness, GET /readyz for readiness (a database ping) and GET /metrics in the Prometheus text format. The game server's gameserver.Health and the accountsd, cloudsaved and leaderboardd daemons serve their endpoints through it.
//
// A Health holds the readiness check and the collectors that write /metrics; Requests counts a handler's requests by route and status and times them. Mount a Health on its own listener, never on the one players reach, with Register or as a handler of its own.
package servicehealth

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// DefaultReadyTimeout bounds one readiness check when Health.ReadyTimeout is 0.
const DefaultReadyTimeout = 2 * time.Second

// Collector writes complete series in the Prometheus text format to w: each series' # HELP and # TYPE lines and its samples. It runs on every scrape of /metrics, from the HTTP handler, so it must be safe to call while the service runs; ctx ends with the scrape.
type Collector func(ctx context.Context, w io.Writer)

// Health serves a service's deployment endpoints:
//
//	GET /healthz  200 while the process is alive
//	GET /readyz   200 when Ready returns nil, else 503
//	GET /metrics  the series every collector writes, in the order they were added
//
// The zero Health is always ready and exports no series. Its methods are safe for concurrent use.
type Health struct {
	// Ready reports nil when the service can serve requests, such as when its database answers a ping (sql.DB.PingContext); nil is always ready.
	Ready func(ctx context.Context) error
	// ReadyTimeout bounds one call of Ready; 0 means DefaultReadyTimeout. A check that runs past it reports not ready.
	ReadyTimeout time.Duration

	mu         sync.Mutex
	collectors []Collector
}

// New returns a Health whose readiness is ready.
func New(ready func(ctx context.Context) error) *Health {
	return &Health{Ready: ready}
}

// AddCollector appends c to /metrics. A nil c is ignored.
func (h *Health) AddCollector(c Collector) {
	if c == nil {
		return
	}
	h.mu.Lock()
	h.collectors = append(h.collectors, c)
	h.mu.Unlock()
}

// WriteMetrics runs every collector, in the order they were added.
func (h *Health) WriteMetrics(ctx context.Context, w io.Writer) {
	h.mu.Lock()
	collectors := slices.Clone(h.collectors)
	h.mu.Unlock()
	for _, c := range collectors {
		c(ctx, w)
	}
}

// CheckReady runs Ready under ReadyTimeout and returns its result.
func (h *Health) CheckReady(ctx context.Context) error {
	if h.Ready == nil {
		return nil
	}
	timeout := h.ReadyTimeout
	if timeout <= 0 {
		timeout = DefaultReadyTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	return h.Ready(ctx)
}

// ServeHTTP handles GET and HEAD requests for /healthz, /readyz and /metrics, refusing other methods with 405 and other paths with 404.
func (h *Health) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	Serve(w, r, func(ctx context.Context) bool { return h.CheckReady(ctx) == nil }, h.WriteMetrics)
}

// Register mounts the three endpoints on mux at GET /healthz, GET /readyz and GET /metrics (GET patterns also match HEAD), so a listener that serves other routes too, such as an admin listener, can carry them.
func (h *Health) Register(mux *http.ServeMux) {
	for _, p := range []string{"/healthz", "/readyz", "/metrics"} {
		mux.Handle("GET "+p, h)
	}
}

// Serve answers one request for /healthz, /readyz or /metrics: ready decides /readyz, and metrics writes the body of /metrics. A nil ready is always ready and a nil metrics writes no series. Other paths get 404 and methods other than GET and HEAD get 405. Health.ServeHTTP and gameserver.Health use it, so every service answers its probes the same way.
func Serve(w http.ResponseWriter, r *http.Request, ready func(ctx context.Context) bool, metrics func(ctx context.Context, w io.Writer)) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	switch r.URL.Path {
	case "/healthz":
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	case "/readyz":
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		if ready == nil || ready(r.Context()) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ready\n"))
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
		_, _ = w.Write([]byte("not ready\n"))
	case "/metrics":
		w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
		if metrics != nil {
			metrics(r.Context(), w)
		}
	default:
		http.NotFound(w, r)
	}
}

// Dropper is what AuditCollector reads, such as an *audit.Writer.
type Dropper interface {
	// Dropped reports how many records never reached their destination.
	Dropped() uint64
}

// AuditCollector returns a collector that exports d's dropped records as the counter nsgo_audit_dropped_total. A nil d exports nothing.
func AuditCollector(d Dropper) Collector {
	return func(_ context.Context, w io.Writer) {
		if d == nil {
			return
		}
		fmt.Fprintf(w, "# HELP nsgo_audit_dropped_total Audit records dropped before they reached the log.\n")
		fmt.Fprintf(w, "# TYPE nsgo_audit_dropped_total counter\nnsgo_audit_dropped_total %d\n", d.Dropped())
	}
}

// Cached returns a collector that runs c at most once per ttl and writes c's last output to every scrape in between, so a collector that scans a database costs one scan per ttl however often, and however many scrapers, scrape. Scrapes that arrive while c runs wait for it and share its output. A ttl of 0 or less runs c on every scrape, as c itself would.
func Cached(ttl time.Duration, c Collector) Collector {
	if ttl <= 0 || c == nil {
		return c
	}
	var (
		mu   sync.Mutex
		at   time.Time
		last []byte
	)
	return func(ctx context.Context, w io.Writer) {
		mu.Lock()
		if at.IsZero() || time.Since(at) >= ttl {
			var buf bytes.Buffer
			c(ctx, &buf)
			last, at = buf.Bytes(), time.Now()
		}
		out := last
		mu.Unlock()
		_, _ = w.Write(out)
	}
}

// Loopback reports whether addr, a listen address CheckAddr accepts, binds only the loopback interface: its host is "localhost" or a loopback IP. An empty host, such as ":9101", binds every interface and is not loopback.
func Loopback(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// CheckAddr checks that addr is a TCP listen address with a port, such as "127.0.0.1:9101" or ":9101", the form a service configuration's metrics field takes.
func CheckAddr(addr string) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	if strings.ContainsAny(host, " /") {
		return fmt.Errorf("address %q has an invalid host", addr)
	}
	if _, err := strconv.ParseUint(port, 10, 16); err != nil {
		return fmt.Errorf("address %q needs a port from 0 to 65535", addr)
	}
	return nil
}

// Listen starts listening on addr for h's endpoints and returns the server to Serve and Shutdown. The server mounts only the three endpoints and sets read, write and idle timeouts, since a scraper never needs long requests; errorLog, when set, receives the server's errors, as http.Server.ErrorLog does.
func Listen(ctx context.Context, addr string, h *Health, errorLog *log.Logger) (*Server, error) {
	ln, err := new(net.ListenConfig).Listen(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	h.Register(mux)
	srv := &http.Server{
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       10 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    16 << 10,
		ErrorLog:          errorLog,
	}
	return &Server{srv: srv, ln: ln}, nil
}

// Server is a listener that serves a Health's endpoints, returned by Listen.
type Server struct {
	srv *http.Server
	ln  net.Listener
}

// Addr returns the address the server listens on, with the port the system chose for ":0".
func (s *Server) Addr() string { return s.ln.Addr().String() }

// Serve serves until Shutdown, then returns nil; any other error is the listener's.
func (s *Server) Serve() error {
	if err := s.srv.Serve(s.ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// Shutdown stops the server gracefully, as http.Server.Shutdown does.
func (s *Server) Shutdown(ctx context.Context) error { return s.srv.Shutdown(ctx) }
