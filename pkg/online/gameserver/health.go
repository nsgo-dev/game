package gameserver

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nsgo-dev/game/pkg/online/servicehealth"
)

// Metrics is the server state exposed to health and metrics endpoints.
type Metrics struct {
	Peers     int
	Rooms     int
	TickNanos int64
	BytesIn   uint64
	BytesOut  uint64
}

// Health serves a game server's deployment endpoints:
//
//	GET /healthz  200 while the process is alive
//	GET /readyz   200 when Ready reports true, else 503
//	GET /metrics  Prometheus text metrics from Metrics
//
// Ready and Metrics are optional; a nil Ready is always ready and a nil
// Metrics reports zeros. Alongside the Metrics series, /metrics exports a
// per-match tick histogram and overrun counters (ObserveMatchTick, OnOverrun
// and Runner.Health) and whatever AddCollector appends, such as
// GuardCollector and InboxCollector.
type Health struct {
	Ready   func() bool
	Metrics func() Metrics

	draining  atomic.Bool
	tickNanos atomic.Int64

	mu         sync.Mutex
	matches    map[string]*matchMetrics
	collectors []func(io.Writer)
}

// NewHealth returns deployment endpoints.
func NewHealth(ready func() bool, metrics func() Metrics) *Health {
	return &Health{Ready: ready, Metrics: metrics}
}

// SetDraining overrides the /readyz probe: while draining is true, /readyz
// returns 503 even when Ready is nil or returns true, while /healthz continues
// to return 200 so the process is not restarted mid-drain.
func (h *Health) SetDraining(draining bool) {
	if h == nil {
		return
	}
	h.draining.Store(draining)
}

// ObserveTick records the duration of the last server tick for metrics.
func (h *Health) ObserveTick(d time.Duration) {
	if h == nil {
		return
	}
	h.tickNanos.Store(int64(d))
}

// ServeHTTP handles GET and HEAD requests for /healthz, /readyz, and /metrics, rejecting other methods and paths, the way servicehealth.Serve answers every service's probes.
func (h *Health) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	servicehealth.Serve(w, r, func(context.Context) bool {
		if h == nil {
			return true
		}
		if h.draining.Load() {
			return false
		}
		return h.Ready == nil || h.Ready()
	}, func(_ context.Context, w io.Writer) {
		h.writeMetrics(w)
	})
}

// writeMetrics writes the /metrics body: the Metrics series, the per-match series and the collectors' series.
func (h *Health) writeMetrics(w io.Writer) {
	var m Metrics
	if h != nil && h.Metrics != nil {
		m = h.Metrics()
	}
	tick := int64(0)
	if h != nil {
		tick = h.tickNanos.Load()
	}
	fmt.Fprintf(w, "# HELP nsgo_server_peers Peers connected to this server.\n")
	fmt.Fprintf(w, "# TYPE nsgo_server_peers gauge\nnsgo_server_peers %d\n", m.Peers)
	fmt.Fprintf(w, "# HELP nsgo_server_rooms Open rooms.\n")
	fmt.Fprintf(w, "# TYPE nsgo_server_rooms gauge\nnsgo_server_rooms %d\n", m.Rooms)
	fmt.Fprintf(w, "# HELP nsgo_server_tick_duration_seconds Last fixed-step duration.\n")
	fmt.Fprintf(w, "# TYPE nsgo_server_tick_duration_seconds gauge\nnsgo_server_tick_duration_seconds %g\n", float64(tick)/1e9)
	fmt.Fprintf(w, "# HELP nsgo_server_bytes_in_total Bytes received.\n")
	fmt.Fprintf(w, "# TYPE nsgo_server_bytes_in_total counter\nnsgo_server_bytes_in_total %d\n", m.BytesIn)
	fmt.Fprintf(w, "# HELP nsgo_server_bytes_out_total Bytes sent.\n")
	fmt.Fprintf(w, "# TYPE nsgo_server_bytes_out_total counter\nnsgo_server_bytes_out_total %d\n", m.BytesOut)
	h.writeMatchMetrics(w)
	h.writeCollectors(w)
}
