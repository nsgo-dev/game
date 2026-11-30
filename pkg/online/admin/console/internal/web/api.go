package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// The service names console.json uses, as package console names them.
const (
	svcAccounts    = "accounts"
	svcCloudsave   = "cloudsave"
	svcLeaderboard = "leaderboard"
	svcServer      = "server"
)

// serviceOrder is the order the console lists services in.
var serviceOrder = []string{svcAccounts, svcCloudsave, svcLeaderboard, svcServer}

// The admin API's paths and headers (package admin).
const (
	sessionPath  = "/admin/v1/session"
	whoamiPath   = "/admin/v1/whoami"
	csrfHeader   = "X-CSRF-Token"
	reasonHeader = "X-Admin-Reason"
)

// requestTimeout bounds one call of the admin API.
const requestTimeout = 30 * time.Second

// httpClient makes the console's calls. In a browser the page's fetch keeps the session cookies; a test gives it a cookie jar and a transport of its own.
var httpClient = &http.Client{Timeout: requestTimeout}

// pageOrigin is the origin the console was loaded from, such as https://admin.example.com; empty reads it from the app's address. A test sets it.
var pageOrigin = ""

// consoleConfig is what /admin/console.json answers (package console).
type consoleConfig struct {
	Title    string            `json:"title"`
	Service  string            `json:"service"`
	Services map[string]string `json:"services"`
}

// identity is what sign-in and whoami answer.
type identity struct {
	Service     string   `json:"service"`
	Operator    string   `json:"operator"`
	Role        string   `json:"role"`
	Permissions []string `json:"permissions"`
	Via         string   `json:"via"`
	CSRF        string   `json:"csrf"`
	Expires     string   `json:"expires"`
}

// can reports whether one of the identity's permission patterns grants permission, as admin.Allows decides.
func (id *identity) can(permission string) bool {
	if id == nil {
		return false
	}
	for _, pattern := range id.Permissions {
		if allows(pattern, permission) {
			return true
		}
	}
	return false
}

// allows is admin.Allows: "*", "<service>.*", "*.<action>" or an exact permission.
func allows(pattern, permission string) bool {
	if pattern == "*" || pattern == permission {
		return true
	}
	ps, pa, ok := strings.Cut(pattern, ".")
	if !ok {
		return false
	}
	service, action, ok := strings.Cut(permission, ".")
	if !ok {
		return false
	}
	return (ps == "*" || ps == service) && (pa == "*" || pa == action)
}

// apiError is an admin API call that did not succeed: its HTTP status and the error code of its body, or the transport's error.
type apiError struct {
	Status int
	Code   string
	Err    error
}

func (e *apiError) Error() string {
	switch {
	case e.Err != nil:
		return e.Err.Error()
	case e.Code != "":
		return fmt.Sprintf("%d %s", e.Status, e.Code)
	}
	return fmt.Sprintf("HTTP %d", e.Status)
}

// statusOf returns err's HTTP status, 0 when it has none.
func statusOf(err error) int {
	var e *apiError
	if errors.As(err, &e) {
		return e.Status
	}
	return 0
}

// service is one service's admin listener as the console reaches it.
type service struct {
	name string
	// base is the listener's origin, empty for the console's own.
	base string
	// who is the signed-in operator, nil while signed out.
	who *core.Signal[*identity]
}

// url returns the absolute URL of path on the service's listener.
func (s *service) url(path string) string {
	if s.base != "" {
		return s.base + path
	}
	return origin() + path
}

// origin returns the console's own origin.
func origin() string { return pageOrigin }

// request is one call of an admin API.
type request struct {
	method string
	path   string
	query  url.Values
	body   any
	// reason goes in the reason header, percent-encoded.
	reason string
	// csrf is the session's CSRF token, sent on a call that changes something.
	csrf string
}

// do makes the call on s, decoding a JSON answer into out (when not nil), or keeping the raw body when out is a *[]byte. It runs off the engine's goroutine.
func (s *service) do(ctx context.Context, rq request, out any) error {
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	target := s.url(rq.path)
	if len(rq.query) > 0 {
		target += "?" + rq.query.Encode()
	}
	var body io.Reader
	if rq.body != nil {
		data, err := json.Marshal(rq.body)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, rq.method, target, body)
	if err != nil {
		return err
	}
	if rq.body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if rq.method != http.MethodGet && rq.csrf != "" {
		req.Header.Set(csrfHeader, rq.csrf)
	}
	if rq.reason != "" {
		req.Header.Set(reasonHeader, url.QueryEscape(rq.reason))
	}
	withCredentials(req, s.base != "")
	resp, err := httpClient.Do(req)
	if err != nil {
		return &apiError{Err: err}
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return &apiError{Status: resp.StatusCode, Err: err}
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(data, &e)
		return &apiError{Status: resp.StatusCode, Code: e.Error}
	}
	switch o := out.(type) {
	case nil:
		return nil
	case *[]byte:
		*o = data
		return nil
	default:
		if len(data) == 0 {
			return nil
		}
		return json.Unmarshal(data, out)
	}
}

// fetchConfig reads the console's configuration from its own origin.
func fetchConfig(ctx context.Context) (consoleConfig, error) {
	var c consoleConfig
	own := &service{}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, own.url("/admin/console.json"), nil)
	if err != nil {
		return c, err
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return c, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return c, &apiError{Status: resp.StatusCode}
	}
	err = json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&c)
	return c, err
}

// The admin API's answers the pages read.

type suspension struct {
	Since  string `json:"since"`
	Until  string `json:"until"`
	Reason string `json:"reason"`
	By     string `json:"by"`
	Active bool   `json:"active"`
}

type account struct {
	ID         string      `json:"id"`
	Email      string      `json:"email"`
	Created    string      `json:"created"`
	Suspension *suspension `json:"suspension"`
}

type accountIdentity struct {
	Provider string `json:"provider"`
	Subject  string `json:"subject"`
}

type accountSession struct {
	ID      string `json:"id"`
	Created string `json:"created"`
}

type accountDetail struct {
	account
	Guest      bool              `json:"guest"`
	Identities []accountIdentity `json:"identities"`
	Sessions   []accountSession  `json:"sessions"`
}

type accountPage struct {
	Accounts []account `json:"accounts"`
	Next     string    `json:"next"`
}

type saveVersion struct {
	Slot    string `json:"slot"`
	Version int64  `json:"version"`
	Deleted bool   `json:"deleted"`
	Hash    string `json:"hash"`
	Size    int64  `json:"size"`
	Created string `json:"created"`
}

type saveStats struct {
	Accounts int64 `json:"accounts"`
	Slots    int64 `json:"slots"`
	Bytes    int64 `json:"bytes"`
}

type period struct {
	ID      string `json:"id"`
	Start   string `json:"start"`
	End     string `json:"end"`
	Entries int    `json:"entries"`
}

type board struct {
	Name     string   `json:"name"`
	Reset    string   `json:"reset"`
	Current  period   `json:"current"`
	Previous []period `json:"previous"`
	Hidden   int      `json:"hidden"`
}

type boardEntry struct {
	Rank     int    `json:"rank"`
	Account  string `json:"account"`
	Score    int64  `json:"score"`
	Subscore int64  `json:"subscore"`
	Achieved string `json:"achieved"`
	Hidden   bool   `json:"hidden"`
}

type boardPage struct {
	Board   string       `json:"board"`
	Period  period       `json:"period"`
	Total   int          `json:"total"`
	Entries []boardEntry `json:"entries"`
}

type runtimeInfo struct {
	Goroutines     int    `json:"goroutines"`
	HeapBytes      uint64 `json:"heapBytes"`
	HeapInUse      uint64 `json:"heapInUse"`
	NumGC          uint32 `json:"numGC"`
	GCPauseTotalNs uint64 `json:"gcPauseTotalNs"`
}

type liveMatch struct {
	Name     string `json:"name"`
	Rate     int    `json:"rate"`
	Ticks    uint64 `json:"ticks"`
	Overruns uint64 `json:"overruns"`
}

type liveRoom struct {
	ID      uint64 `json:"id"`
	State   string `json:"state"`
	Members int    `json:"members"`
	Created string `json:"created"`
}

type livePeer struct {
	ID    uint64 `json:"id"`
	Room  uint64 `json:"room"`
	Inbox int    `json:"inbox"`
}

type auditRecord struct {
	Time    string         `json:"time"`
	Actor   string         `json:"actor"`
	Action  string         `json:"action"`
	Subject string         `json:"subject"`
	Data    map[string]any `json:"data"`
}

type auditPage struct {
	Records []auditRecord `json:"records"`
	Next    string        `json:"next"`
	Corrupt int           `json:"corrupt"`
}

type operatorInfo struct {
	ID   string `json:"id"`
	Role string `json:"role"`
	// Password and TOTP are absent unless the operator reading them has operators.read.auth.
	Password        *bool  `json:"password"`
	TOTP            *bool  `json:"totp"`
	TokensNotBefore string `json:"tokensNotBefore"`
}

type operatorsPage struct {
	Operators []operatorInfo      `json:"operators"`
	Roles     map[string][]string `json:"roles"`
}

type healthReport struct {
	Service string `json:"service"`
	Ready   bool   `json:"ready"`
	Error   string `json:"error"`
	Metrics string `json:"metrics"`
}
