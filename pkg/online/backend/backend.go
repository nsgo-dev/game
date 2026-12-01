// Package backend is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package backend composes online service handlers and compiled game RPCs in one embeddable HTTP handler.
package backend

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"path"
	"strings"
)

// maxRPCBody is the largest JSON request body an RPC accepts.
const maxRPCBody = 1 << 20

// Caller identifies the authenticated account invoking an RPC.
type Caller struct{ AccountID string }

// RPCFunc handles one game-defined JSON RPC.
type RPCFunc func(context.Context, Caller, json.RawMessage) (any, error)

// BeforeHook runs after RPC authentication and JSON decoding, before the game RPC. It returns a replacement JSON value, nil to keep the body unchanged, or an error. A StatusError exposes a safe 4xx or 5xx response to the caller; a replacement that is not valid JSON is answered with 500, as any other error is.
type BeforeHook func(context.Context, Caller, string, json.RawMessage) (json.RawMessage, error)

// AfterHook runs after a game RPC returns a result and before that result is encoded. It cannot change the response or reject the call.
type AfterHook func(context.Context, Caller, string, json.RawMessage, any)

// StatusError lets a game RPC choose its HTTP error status. Its message is sent to the client, so it must be safe to show.
type StatusError struct {
	Code int
	Err  error
}

// Error returns the wrapped error's message, or the status text when Err is nil.
func (e StatusError) Error() string {
	if e.Err == nil {
		return http.StatusText(e.Code)
	}
	return e.Err.Error()
}

// Unwrap returns the wrapped error.
func (e StatusError) Unwrap() error { return e.Err }

// Backend is an embeddable service mux. Hooks and service-specific auth remain owned by the mounted handlers, while RPC authorization is supplied by the auth function given to New. Register mounts and RPCs before serving; registration is not safe to run concurrently with itself or with ServeHTTP.
type Backend struct {
	mux    *http.ServeMux
	auth   func(*http.Request) (Caller, error)
	mounts map[string]struct{}
	rpcs   map[string]struct{}
	before []BeforeHook
	after  []AfterHook
}

// New returns an empty backend. Auth is required for RPC calls and may inspect the request's bearer token using the application's verifier.
func New(auth func(*http.Request) (Caller, error)) *Backend {
	return &Backend{mux: http.NewServeMux(), auth: auth, mounts: make(map[string]struct{}), rpcs: make(map[string]struct{})}
}

// Mount mounts an existing service handler below prefix, such as /accounts/. The handler sees request paths with the prefix removed. A prefix without a trailing slash gets one; a prefix of "/", one that is not a clean path, one under /v1/rpc/, or one with characters other than letters, digits, '-', '_', '.' and '/' is refused, as is a prefix mounted twice.
func (b *Backend) Mount(prefix string, h http.Handler) error {
	if b == nil || b.mux == nil || h == nil || !strings.HasPrefix(prefix, "/") || prefix == "/" || !validPath(prefix) {
		return errors.New("backend: invalid mount")
	}
	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	if path.Clean(prefix)+"/" != prefix || strings.HasPrefix(prefix, "/v1/rpc/") {
		return errors.New("backend: invalid mount")
	}
	if b.mounts == nil {
		b.mounts = make(map[string]struct{})
	}
	if _, exists := b.mounts[prefix]; exists {
		return errors.New("backend: duplicate mount")
	}
	b.mux.Handle(prefix, http.StripPrefix(strings.TrimSuffix(prefix, "/"), h))
	b.mounts[prefix] = struct{}{}
	return nil
}

// AddBeforeHook registers a hook for every RPC. Hooks run in registration order. Register hooks before serving; registration is not safe to run concurrently with ServeHTTP.
func (b *Backend) AddBeforeHook(fn BeforeHook) error {
	if b == nil || b.mux == nil || fn == nil {
		return errors.New("backend: invalid before hook")
	}
	b.before = append(b.before, fn)
	return nil
}

// AddAfterHook registers a hook for every successful RPC. Hooks run in registration order after the RPC returns and before its result is encoded. Register hooks before serving; registration is not safe to run concurrently with ServeHTTP.
func (b *Backend) AddAfterHook(fn AfterHook) error {
	if b == nil || b.mux == nil || fn == nil {
		return errors.New("backend: invalid after hook")
	}
	b.after = append(b.after, fn)
	return nil
}

// RPC registers POST /v1/rpc/name. Name is made of letters, digits, '-', '_' and '.', is not "." or "..", and each name is registered once.
//
// The handler's result is encoded as JSON. A StatusError with a 4xx or 5xx code is answered with that code and its message; any other error is answered with 500 and a generic message, so internal error text never reaches the client.
func (b *Backend) RPC(name string, fn RPCFunc) error {
	if b == nil || b.mux == nil || fn == nil || name == "" || name == "." || name == ".." || strings.Contains(name, "/") || !validPath(name) {
		return errors.New("backend: invalid rpc")
	}
	if b.rpcs == nil {
		b.rpcs = make(map[string]struct{})
	}
	if _, exists := b.rpcs[name]; exists {
		return errors.New("backend: duplicate rpc")
	}
	b.rpcs[name] = struct{}{}
	b.mux.HandleFunc("POST /v1/rpc/"+name, func(w http.ResponseWriter, r *http.Request) {
		if b.auth == nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		caller, err := b.auth(r)
		if err != nil {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRPCBody))
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		if _, err := dec.Token(); !errors.Is(err, io.EOF) {
			http.Error(w, "bad request", http.StatusBadRequest)
			return
		}
		for _, hook := range b.before {
			rewritten, err := hook(r.Context(), caller, name, raw)
			if err != nil {
				writeRPCError(w, err)
				return
			}
			if rewritten == nil {
				continue
			}
			if !json.Valid(rewritten) {
				http.Error(w, "internal error", http.StatusInternalServerError)
				return
			}
			raw = rewritten
		}
		result, err := fn(r.Context(), caller, raw)
		if err != nil {
			writeRPCError(w, err)
			return
		}
		for _, hook := range b.after {
			hook(r.Context(), caller, name, raw, result)
		}
		body, err := json.Marshal(result)
		if err != nil {
			http.Error(w, "internal error", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(append(body, '\n'))
	})
	return nil
}

func writeRPCError(w http.ResponseWriter, err error) {
	var status StatusError
	if errors.As(err, &status) && status.Code >= 400 && status.Code <= 599 {
		http.Error(w, status.Error(), status.Code)
		return
	}
	http.Error(w, "internal error", http.StatusInternalServerError)
}

// ServeHTTP serves mounted services and RPCs.
func (b *Backend) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if b == nil || b.mux == nil {
		http.NotFound(w, r)
		return
	}
	b.mux.ServeHTTP(w, r)
}

// validPath reports whether s holds only characters that ServeMux treats literally, so a mount or RPC name can never become a wildcard pattern.
func validPath(s string) bool {
	for _, c := range s {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '_', c == '.', c == '/':
		default:
			return false
		}
	}
	return true
}
