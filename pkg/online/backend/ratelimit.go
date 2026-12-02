package backend

import (
	"container/heap"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"
)

type rateBucket struct {
	key   string
	tat   time.Time
	index int
}

type bucketHeap []*rateBucket

func (h bucketHeap) Len() int           { return len(h) }
func (h bucketHeap) Less(i, j int) bool { return h[i].tat.Before(h[j].tat) }
func (h bucketHeap) Swap(i, j int) {
	h[i], h[j] = h[j], h[i]
	h[i].index = i
	h[j].index = j
}

func (h *bucketHeap) Push(x any) {
	b := x.(*rateBucket)
	b.index = len(*h)
	*h = append(*h, b)
}

func (h *bucketHeap) Pop() any {
	old := *h
	n := len(old)
	b := old[n-1]
	old[n-1] = nil
	b.index = -1
	*h = old[:n-1]
	return b
}

// rateLimiter enforces a per-client GCRA (token-bucket equivalent) limit with
// O(log N) updates, bounded memory, and zero background goroutines.
type rateLimiter struct {
	mu         sync.Mutex
	interval   time.Duration
	burst      time.Duration
	maxBuckets int
	buckets    map[string]*rateBucket
	order      bucketHeap
}

func validateRateLimit(name string, rl RateLimit) error {
	if rl.Limit == 0 && rl.Window == 0 {
		return nil
	}
	if rl.Limit <= 0 || rl.Window <= 0 {
		return fmt.Errorf("backend: %s requires both positive Limit and Window", name)
	}
	if rl.Window/time.Duration(rl.Limit) <= 0 {
		return fmt.Errorf("backend: %s Window %s is too short for Limit %d", name, rl.Window, rl.Limit)
	}
	return nil
}

func newRateLimiter(rl RateLimit, maxBuckets int) *rateLimiter {
	interval := rl.Window / time.Duration(rl.Limit)
	return &rateLimiter{
		interval:   interval,
		burst:      interval * time.Duration(rl.Limit),
		maxBuckets: maxBuckets,
		buckets:    make(map[string]*rateBucket),
	}
}

// allow checks whether key may make one request at now. When denied, it
// returns false and the positive duration until the next request is allowed.
func (l *rateLimiter) allow(key string, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if b, ok := l.buckets[key]; ok {
		tat := b.tat
		if tat.Before(now) {
			tat = now
		} else if maxTAT := now.Add(l.burst); tat.After(maxTAT) {
			// Guard against backward wall-clock jumps locking out a client.
			tat = maxTAT
		}
		newTAT := tat.Add(l.interval)
		allowAt := newTAT.Add(-l.burst)
		if allowAt.After(now) {
			if !tat.Equal(b.tat) {
				b.tat = tat
				heap.Fix(&l.order, b.index)
			}
			return false, allowAt.Sub(now)
		}
		b.tat = newTAT
		heap.Fix(&l.order, b.index)
		return true, 0
	}

	if len(l.buckets) >= l.maxBuckets {
		for len(l.order) > 0 && !l.order[0].tat.After(now) {
			evicted := heap.Pop(&l.order).(*rateBucket)
			delete(l.buckets, evicted.key)
		}
		if len(l.buckets) >= l.maxBuckets && len(l.order) > 0 {
			// Evict the bucket closest to refilling so floods of one-off
			// spoofed addresses cannot wipe actively exhausted buckets.
			evicted := heap.Pop(&l.order).(*rateBucket)
			delete(l.buckets, evicted.key)
		}
	}

	b := &rateBucket{
		key: key,
		tat: now.Add(l.interval),
	}
	l.buckets[key] = b
	heap.Push(&l.order, b)
	return true, 0
}

func parseGuestPaths(paths []string) (map[string]struct{}, error) {
	if len(paths) == 0 {
		return nil, nil
	}
	out := make(map[string]struct{}, len(paths))
	for _, p := range paths {
		if p == "" || !strings.HasPrefix(p, "/") || path.Clean(p) != p {
			return nil, fmt.Errorf("backend: invalid guestCreatePath %q", p)
		}
		if _, dup := out[p]; dup {
			return nil, fmt.Errorf("backend: duplicate guestCreatePath %q", p)
		}
		out[p] = struct{}{}
	}
	return out, nil
}

func parseTrustedProxies(entries []string) ([]netip.Prefix, error) {
	if len(entries) == 0 {
		return nil, nil
	}
	prefixes := make([]netip.Prefix, 0, len(entries))
	for _, raw := range entries {
		if strings.Contains(raw, "/") {
			p, err := netip.ParsePrefix(raw)
			if err != nil {
				return nil, fmt.Errorf("backend: invalid trusted proxy %q: %w", raw, err)
			}
			if addr := p.Addr(); addr.Is4In6() && p.Bits() >= 96 {
				p = netip.PrefixFrom(addr.Unmap(), p.Bits()-96)
			}
			prefixes = append(prefixes, p.Masked())
			continue
		}
		addr, err := netip.ParseAddr(raw)
		if err != nil || addr.Zone() != "" {
			return nil, fmt.Errorf("backend: invalid trusted proxy %q", raw)
		}
		addr = addr.Unmap()
		prefixes = append(prefixes, netip.PrefixFrom(addr, addr.BitLen()))
	}
	return prefixes, nil
}

func (b *Backend) isTrustedProxy(addr netip.Addr) bool {
	for _, p := range b.trustedProxies {
		if p.Contains(addr) {
			return true
		}
	}
	return false
}

func parseRemoteIP(remoteAddr string) (netip.Addr, string) {
	host := remoteAddr
	if h, _, err := net.SplitHostPort(remoteAddr); err == nil {
		host = h
	} else {
		host = strings.TrimSpace(remoteAddr)
		if strings.HasPrefix(host, "[") && strings.HasSuffix(host, "]") {
			host = host[1 : len(host)-1]
		}
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		addr = addr.WithZone("").Unmap()
		return addr, addr.String()
	}
	return netip.Addr{}, host
}

// clientAddr returns the canonical client IP used to key rate-limit buckets.
// Unless r.RemoteAddr is listed in TrustedProxies, X-Forwarded-For is ignored.
func (b *Backend) clientAddr(r *http.Request) string {
	peer, raw := parseRemoteIP(r.RemoteAddr)
	if len(b.trustedProxies) == 0 || !peer.IsValid() || !b.isTrustedProxy(peer) {
		return raw
	}
	xffValues := r.Header.Values("X-Forwarded-For")
	if len(xffValues) == 0 {
		return raw
	}
	var leftmostTrusted netip.Addr
	for i := len(xffValues) - 1; i >= 0; i-- {
		parts := strings.Split(xffValues[i], ",")
		for j := len(parts) - 1; j >= 0; j-- {
			token := strings.TrimSpace(parts[j])
			if token == "" {
				return raw
			}
			addr, err := netip.ParseAddr(token)
			if err != nil || addr.Zone() != "" {
				return raw
			}
			addr = addr.Unmap()
			if !b.isTrustedProxy(addr) {
				return addr.String()
			}
			leftmostTrusted = addr
		}
	}
	if leftmostTrusted.IsValid() {
		return leftmostTrusted.String()
	}
	return raw
}

func isCORSPreflight(r *http.Request) bool {
	return r.Method == http.MethodOptions &&
		r.Header.Get("Origin") != "" &&
		r.Header.Get("Access-Control-Request-Method") != ""
}

func (b *Backend) isGuestCreate(r *http.Request) bool {
	if r.Method != http.MethodPost || r.URL == nil {
		return false
	}
	p := r.URL.Path
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	p = path.Clean(p)
	if len(b.guestPaths) > 0 {
		_, ok := b.guestPaths[p]
		return ok
	}
	return p == "/v1/guest" || strings.HasSuffix(p, "/v1/guest")
}

func (b *Backend) rateLimiterFor(r *http.Request) *rateLimiter {
	if b.guestLimiter != nil && b.isGuestCreate(r) {
		return b.guestLimiter
	}
	return b.limiter
}

func (b *Backend) writeRateLimited(w http.ResponseWriter, r *http.Request, wait time.Duration) {
	if origin := r.Header.Get("Origin"); origin != "" {
		w.Header().Add("Vary", "Origin")
		if b.allowedOrigins[origin] {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Expose-Headers", "Retry-After")
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Retry-After", strconv.FormatInt(retryAfterSeconds(wait), 10))
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusTooManyRequests)
	_, _ = w.Write([]byte("{\"error\":\"rate_limited\"}\n"))
}

func retryAfterSeconds(wait time.Duration) int64 {
	if wait <= 0 {
		return 1
	}
	secs := int64(wait / time.Second)
	if wait%time.Second != 0 {
		secs++
	}
	if secs < 1 {
		secs = 1
	}
	return secs
}
