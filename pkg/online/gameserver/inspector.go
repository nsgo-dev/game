package gameserver

import (
	"encoding/json"
	"net/http"
	"runtime"
	"runtime/pprof"
	"strconv"
	"strings"
)

// Inspector serves authenticated, read-only runtime inspection on an admin
// listener. It is intentionally a separate handler so a player-facing server
// never exposes profiling endpoints by accident.
type Inspector struct {
	// Authorize decides whether an admin request may proceed. A nil authorizer
	// denies every request.
	Authorize func(*http.Request) bool
}

// RuntimeInfo is a point-in-time process health snapshot.
type RuntimeInfo struct {
	Goroutines int    `json:"goroutines"`
	HeapBytes  uint64 `json:"heapBytes"`
	HeapInUse  uint64 `json:"heapInUse"`
	NumGC      uint32 `json:"numGC"`
	// GCPauseTotalNs is the cumulative stop-the-world pause time since the process started.
	GCPauseTotalNs uint64 `json:"gcPauseTotalNs"`
}

// NewInspector returns an authenticated admin inspection handler.
func NewInspector(authorize func(*http.Request) bool) *Inspector {
	return &Inspector{Authorize: authorize}
}

func (i *Inspector) allowed(r *http.Request) bool {
	return i != nil && i.Authorize != nil && i.Authorize(r)
}

// ServeHTTP exposes GET /admin/v1/runtime and /admin/v1/pprof/*.
func (i *Inspector) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !i.allowed(r) {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	switch {
	case r.URL.Path == "/admin/v1/runtime":
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(RuntimeInfo{Goroutines: runtime.NumGoroutine(), HeapBytes: m.HeapAlloc, HeapInUse: m.HeapInuse, NumGC: m.NumGC, GCPauseTotalNs: m.PauseTotalNs})
	case strings.HasPrefix(r.URL.Path, "/admin/v1/pprof/"):
		name := strings.TrimPrefix(r.URL.Path, "/admin/v1/pprof/")
		if name == "" || strings.ContainsAny(name, "/\\") {
			http.NotFound(w, r)
			return
		}
		profile := pprof.Lookup(name)
		if profile == nil {
			http.NotFound(w, r)
			return
		}
		// debug=0 (the default) writes the gzipped protobuf that go tool pprof reads; debug>0 writes the legacy text form, as net/http/pprof does.
		debug, err := strconv.Atoi(r.URL.Query().Get("debug"))
		if err != nil || debug < 0 {
			debug = 0
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		if debug > 0 {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		} else {
			w.Header().Set("Content-Type", "application/octet-stream")
			w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
		}
		_ = profile.WriteTo(w, debug)
	default:
		http.NotFound(w, r)
	}
}
