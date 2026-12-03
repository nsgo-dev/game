package backend

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func serve(b *Backend, method, target, body, auth string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	if auth != "" {
		req.Header.Set("Authorization", auth)
	}
	rec := httptest.NewRecorder()
	b.ServeHTTP(rec, req)
	return rec
}

func TestRPCAuthAndDispatch(t *testing.T) {
	b := New(func(r *http.Request) (Caller, error) {
		if r.Header.Get("Authorization") != "Bearer ok" {
			return Caller{}, errors.New("bad")
		}
		return Caller{AccountID: "a"}, nil
	})
	if err := b.RPC("hello", func(_ context.Context, c Caller, raw json.RawMessage) (any, error) {
		return map[string]any{"account": c.AccountID, "body": string(raw)}, nil
	}); err != nil {
		t.Fatal(err)
	}
	rec := serve(b, "POST", "/v1/rpc/hello", `{"x":1}`, "Bearer ok")
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type=%q", ct)
	}
	var got map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got["account"] != "a" || got["body"] != `{"x":1}` {
		t.Fatalf("result=%v", got)
	}

	for _, tc := range []struct {
		name, method, body, auth string
		want                     int
	}{
		{"bad token", "POST", `{}`, "Bearer no", http.StatusUnauthorized},
		{"no token", "POST", `{}`, "", http.StatusUnauthorized},
		{"malformed JSON", "POST", `{`, "Bearer ok", http.StatusBadRequest},
		{"empty body", "POST", ``, "Bearer ok", http.StatusBadRequest},
		{"trailing data", "POST", `{} {}`, "Bearer ok", http.StatusBadRequest},
		{"too large", "POST", `"` + strings.Repeat("x", maxRPCBody) + `"`, "Bearer ok", http.StatusBadRequest},
		{"wrong method", "GET", ``, "Bearer ok", http.StatusMethodNotAllowed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if rec := serve(b, tc.method, "/v1/rpc/hello", tc.body, tc.auth); rec.Code != tc.want {
				t.Fatalf("status=%d body=%s, want %d", rec.Code, rec.Body.String(), tc.want)
			}
		})
	}
	if rec := serve(b, "POST", "/v1/rpc/missing", `{}`, "Bearer ok"); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown RPC status=%d", rec.Code)
	}
}

func TestRPCWithoutAuthIsUnauthorized(t *testing.T) {
	b := New(nil)
	called := false
	if err := b.RPC("x", func(context.Context, Caller, json.RawMessage) (any, error) { called = true; return nil, nil }); err != nil {
		t.Fatal(err)
	}
	if rec := serve(b, "POST", "/v1/rpc/x", `{}`, ""); rec.Code != http.StatusUnauthorized || called {
		t.Fatalf("status=%d called=%v", rec.Code, called)
	}
}

func TestRPCHooksRewriteRejectAndObserveResult(t *testing.T) {
	b := New(func(*http.Request) (Caller, error) { return Caller{AccountID: "a"}, nil })
	var beforeName, afterName, afterBody string
	var afterResult map[string]any
	if err := b.AddBeforeHook(func(_ context.Context, c Caller, name string, raw json.RawMessage) (json.RawMessage, error) {
		beforeName = c.AccountID + ":" + name
		return json.RawMessage(`{"value":2}`), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := b.AddAfterHook(func(_ context.Context, c Caller, name string, raw json.RawMessage, result any) {
		afterName, afterBody = c.AccountID+":"+name, string(raw)
		afterResult = result.(map[string]any)
	}); err != nil {
		t.Fatal(err)
	}
	if err := b.RPC("double", func(_ context.Context, _ Caller, raw json.RawMessage) (any, error) {
		var v struct {
			Value int `json:"value"`
		}
		if err := json.Unmarshal(raw, &v); err != nil {
			return nil, err
		}
		return map[string]any{"value": v.Value * 2}, nil
	}); err != nil {
		t.Fatal(err)
	}
	rec := serve(b, "POST", "/v1/rpc/double", `{"value":1}`, "")
	if rec.Code != http.StatusOK || beforeName != "a:double" || afterName != "a:double" || afterBody != `{"value":2}` || afterResult["value"] != 4 {
		t.Fatalf("status=%d before=%q after=%q body=%q result=%v", rec.Code, beforeName, afterName, afterBody, afterResult)
	}

	rejected := New(func(*http.Request) (Caller, error) { return Caller{AccountID: "a"}, nil })
	called := false
	afterCalled := false
	if err := rejected.AddBeforeHook(func(context.Context, Caller, string, json.RawMessage) (json.RawMessage, error) {
		return nil, StatusError{Code: http.StatusForbidden, Err: errors.New("blocked")}
	}); err != nil {
		t.Fatal(err)
	}
	if err := rejected.AddAfterHook(func(context.Context, Caller, string, json.RawMessage, any) { afterCalled = true }); err != nil {
		t.Fatal(err)
	}
	if err := rejected.RPC("x", func(context.Context, Caller, json.RawMessage) (any, error) { called = true; return nil, nil }); err != nil {
		t.Fatal(err)
	}
	rec = serve(rejected, "POST", "/v1/rpc/x", `{}`, "")
	if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "blocked") || called || afterCalled {
		t.Fatalf("rejected status=%d body=%q called=%v after=%v", rec.Code, rec.Body.String(), called, afterCalled)
	}
}

func TestRPCBeforeHookKeepsBodyOnNilAndRefusesInvalidJSON(t *testing.T) {
	b := New(func(*http.Request) (Caller, error) { return Caller{AccountID: "a"}, nil })
	if err := b.AddBeforeHook(func(context.Context, Caller, string, json.RawMessage) (json.RawMessage, error) { return nil, nil }); err != nil {
		t.Fatal(err)
	}
	var got string
	if err := b.RPC("echo", func(_ context.Context, _ Caller, raw json.RawMessage) (any, error) {
		got = string(raw)
		return nil, nil
	}); err != nil {
		t.Fatal(err)
	}
	if rec := serve(b, "POST", "/v1/rpc/echo", `{"value":1}`, ""); rec.Code != http.StatusOK || got != `{"value":1}` {
		t.Fatalf("nil rewrite: status=%d body seen by RPC=%q", rec.Code, got)
	}

	broken := New(func(*http.Request) (Caller, error) { return Caller{AccountID: "a"}, nil })
	if err := broken.AddBeforeHook(func(context.Context, Caller, string, json.RawMessage) (json.RawMessage, error) {
		return json.RawMessage(`{"value":`), nil
	}); err != nil {
		t.Fatal(err)
	}
	called := false
	if err := broken.RPC("x", func(context.Context, Caller, json.RawMessage) (any, error) { called = true; return nil, nil }); err != nil {
		t.Fatal(err)
	}
	if rec := serve(broken, "POST", "/v1/rpc/x", `{}`, ""); rec.Code != http.StatusInternalServerError || called {
		t.Fatalf("invalid rewrite: status=%d called=%v, want 500 without calling the RPC", rec.Code, called)
	}
}

func TestRPCHooksRejectNil(t *testing.T) {
	b := New(nil)
	if b.AddBeforeHook(nil) == nil || b.AddAfterHook(nil) == nil {
		t.Fatal("nil hook accepted")
	}
}

func TestRPCErrors(t *testing.T) {
	b := New(func(*http.Request) (Caller, error) { return Caller{AccountID: "a"}, nil })
	if err := b.RPC("reward", func(context.Context, Caller, json.RawMessage) (any, error) {
		return nil, StatusError{Code: http.StatusConflict, Err: errors.New("already claimed")}
	}); err != nil {
		t.Fatal(err)
	}
	if err := b.RPC("broken", func(context.Context, Caller, json.RawMessage) (any, error) {
		return nil, errors.New("dial tcp 10.0.0.5:5432: connection refused")
	}); err != nil {
		t.Fatal(err)
	}
	if err := b.RPC("bad-status", func(context.Context, Caller, json.RawMessage) (any, error) {
		return nil, StatusError{Code: http.StatusOK, Err: errors.New("not an error status")}
	}); err != nil {
		t.Fatal(err)
	}
	rec := serve(b, "POST", "/v1/rpc/reward", `{}`, "")
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "already claimed") {
		t.Fatalf("status=%d body=%s, want conflict", rec.Code, rec.Body.String())
	}
	for _, name := range []string{"broken", "bad-status"} {
		rec := serve(b, "POST", "/v1/rpc/"+name, `{}`, "")
		if rec.Code != http.StatusInternalServerError {
			t.Fatalf("%s: status=%d, want 500", name, rec.Code)
		}
		if body := rec.Body.String(); strings.Contains(body, "10.0.0.5") || strings.Contains(body, "not an error status") {
			t.Fatalf("%s: internal error text reached the client: %s", name, body)
		}
	}
}

func TestRPCRejectsInvalidAndDuplicateNames(t *testing.T) {
	b := New(nil)
	fn := func(context.Context, Caller, json.RawMessage) (any, error) { return nil, nil }
	if err := b.RPC("claim-daily_reward.v2", fn); err != nil {
		t.Fatal(err)
	}
	if err := b.RPC("claim-daily_reward.v2", fn); err == nil {
		t.Fatal("duplicate RPC route was accepted")
	}
	for _, name := range []string{"", ".", "..", "a/b", "{x}", "a b", "x...}"} {
		if err := b.RPC(name, fn); err == nil {
			t.Errorf("RPC(%q) was accepted", name)
		}
	}
	if err := b.RPC("ok", nil); err == nil {
		t.Error("nil RPC func was accepted")
	}
}

func TestMountNormalizesAndRejectsDuplicates(t *testing.T) {
	b := New(nil)
	var gotPath string
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusNoContent)
	})
	if err := b.Mount("/accounts", h); err != nil {
		t.Fatal(err)
	}
	if err := b.Mount("/accounts/", h); err == nil {
		t.Fatal("duplicate mount was accepted")
	}
	if rec := serve(b, "GET", "/accounts/v1/me", "", ""); rec.Code != http.StatusNoContent || gotPath != "/v1/me" {
		t.Fatalf("mount status=%d path=%q", rec.Code, gotPath)
	}
	for _, prefix := range []string{"", "/", "accounts/", "/a//b/", "/a/../b/", "/{svc}/", "/v1/rpc/", "/v1/rpc"} {
		if err := b.Mount(prefix, h); err == nil {
			t.Errorf("Mount(%q) was accepted", prefix)
		}
	}
	if err := b.Mount("/saves/", nil); err == nil {
		t.Error("nil handler was accepted")
	}
}
func TestMountRealtimeRoutesAndRejectsConflicts(t *testing.T) {
	b := New(nil)
	var gotPath string
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusNoContent)
	})
	if err := b.MountRealtime(nil); err == nil {
		t.Fatal("nil realtime handler accepted")
	}
	if err := b.MountRealtime(h); err != nil {
		t.Fatalf("MountRealtime: %v", err)
	}
	if err := b.MountRealtime(h); err == nil {
		t.Fatal("duplicate MountRealtime accepted")
	}
	if err := b.Mount("/v1/socket", h); err == nil {
		t.Fatal("colliding Mount(/v1/socket) accepted")
	}
	if err := b.Mount("/v1/notifications", h); err == nil {
		t.Fatal("colliding Mount(/v1/notifications) accepted")
	}
	if err := b.Mount("/v1/notifications/sub", h); err == nil {
		t.Fatal("colliding Mount(/v1/notifications/sub) accepted")
	}
	for _, target := range []string{"/v1/socket", "/v1/notifications", "/v1/notifications/42"} {
		gotPath = ""
		rec := serve(b, "GET", target, "", "")
		if rec.Code != http.StatusNoContent || gotPath != target {
			t.Fatalf("GET %s => status=%d path=%q", target, rec.Code, gotPath)
		}
	}

	b2 := New(nil)
	if err := b2.Mount("/v1/notifications/sub", h); err != nil {
		t.Fatalf("Mount(/v1/notifications/sub): %v", err)
	}
	if err := b2.MountRealtime(h); err == nil {
		t.Fatal("MountRealtime after Mount(/v1/notifications/sub) accepted")
	}
}

func TestMountSocialRoutesAndRejectsDuplicates(t *testing.T) {
	b := New(nil)
	if err := b.MountSocial(nil); err == nil {
		t.Fatal("nil social handler was accepted")
	}
	var gotMethod, gotPath string
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod, gotPath = r.Method, r.URL.Path
		w.WriteHeader(http.StatusNoContent)
	})
	if err := b.MountSocial(h); err != nil {
		t.Fatal(err)
	}
	if err := b.MountSocial(h); err == nil {
		t.Fatal("duplicate MountSocial was accepted")
	}
	if err := b.Mount("/v1/friends", h); err == nil {
		t.Fatal("conflicting Mount(/v1/friends) after MountSocial was accepted")
	}
	if err := b.Mount("/v1/groups", h); err == nil {
		t.Fatal("conflicting Mount(/v1/groups) after MountSocial was accepted")
	}
	for _, tc := range []struct {
		method, target string
	}{
		{"GET", "/v1/friends"},
		{"POST", "/v1/friends"},
		{"DELETE", "/v1/friends/ben"},
		{"GET", "/v1/friends/code"},
		{"POST", "/v1/friends/blocks"},
		{"POST", "/v1/friends/import"},
		{"GET", "/v1/groups"},
		{"PATCH", "/v1/groups/abc"},
		{"POST", "/v1/groups/abc/members/ben/kick"},
	} {
		rec := serve(b, tc.method, tc.target, "", "")
		if rec.Code != http.StatusNoContent || gotMethod != tc.method || gotPath != tc.target {
			t.Fatalf("%s %s: status=%d got=(%s %q)", tc.method, tc.target, rec.Code, gotMethod, gotPath)
		}
	}
}
