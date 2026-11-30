package servicehealth

import (
	"context"
	"fmt"
	"io"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// UnmatchedRoute is the route label of a request no route pattern matched, such as a 404 or a CORS preflight the handler answered before routing.
const UnmatchedRoute = "unmatched"

// latencyBuckets bounds the nsgo_http_request_duration_seconds histogram, in seconds: Prometheus's default buckets, from 5 ms to 10 s.
var latencyBuckets = [...]float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

// routeStats accumulates one route's status counts and latency histogram.
type routeStats struct {
	codes   map[int]uint64
	buckets [len(latencyBuckets)]uint64
	count   uint64
	sum     float64 // seconds
}

// Requests counts the requests a handler serves, by route and status, and times them. Its route is the http.ServeMux pattern that matched the request (Request.Pattern, such as "POST /v1/guest"), never the raw path, so the number of series stays bounded; a request no pattern matched counts under UnmatchedRoute. The zero Requests is ready to use and safe for concurrent use.
type Requests struct {
	mu     sync.Mutex
	routes map[string]*routeStats
}

// Wrap returns a handler that serves with next and records each request in q. next must route with an http.ServeMux that receives the request Wrap passes, directly or through wrappers that pass the same *http.Request on, since the mux sets the request's Pattern. A request whose handler panics is not recorded.
func (q *Requests) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(sw, r)
		code := sw.code
		if code == 0 {
			code = http.StatusOK
		}
		q.Observe(r.Pattern, code, time.Since(start))
	})
}

// Observe records one request of route that answered code after d. An empty route counts as UnmatchedRoute.
func (q *Requests) Observe(route string, code int, d time.Duration) {
	if route == "" {
		route = UnmatchedRoute
	}
	sec := d.Seconds()
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.routes == nil {
		q.routes = make(map[string]*routeStats)
	}
	rs := q.routes[route]
	if rs == nil {
		rs = &routeStats{codes: make(map[int]uint64)}
		q.routes[route] = rs
	}
	rs.codes[code]++
	for i, le := range latencyBuckets {
		if sec <= le {
			rs.buckets[i]++
			break
		}
	}
	rs.count++
	rs.sum += sec
}

// Codes returns how many requests of route answered each status code so far.
func (q *Requests) Codes(route string) map[int]uint64 {
	q.mu.Lock()
	defer q.mu.Unlock()
	rs := q.routes[route]
	if rs == nil {
		return map[int]uint64{}
	}
	return maps.Clone(rs.codes)
}

// Collect writes nsgo_http_requests_total, labeled route and code, and the nsgo_http_request_duration_seconds histogram, labeled route, in route then code order. It is a Collector.
func (q *Requests) Collect(_ context.Context, w io.Writer) {
	fmt.Fprintf(w, "# HELP nsgo_http_requests_total Requests served, by route and status code.\n")
	fmt.Fprintf(w, "# TYPE nsgo_http_requests_total counter\n")
	q.mu.Lock()
	defer q.mu.Unlock()
	routes := slices.Sorted(maps.Keys(q.routes))
	for _, route := range routes {
		rs := q.routes[route]
		for _, code := range slices.Sorted(maps.Keys(rs.codes)) {
			fmt.Fprintf(w, "nsgo_http_requests_total{%s,%s} %d\n", Label("route", route), Label("code", strconv.Itoa(code)), rs.codes[code])
		}
	}
	fmt.Fprintf(w, "# HELP nsgo_http_request_duration_seconds Time to serve a request, by route.\n")
	fmt.Fprintf(w, "# TYPE nsgo_http_request_duration_seconds histogram\n")
	for _, route := range routes {
		rs := q.routes[route]
		label := Label("route", route)
		var cumulative uint64
		for i, le := range latencyBuckets {
			cumulative += rs.buckets[i]
			fmt.Fprintf(w, "nsgo_http_request_duration_seconds_bucket{%s,%s} %d\n", label, Label("le", FormatFloat(le)), cumulative)
		}
		fmt.Fprintf(w, "nsgo_http_request_duration_seconds_bucket{%s,le=\"+Inf\"} %d\n", label, rs.count)
		fmt.Fprintf(w, "nsgo_http_request_duration_seconds_sum{%s} %s\n", label, FormatFloat(rs.sum))
		fmt.Fprintf(w, "nsgo_http_request_duration_seconds_count{%s} %d\n", label, rs.count)
	}
}

// statusWriter records the status code a handler sends.
type statusWriter struct {
	http.ResponseWriter
	code int
}

func (s *statusWriter) WriteHeader(code int) {
	// 1xx responses are informational and may precede the final status.
	if s.code == 0 && code >= 200 {
		s.code = code
	}
	s.ResponseWriter.WriteHeader(code)
}

func (s *statusWriter) Write(b []byte) (int, error) {
	if s.code == 0 {
		s.code = http.StatusOK
	}
	return s.ResponseWriter.Write(b)
}

// Unwrap returns the underlying writer, so http.ResponseController reaches its Flush and deadlines.
func (s *statusWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// FormatFloat renders a sample value the way the Prometheus text format expects: the shortest decimal that reads back as v.
func FormatFloat(v float64) string {
	return strconv.FormatFloat(v, 'g', -1, 64)
}

var labelEscaper = strings.NewReplacer(`\`, `\\`, "\n", `\n`, `"`, `\"`)

// Label returns the label pair name="value", with value escaped for the Prometheus text format.
func Label(name, value string) string {
	return name + `="` + labelEscaper.Replace(value) + `"`
}
