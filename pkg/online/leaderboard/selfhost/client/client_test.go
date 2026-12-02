package client

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestClientRequestsAndErrors(t *testing.T) {
	t.Parallel()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer token" {
			t.Errorf("authorization = %q", r.Header.Get("Authorization"))
		}
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/v1/boards":
			_, _ = w.Write([]byte(`{"boards":[{"name":"scores","order":"descending","reset":"allTime","current":{"id":"all"},"previous":[]}]}`))
		case r.URL.Path == "/v1/boards/missing/top":
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"unknown_board"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"unknown_board"}`))
		}
	}))
	defer server.Close()
	c, err := New(Options{URL: server.URL, Token: func(context.Context) (string, error) { return "token", nil }})
	if err != nil {
		t.Fatal(err)
	}
	boards, err := c.Boards(context.Background())
	if err != nil || len(boards) != 1 || boards[0].Name != "scores" {
		t.Fatalf("Boards = %#v, %v", boards, err)
	}
	_, err = c.Top(context.Background(), "missing", "", 0, 0)
	if !errors.Is(err, ErrUnknownBoard) {
		t.Fatalf("Top error = %v", err)
	}
}

func TestClientRejectsUnsafeURL(t *testing.T) {
	for _, raw := range []string{"", "http://example.com", "https://example.com/path?q=1"} {
		if _, err := New(Options{URL: raw, Token: func(context.Context) (string, error) { return "", nil }}); err == nil {
			t.Errorf("New(%q) succeeded", raw)
		}
	}
	if _, err := New(Options{URL: "http://localhost:8080", Token: nil}); err == nil || !strings.Contains(err.Error(), "Token") {
		t.Fatalf("missing token error = %v", err)
	}
}
