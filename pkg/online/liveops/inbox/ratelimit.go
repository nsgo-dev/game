package inbox

import (
	"container/heap"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"
)

const defaultMaxRateBuckets = 65536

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

// rateLimiter enforces a bounded-memory per-key GCRA rate limit with zero background goroutines.
type rateLimiter struct {
	mu         sync.Mutex
	interval   time.Duration
	burst      time.Duration
	maxBuckets int
	buckets    map[string]*rateBucket
	order      bucketHeap
}

func newRateLimiter(limit int, window time.Duration, maxBuckets int) *rateLimiter {
	interval := window / time.Duration(limit)
	if maxBuckets <= 0 {
		maxBuckets = defaultMaxRateBuckets
	}
	return &rateLimiter{
		interval:   interval,
		burst:      interval * time.Duration(limit),
		maxBuckets: maxBuckets,
		buckets:    make(map[string]*rateBucket),
	}
}

func (l *rateLimiter) allow(key string, now time.Time) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if b, ok := l.buckets[key]; ok {
		tat := b.tat
		if tat.Before(now) {
			tat = now
		} else if maxTAT := now.Add(l.burst); tat.After(maxTAT) {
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

func parseTrustedProxies(entries []string) ([]netip.Prefix, error) {
	if len(entries) == 0 {
		return nil, nil
	}
	prefixes := make([]netip.Prefix, 0, len(entries))
	for _, raw := range entries {
		if strings.Contains(raw, "/") {
			p, err := netip.ParsePrefix(raw)
			if err != nil {
				return nil, fmt.Errorf("inbox: invalid trusted proxy %q: %w", raw, err)
			}
			if addr := p.Addr(); addr.Is4In6() && p.Bits() >= 96 {
				p = netip.PrefixFrom(addr.Unmap(), p.Bits()-96)
			}
			prefixes = append(prefixes, p.Masked())
			continue
		}
		addr, err := netip.ParseAddr(raw)
		if err != nil || addr.Zone() != "" {
			return nil, fmt.Errorf("inbox: invalid trusted proxy %q", raw)
		}
		addr = addr.Unmap()
		prefixes = append(prefixes, netip.PrefixFrom(addr, addr.BitLen()))
	}
	return prefixes, nil
}

func isTrustedProxy(prefixes []netip.Prefix, addr netip.Addr) bool {
	for _, p := range prefixes {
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

func clientIPFromRequest(r *http.Request, trustedProxies []netip.Prefix) string {
	peer, raw := parseRemoteIP(r.RemoteAddr)
	if len(trustedProxies) == 0 || !peer.IsValid() || !isTrustedProxy(trustedProxies, peer) {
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
			if !isTrustedProxy(trustedProxies, addr) {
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

func retryAfterHeader(wait time.Duration) string {
	secs := int64(wait / time.Second)
	if wait%time.Second != 0 {
		secs++
	}
	if secs < 1 {
		secs = 1
	}
	return strconv.FormatInt(secs, 10)
}
