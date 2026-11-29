package liveops

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

type memSecret struct {
	mu sync.Mutex
	v  map[string]string
}

func (m *memSecret) Get(k string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.v[k]
	return v, ok
}
func (m *memSecret) Set(k, v string) error { m.mu.Lock(); defer m.mu.Unlock(); m.v[k] = v; return nil }
func (m *memSecret) Delete(k string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.v, k)
	return nil
}
func TestAccountRestoresAndRefreshesOnce(t *testing.T) {
	ms := &memSecret{v: map[string]string{"session": "s1"}}
	var mu sync.Mutex
	calls := 0
	sv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		mu.Unlock()
		json.NewEncoder(w).Encode(map[string]any{"account": "a1", "session": "s1", "token": "t1", "expires": time.Now().Add(time.Hour)})
	}))
	defer sv.Close()
	a := NewAccount(AccountOptions{URL: sv.URL, Audience: "game", Secrets: ms, SecretsKey: "session"})
	var wg sync.WaitGroup
	for range 10 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if tok, err := a.Token(context.Background()); err != nil || tok != "t1" {
				t.Errorf("token=%q err=%v", tok, err)
			}
		}()
	}
	wg.Wait()
	mu.Lock()
	defer mu.Unlock()
	if calls != 1 {
		t.Fatalf("refresh calls=%d", calls)
	}
}

func TestAccountLinkIdentityConflictNamesProvider(t *testing.T) {
	sv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/refresh":
			json.NewEncoder(w).Encode(map[string]any{"account": "a1", "session": "s1", "token": "service", "expires": time.Now().Add(time.Hour)})
		case "/v1/link/identity":
			if r.Header.Get("Authorization") != "Bearer service" {
				t.Errorf("link authorization = %q", r.Header.Get("Authorization"))
			}
			w.WriteHeader(http.StatusConflict)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
		}
	}))
	defer sv.Close()
	a := NewAccount(AccountOptions{URL: sv.URL, Audience: "game", Secrets: &memSecret{v: map[string]string{"session": "s1"}}, SecretsKey: "session"})
	err := a.LinkIdentity(context.Background(), "steam", "ticket")
	var conflict *AccountConflict
	if !errors.As(err, &conflict) || conflict.Provider != "steam" {
		t.Fatalf("err = %v, want an AccountConflict for steam", err)
	}
}

func TestAccountRefreshAfterSignOutDoesNotRestoreAccount(t *testing.T) {
	release := make(chan struct{})
	started := make(chan struct{})
	sv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/refresh" {
			close(started)
			<-release
			json.NewEncoder(w).Encode(map[string]any{"account": "a1", "session": "s1", "token": "t1", "expires": time.Now().Add(time.Hour)})
		}
	}))
	defer sv.Close()
	a := NewAccount(AccountOptions{URL: sv.URL, Audience: "game", Secrets: &memSecret{v: map[string]string{"session": "s1"}}, SecretsKey: "session"})
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = a.Token(context.Background())
	}()
	<-started
	if err := a.SignOut(context.Background()); err != nil {
		t.Fatal(err)
	}
	close(release)
	<-done
	if id := a.ProfileID(); id != "" {
		t.Fatalf("ProfileID after SignOut = %q, want empty", id)
	}
	if _, err := a.Token(context.Background()); !errors.Is(err, ErrSignedOut) {
		t.Fatalf("Token after SignOut: %v, want ErrSignedOut", err)
	}
}
