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
	req := httptest.NewRequest("POST", "/v1/rpc/hello", strings.NewReader(`{"x":1}`))
	req.Header.Set("Authorization", "Bearer ok")
	rec := httptest.NewRecorder()
	b.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestRPCStatusErrorsAndDuplicateRoutes(t *testing.T) {
	b := New(func(*http.Request) (Caller, error) { return Caller{AccountID: "a"}, nil })
	if err := b.RPC("reward", func(context.Context, Caller, json.RawMessage) (any, error) {
		return nil, StatusError{Code: http.StatusConflict, Err: errors.New("already claimed")}
	}); err != nil {
		t.Fatal(err)
	}
	if err := b.RPC("reward", func(context.Context, Caller, json.RawMessage) (any, error) { return nil, nil }); err == nil {
		t.Fatal("duplicate RPC route was accepted")
	}
	req := httptest.NewRequest("POST", "/v1/rpc/reward", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()
	b.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status=%d body=%s, want conflict", rec.Code, rec.Body.String())
	}
}

func TestMountNormalizesAndRejectsDuplicates(t *testing.T) {
	b := New(nil)
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusNoContent) })
	if err := b.Mount("/accounts", h); err != nil {
		t.Fatal(err)
	}
	if err := b.Mount("/accounts/", h); err == nil {
		t.Fatal("duplicate mount was accepted")
	}
	req := httptest.NewRequest("GET", "/accounts/profile", nil)
	rec := httptest.NewRecorder()
	b.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("mount status=%d", rec.Code)
	}
}
