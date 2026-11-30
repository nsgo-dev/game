package gameserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestInspectorRequiresAuthorizationAndServesRuntime(t *testing.T) {
	i := NewInspector(func(r *http.Request) bool { return r.Header.Get("X-Admin") == "yes" })
	unauth := httptest.NewRecorder()
	i.ServeHTTP(unauth, httptest.NewRequest("GET", "/admin/v1/runtime", nil))
	if unauth.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized status = %d", unauth.Code)
	}
	auth := httptest.NewRecorder()
	r := httptest.NewRequest("GET", "/admin/v1/runtime", nil)
	r.Header.Set("X-Admin", "yes")
	i.ServeHTTP(auth, r)
	if auth.Code != http.StatusOK {
		t.Fatalf("runtime response = %d %q", auth.Code, auth.Body.String())
	}
	if ct := auth.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("runtime Content-Type = %q", ct)
	}
	var info RuntimeInfo
	dec := json.NewDecoder(auth.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&info); err != nil {
		t.Fatalf("decode runtime: %v", err)
	}
	if info.Goroutines < 1 || info.HeapBytes == 0 || info.HeapInUse == 0 {
		t.Fatalf("runtime info = %+v", info)
	}
}

func TestInspectorNilAuthorizerDenies(t *testing.T) {
	for _, i := range []*Inspector{nil, NewInspector(nil)} {
		rec := httptest.NewRecorder()
		i.ServeHTTP(rec, httptest.NewRequest("GET", "/admin/v1/runtime", nil))
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("nil authorizer status = %d", rec.Code)
		}
	}
}

func TestInspectorRejectsNonGET(t *testing.T) {
	i := NewInspector(func(*http.Request) bool { return true })
	rec := httptest.NewRecorder()
	i.ServeHTTP(rec, httptest.NewRequest("POST", "/admin/v1/runtime", nil))
	if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != http.MethodGet {
		t.Fatalf("POST status = %d, Allow = %q", rec.Code, rec.Header().Get("Allow"))
	}
}

func TestInspectorServesPprofProfiles(t *testing.T) {
	i := &Inspector{Authorize: func(*http.Request) bool { return true }, Pprof: true}
	rec := httptest.NewRecorder()
	i.ServeHTTP(rec, httptest.NewRequest("GET", "/admin/v1/pprof/goroutine", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("pprof status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/octet-stream" {
		t.Fatalf("pprof Content-Type = %q", ct)
	}
	// debug=0 is a gzipped protobuf profile.
	if b := rec.Body.Bytes(); len(b) < 2 || b[0] != 0x1f || b[1] != 0x8b {
		t.Fatalf("pprof body is not gzip: % x", b[:min(len(b), 8)])
	}

	rec = httptest.NewRecorder()
	i.ServeHTTP(rec, httptest.NewRequest("GET", "/admin/v1/pprof/goroutine?debug=1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("pprof debug=1 status = %d", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Fatalf("pprof debug=1 Content-Type = %q", ct)
	}
	if !strings.Contains(rec.Body.String(), "goroutine profile:") {
		t.Fatalf("pprof debug=1 body = %q", rec.Body.String())
	}
}

func TestInspectorRejectsUnauthorizedPprofAndTraversal(t *testing.T) {
	i := &Inspector{Authorize: func(*http.Request) bool { return false }, Pprof: true}
	rec := httptest.NewRecorder()
	i.ServeHTTP(rec, httptest.NewRequest("GET", "/admin/v1/pprof/goroutine", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized pprof status = %d", rec.Code)
	}
	if rec.Body.Len() > 0 && strings.Contains(rec.Body.String(), "goroutine") {
		t.Fatalf("unauthorized pprof leaked a profile: %q", rec.Body.String())
	}
	i = &Inspector{Authorize: func(*http.Request) bool { return true }, Pprof: true}
	for _, path := range []string{"/admin/v1/pprof/../heap", "/admin/v1/pprof/", "/admin/v1/pprof/no-such-profile", "/admin/v1/other"} {
		rec = httptest.NewRecorder()
		i.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s status = %d", path, rec.Code)
		}
	}
}

func TestInspectorPprofIsOptIn(t *testing.T) {
	i := NewInspector(func(*http.Request) bool { return true })
	for _, path := range []string{"/admin/v1/pprof/goroutine", "/admin/v1/pprof/heap", "/admin/v1/pprof/profile?seconds=1"} {
		rec := httptest.NewRecorder()
		i.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s without Pprof: status = %d, want 404", path, rec.Code)
		}
	}
}

func TestInspectorServesCPUProfile(t *testing.T) {
	i := &Inspector{Authorize: func(*http.Request) bool { return true }, Pprof: true}
	for _, q := range []string{"0", "-1", "x", "301"} {
		rec := httptest.NewRecorder()
		i.ServeHTTP(rec, httptest.NewRequest("GET", "/admin/v1/pprof/profile?seconds="+q, nil))
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("seconds=%s status = %d, want 400", q, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	i.ServeHTTP(rec, httptest.NewRequest("GET", "/admin/v1/pprof/profile?seconds=1", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("CPU profile status = %d %q", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/octet-stream" {
		t.Fatalf("CPU profile Content-Type = %q", ct)
	}
	if b := rec.Body.Bytes(); len(b) < 2 || b[0] != 0x1f || b[1] != 0x8b {
		t.Fatalf("CPU profile body is not gzip: % x", b[:min(len(b), 8)])
	}
}

// countingProvider reports one match whose tick count grows on every call, so a test can tell a fresh view from a cached one.
type countingProvider struct{ ticks uint64 }

func (c *countingProvider) Matches() []InspectMatch {
	c.ticks++
	return []InspectMatch{{Name: "m", Rate: 30, Ticks: c.ticks}}
}

func (c *countingProvider) Rooms() []InspectRoom {
	return []InspectRoom{{ID: 1, State: "running", Members: 2, Created: time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)}}
}

func (c *countingProvider) Peers() []InspectPeer { return []InspectPeer{{ID: 2, Room: 1, Inbox: 3}} }

func TestInspectorServesProviderViews(t *testing.T) {
	i := &Inspector{Authorize: func(r *http.Request) bool { return r.Header.Get("X-Admin") == "yes" }, Provider: &countingProvider{}}
	get := func(path string, admin bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", path, nil)
		if admin {
			r.Header.Set("X-Admin", "yes")
		}
		rec := httptest.NewRecorder()
		i.ServeHTTP(rec, r)
		return rec
	}
	for _, path := range []string{"/admin/v1/matches", "/admin/v1/rooms", "/admin/v1/peers"} {
		if rec := get(path, false); rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s unauthorized status = %d", path, rec.Code)
		}
	}
	for want := uint64(1); want <= 2; want++ {
		rec := get("/admin/v1/matches", true)
		var got []InspectMatch
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || len(got) != 1 || got[0].Ticks != want {
			t.Fatalf("request %d: matches = %v err = %v, want ticks %d", want, got, err, want)
		}
	}
	if body := get("/admin/v1/rooms", true).Body.String(); body != `[{"id":1,"state":"running","members":2,"created":"2026-11-30T00:00:00Z"}]`+"\n" {
		t.Fatalf("rooms body = %q", body)
	}
	if body := get("/admin/v1/peers", true).Body.String(); body != `[{"id":2,"room":1,"inbox":3}]`+"\n" {
		t.Fatalf("peers body = %q", body)
	}
	i.Provider = nil
	for _, path := range []string{"/admin/v1/matches", "/admin/v1/rooms", "/admin/v1/peers"} {
		if rec := get(path, true); rec.Code != http.StatusNotFound {
			t.Fatalf("%s without Provider: status = %d, want 404", path, rec.Code)
		}
	}
}
