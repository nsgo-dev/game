package gameserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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
	i := NewInspector(func(*http.Request) bool { return true })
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
	i := NewInspector(func(*http.Request) bool { return false })
	rec := httptest.NewRecorder()
	i.ServeHTTP(rec, httptest.NewRequest("GET", "/admin/v1/pprof/goroutine", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized pprof status = %d", rec.Code)
	}
	if rec.Body.Len() > 0 && strings.Contains(rec.Body.String(), "goroutine") {
		t.Fatalf("unauthorized pprof leaked a profile: %q", rec.Body.String())
	}
	i = NewInspector(func(*http.Request) bool { return true })
	for _, path := range []string{"/admin/v1/pprof/../heap", "/admin/v1/pprof/", "/admin/v1/pprof/no-such-profile", "/admin/v1/other"} {
		rec = httptest.NewRecorder()
		i.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s status = %d", path, rec.Code)
		}
	}
}
