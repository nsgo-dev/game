package inspect_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/nsgo-dev/game/pkg/online/inspect"
)

type p struct{}

func (p) Matches() []inspect.Match { return []inspect.Match{{Name: "m"}} }
func (p) Rooms() []inspect.Room    { return []inspect.Room{{ID: 1}} }
func (p) Peers() []inspect.Peer    { return []inspect.Peer{{ID: 2}} }
func TestHandlerAuthAndPprofOptIn(t *testing.T) {
	h := inspect.NewHandler(inspect.Config{Provider: p{}, Authorize: func(r *http.Request) bool { return r.Header.Get("X-Admin") == "yes" }})
	r := httptest.NewRequest("GET", "/admin/v1/matches", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatalf("code=%d", w.Code)
	}
	r.Header.Set("X-Admin", "yes")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 {
		t.Fatalf("code=%d", w.Code)
	}
	r = httptest.NewRequest("GET", "/debug/pprof/", nil)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 404 {
		t.Fatalf("pprof code=%d", w.Code)
	}
}

func TestHandlerWithoutAuthorizeRefusesEveryRoute(t *testing.T) {
	h := inspect.NewHandler(inspect.Config{Provider: p{}, EnablePprof: true})
	for _, path := range []string{"/admin/v1/matches", "/admin/v1/runtime", "/debug/pprof/"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != http.StatusForbidden {
			t.Fatalf("%s without Authorize: code=%d, want 403", path, w.Code)
		}
	}
}

// countingProvider reports one match whose tick count grows on every call, so a test can tell a fresh view from a cached one.
type countingProvider struct{ ticks uint64 }

func (c *countingProvider) Matches() []inspect.Match {
	c.ticks++
	return []inspect.Match{{Name: "m", Ticks: c.ticks}}
}
func (c *countingProvider) Rooms() []inspect.Room { return nil }
func (c *countingProvider) Peers() []inspect.Peer { return nil }

func TestHandlerServesLiveViews(t *testing.T) {
	h := inspect.NewHandler(inspect.Config{Provider: &countingProvider{}, Authorize: func(*http.Request) bool { return true }})
	for want := uint64(1); want <= 2; want++ {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/admin/v1/matches", nil))
		var got []inspect.Match
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || len(got) != 1 || got[0].Ticks != want {
			t.Fatalf("request %d: matches=%v err=%v, want ticks %d", want, got, err, want)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/admin/v1/runtime", nil))
	var rt map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &rt); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"goroutines", "heapBytes", "numGC"} {
		if _, ok := rt[key]; !ok {
			t.Fatalf("runtime view %v has no %q", rt, key)
		}
	}
}
