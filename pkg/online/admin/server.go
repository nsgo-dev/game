package admin

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nsgo-dev/game/pkg/online/accounts/authtoken"
	"github.com/nsgo-dev/game/pkg/online/audit"
	"github.com/nsgo-dev/game/pkg/online/internal/passhash"
)

// The routes every Server serves itself.
const (
	// SessionPath is where an operator signs in (POST) and out (DELETE).
	SessionPath = "/admin/v1/session"
	// WhoamiPath answers GET with the signed-in operator, its role and permissions.
	WhoamiPath = "/admin/v1/whoami"
	// AuditPath answers GET with audit records, for operators with PermAuditRead.
	AuditPath = "/admin/v1/audit"
	// RoutePrefix is the prefix of every admin route.
	RoutePrefix = "/admin/v1/"
)

// Header and cookie names.
const (
	// CSRFHeader carries the session's CSRF token on every state-changing request made with a session cookie.
	CSRFHeader = "X-CSRF-Token"
	// CookieName is the session cookie's name.
	CookieName = "nsgo_admin"
)

// Audit actions the Server writes itself.
const (
	// ActionSignIn is a successful sign-in.
	ActionSignIn = "admin.signin"
	// ActionSignInFailed is a refused sign-in: a wrong operator, password or TOTP code, a replayed code, or a locked operator.
	ActionSignInFailed = "admin.signin.failed"
	// ActionSignOut is a sign-out.
	ActionSignOut = "admin.signout"
	// ActionDenied is a refused request: no or an invalid session or token on a state-changing request, a failed CSRF check, or a missing permission. Its data names the reason and, for a missing permission, the permission.
	ActionDenied = "admin.denied"
)

// Sign-in throttling: after maxFailures refused sign-ins in a row an operator ID is locked for lockout, and at most hashSlots password checks run at once.
const (
	maxFailures = 5
	lockout     = 5 * time.Minute
	hashSlots   = 2
	// maxFailureEntries bounds the failure table, which also holds IDs that are not operators.
	maxFailureEntries = 10000
	// maxSessionsPerOperator is how many sessions one operator keeps; a new sign-in ends the oldest beyond it.
	maxSessionsPerOperator = 10
	// maxSignInBody is the largest sign-in request body.
	maxSignInBody = 4 << 10
)

var (
	// ErrUnauthenticated reports a request with no valid session or token.
	ErrUnauthenticated = errors.New("admin: unauthenticated")
	// ErrCSRF reports a state-changing request on a session that does not come from an allowed origin or does not carry the session's CSRF token.
	ErrCSRF = errors.New("admin: CSRF check failed")
)

// AuditLog receives the records a Server writes. *audit.Writer is one.
type AuditLog interface {
	Log(audit.Record)
}

// Authorizer authenticates an admin request. It returns the operator behind the request, ErrUnauthenticated when there is none, or ErrCSRF when a state-changing request on a session fails the CSRF check; only a nil error lets the request proceed. *Server is one; gameserver.Inspector and the command registry take one.
type Authorizer interface {
	Authorize(r *http.Request) (*Principal, error)
}

// DenialRecorder is an Authorizer that also records refusals; Require calls it when a principal lacks a permission.
type DenialRecorder interface {
	RecordDenial(r *http.Request, p *Principal, permission string)
}

// Require authorizes r with a and checks that the principal has permission, answering 401 (no or an invalid session or token), 403 with "csrf" (a failed CSRF check) or 403 with "forbidden" (a missing permission, recorded when a is a DenialRecorder) and returning false when it may not proceed. A nil a refuses every request with 401.
func Require(a Authorizer, w http.ResponseWriter, r *http.Request, permission string) (*Principal, bool) {
	if a == nil {
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return nil, false
	}
	p, err := a.Authorize(r)
	switch {
	case errors.Is(err, ErrCSRF):
		writeError(w, http.StatusForbidden, "csrf")
		return nil, false
	case err != nil || p == nil:
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return nil, false
	}
	if !p.Can(permission) {
		if d, ok := a.(DenialRecorder); ok {
			d.RecordDenial(r, p, permission)
		}
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden", "permission": permission})
		return nil, false
	}
	return p, true
}

// Options configure a Server.
type Options struct {
	// Service names the service the listener belongs to, such as "accounts"; whoami reports it.
	Service string
	// Operators is the operators file. Required; SetOperators replaces it while the server runs.
	Operators *Operators
	// TOTP holds the secrets of the operators with totp: required; nil when none requires TOTP.
	TOTP *TOTPSecrets
	// Tokens verifies operator bearer tokens: a verifier for AdminAudience built from the account service's key set (authtoken.NewVerifierFor). Nil refuses bearer tokens, so operators sign in with sessions only.
	Tokens *authtoken.Verifier
	// Audit receives a record of every state-changing request and of every refusal. Required.
	Audit AuditLog
	// AuditDir is the directory GET /admin/v1/audit reads, the one Audit writes to; empty answers that route with 404.
	AuditDir string
	// AllowedOrigins are the web origins of an operator console; see Config.AllowedOrigins.
	AllowedOrigins []string
	// SessionTTL is how long a session lasts from sign-in; zero means DefaultSessionTTL.
	SessionTTL time.Duration
	// IdleTimeout ends a session idle this long; zero means DefaultIdleTimeout or SessionTTL, whichever is shorter.
	IdleTimeout time.Duration
	// Now is the clock; nil uses time.Now.
	Now func() time.Time
	// Rand fills session IDs and CSRF tokens; nil uses crypto/rand.
	Rand io.Reader
	// Logger receives operational errors; nil discards them.
	Logger *slog.Logger
}

// Route is an operator route a service adds with Handle.
type Route struct {
	// Method is GET, POST, PUT, PATCH or DELETE.
	Method string
	// Path is an http.ServeMux path pattern under RoutePrefix, such as "/admin/v1/accounts/{id}/suspend"; the handler reads its wildcards with r.PathValue.
	Path string
	// Permission is the permission the route requires, "<service>.<action>".
	Permission string
	// Action is the audit record's action, "<service>.<action>"; empty means Permission.
	Action string
	// AuditReads also audits the route when its method is GET, for reads of personal data such as a save's payload.
	AuditReads bool
	// Handler serves the request once the operator is authorized. It names what it acted on with Call.SetSubject and adds details with Call.Set; the Server writes the audit record after it returns.
	Handler func(w http.ResponseWriter, r *http.Request, c *Call)
}

// Call is one authorized request to a Route: the operator and what the audit record will say.
type Call struct {
	// Principal is the operator making the request.
	Principal *Principal
	subject   string
	data      map[string]any
}

// SetSubject names what the call acts on in its audit record, such as "account:123" or "board:weekly/acct-9".
func (c *Call) SetSubject(subject string) { c.subject = subject }

// Set adds a detail to the call's audit record. The keys method, path, status and via are the Server's own.
func (c *Call) Set(key string, value any) {
	if c.data == nil {
		c.data = make(map[string]any)
	}
	c.data[key] = value
}

// directory is the operators and TOTP secrets in force.
type directory struct {
	ops  *Operators
	totp *TOTPSecrets
}

// session is one signed-in operator's session.
type session struct {
	operator string
	// password is the operator's password hash at sign-in; a changed password ends the session.
	password string
	csrf     string
	created  time.Time
	seen     time.Time
}

// failure counts an ID's refused sign-ins in a row.
type failure struct {
	count int
	until time.Time
}

// Server is the handler of a service's admin listener. It is safe for concurrent use; register routes with Handle before serving.
type Server struct {
	service  string
	tokens   *authtoken.Verifier
	audit    AuditLog
	auditDir string
	origins  []string
	ttl      time.Duration
	idle     time.Duration
	now      func() time.Time
	rand     io.Reader
	log      *slog.Logger
	mux      *http.ServeMux
	paths    map[string]bool
	dir      atomic.Pointer[directory]
	hashes   chan struct{}
	// dummy is a hash checked for an unknown operator, so a refusal takes as long whether or not the operator exists.
	dummy string

	mu       sync.Mutex
	sessions map[[32]byte]*session
	failures map[string]*failure
	// lastStep is the TOTP time step each operator last signed in with; a code of that step or an earlier one is refused, so a code cannot be replayed.
	lastStep map[string]uint64
}

// New returns a Server with the built-in routes.
func New(o Options) (*Server, error) {
	if o.Operators == nil {
		return nil, errors.New("admin: Options.Operators is nil")
	}
	if o.Audit == nil {
		return nil, errors.New("admin: Options.Audit is nil")
	}
	if o.Tokens != nil && o.Tokens.Audience() != authtoken.AdminAudience {
		return nil, fmt.Errorf("admin: Options.Tokens accepts audience %q, want %q", o.Tokens.Audience(), authtoken.AdminAudience)
	}
	cfg := Config{SessionTTL: Duration(o.SessionTTL), IdleTimeout: Duration(o.IdleTimeout)}
	if err := cfg.validateLifetimes(); err != nil {
		return nil, err
	}
	s := &Server{
		service:  o.Service,
		tokens:   o.Tokens,
		audit:    o.Audit,
		auditDir: o.AuditDir,
		origins:  slices.Clone(o.AllowedOrigins),
		ttl:      cfg.sessionTTL(),
		idle:     cfg.idleTimeout(),
		now:      o.Now,
		rand:     o.Rand,
		log:      o.Logger,
		mux:      http.NewServeMux(),
		paths:    make(map[string]bool),
		hashes:   make(chan struct{}, hashSlots),
		sessions: make(map[[32]byte]*session),
		failures: make(map[string]*failure),
		lastStep: make(map[string]uint64),
	}
	if s.now == nil {
		s.now = time.Now
	}
	if s.rand == nil {
		s.rand = rand.Reader
	}
	if s.log == nil {
		s.log = slog.New(slog.DiscardHandler)
	}
	if err := s.SetOperators(o.Operators, o.TOTP); err != nil {
		return nil, err
	}
	dummy, err := passhash.Hash("", passwordParams, s.rand)
	if err != nil {
		return nil, err
	}
	s.dummy = dummy
	s.mux.HandleFunc("POST "+SessionPath, s.signIn)
	s.mux.HandleFunc("DELETE "+SessionPath, s.signOut)
	s.mux.HandleFunc("GET "+WhoamiPath, s.whoami)
	s.mux.HandleFunc("GET "+AuditPath, s.readAudit)
	for _, p := range []string{SessionPath, WhoamiPath, AuditPath} {
		s.paths[p] = true
	}
	return s, nil
}

// validateLifetimes checks the session TTL and idle timeout alone.
func (c *Config) validateLifetimes() error {
	return (&Config{Addr: "-", Operators: "-", Audit: "-", SessionTTL: c.SessionTTL, IdleTimeout: c.IdleTimeout}).Validate("")
}

// SetOperators replaces the operators and TOTP secrets in force, after checking that they match: a secret for every operator with totp: required and none for anyone else. Sessions of operators no longer in the file, or whose password changed, end with their next request.
func (s *Server) SetOperators(ops *Operators, totp *TOTPSecrets) error {
	if err := ops.Validate(); err != nil {
		return err
	}
	if totp != nil {
		if err := totp.Validate(); err != nil {
			return err
		}
	}
	if err := checkPair(ops, totp, "TOTP secrets file"); err != nil {
		return err
	}
	s.dir.Store(&directory{ops: ops, totp: totp})
	return nil
}

// Handle adds a route. It refuses a route with an unknown method, a path outside RoutePrefix or one of the Server's own, an invalid permission or action, or no handler, and a pattern that conflicts with one already added.
func (s *Server) Handle(rt Route) (err error) {
	switch rt.Method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		return fmt.Errorf("admin: route %s %s: unsupported method", rt.Method, rt.Path)
	}
	if !strings.HasPrefix(rt.Path, RoutePrefix) || s.paths[rt.Path] {
		return fmt.Errorf("admin: route %s %s: path must be under %s and not one of the server's own", rt.Method, rt.Path, RoutePrefix)
	}
	if !validPermission(rt.Permission) {
		return fmt.Errorf("admin: route %s %s: permission %q is not service.action", rt.Method, rt.Path, rt.Permission)
	}
	if rt.Action != "" && !validPermission(rt.Action) {
		return fmt.Errorf("admin: route %s %s: action %q is not service.action", rt.Method, rt.Path, rt.Action)
	}
	if rt.Handler == nil {
		return fmt.Errorf("admin: route %s %s: no handler", rt.Method, rt.Path)
	}
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("admin: route %s %s: %v", rt.Method, rt.Path, v)
		}
	}()
	s.mux.Handle(rt.Method+" "+rt.Path, s.route(rt))
	return nil
}

// Mount serves h for every path under prefix, a path under RoutePrefix ending in "/" (such as "/admin/v1/pprof/") or a single path (such as "/admin/v1/runtime"), for a handler that authorizes its requests itself with the Server as its Authorizer, as gameserver.Inspector does. It refuses the Server's own paths and a pattern that conflicts with one already added.
func (s *Server) Mount(prefix string, h http.Handler) (err error) {
	if !strings.HasPrefix(prefix, RoutePrefix) || prefix == RoutePrefix || s.paths[prefix] || h == nil {
		return fmt.Errorf("admin: mount %s: path must be under %s, not one of the server's own, with a handler", prefix, RoutePrefix)
	}
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("admin: mount %s: %v", prefix, v)
		}
	}()
	s.mux.Handle(prefix, h)
	return nil
}

// route wraps a Route's handler with authorization, the permission check and the audit record.
func (s *Server) route(rt Route) http.Handler {
	action := rt.Action
	if action == "" {
		action = rt.Permission
	}
	audited := rt.Method != http.MethodGet || rt.AuditReads
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := s.require(w, r, rt.Permission)
		if !ok {
			return
		}
		c := &Call{Principal: p}
		sw := &statusWriter{ResponseWriter: w}
		rt.Handler(sw, r, c)
		if audited {
			data := c.data
			if data == nil {
				data = make(map[string]any, 4)
			}
			data["method"], data["path"], data["status"], data["via"] = r.Method, r.URL.Path, sw.code(), p.Via
			s.audit.Log(audit.Record{Actor: p.Actor(), Action: action, Subject: c.subject, Data: data})
		}
	})
}

// require is Require with the Server's refusals audited: a missing permission and a failed CSRF check always, a missing or invalid session or token on a state-changing request. An empty permission admits any operator.
func (s *Server) require(w http.ResponseWriter, r *http.Request, permission string) (*Principal, bool) {
	p, err := s.Authorize(r)
	switch {
	case errors.Is(err, ErrCSRF):
		s.denied(r, p, "csrf", permission)
		writeError(w, http.StatusForbidden, "csrf")
		return nil, false
	case err != nil:
		if unsafeMethod(r.Method) {
			s.denied(r, nil, "unauthenticated", permission)
		}
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return nil, false
	case permission != "" && !p.Can(permission):
		s.RecordDenial(r, p, permission)
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "forbidden", "permission": permission})
		return nil, false
	}
	return p, true
}

// ServeHTTP answers CORS preflight requests from the allowed origins, then serves the built-in routes and the ones added with Handle. Every response is marked uncacheable.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if origin := r.Header.Get("Origin"); origin != "" {
		w.Header().Add("Vary", "Origin")
		allowed := slices.Contains(s.origins, origin)
		if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
			if !allowed {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			h := w.Header()
			h.Set("Access-Control-Allow-Origin", origin)
			h.Set("Access-Control-Allow-Credentials", "true")
			h.Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE")
			h.Set("Access-Control-Allow-Headers", "Authorization, Content-Type, "+CSRFHeader)
			h.Set("Access-Control-Max-Age", "600")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if allowed {
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
		}
	}
	if !strings.HasPrefix(r.URL.Path, RoutePrefix) {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	s.mux.ServeHTTP(w, r)
}

// Authorize returns the operator behind r: a bearer token for AdminAudience whose subject is "op:<id>" of an operator in the file, or a live session cookie of an operator whose password has not changed since sign-in. A state-changing request on a session must come from an allowed origin (or the listener's own) and carry the session's CSRF token; otherwise Authorize returns ErrCSRF with the session's operator, for the refusal's audit record.
func (s *Server) Authorize(r *http.Request) (*Principal, error) {
	dir := s.dir.Load()
	if h := r.Header.Get("Authorization"); h != "" {
		tok, ok := strings.CutPrefix(h, "Bearer ")
		if !ok || s.tokens == nil {
			return nil, ErrUnauthenticated
		}
		claims, err := s.tokens.Verify(tok)
		if err != nil {
			return nil, ErrUnauthenticated
		}
		id, ok := strings.CutPrefix(claims.Subject, "op:")
		if !ok {
			return nil, ErrUnauthenticated
		}
		op, ok := dir.ops.Operator(id)
		if !ok {
			return nil, ErrUnauthenticated
		}
		return dir.principal(op, "token"), nil
	}
	sess, key, ok := s.session(r)
	if !ok {
		return nil, ErrUnauthenticated
	}
	op, ok := dir.ops.Operator(sess.operator)
	if !ok || op.Password != sess.password {
		s.mu.Lock()
		delete(s.sessions, key)
		s.mu.Unlock()
		return nil, ErrUnauthenticated
	}
	if unsafeMethod(r.Method) {
		if !s.originAllowed(r, false) || subtle.ConstantTimeCompare([]byte(r.Header.Get(CSRFHeader)), []byte(sess.csrf)) != 1 {
			return dir.principal(op, "session"), ErrCSRF
		}
	}
	return dir.principal(op, "session"), nil
}

// RecordDenial writes an ActionDenied record for a principal that lacks permission.
func (s *Server) RecordDenial(r *http.Request, p *Principal, permission string) {
	s.denied(r, p, "permission", permission)
}

func (s *Server) denied(r *http.Request, p *Principal, reason, permission string) {
	actor := "anonymous"
	if p != nil {
		actor = p.Actor()
	}
	data := map[string]any{"reason": reason, "method": r.Method, "path": r.URL.Path}
	if permission != "" {
		data["permission"] = permission
	}
	s.audit.Log(audit.Record{Actor: actor, Action: ActionDenied, Subject: r.URL.Path, Data: data})
}

func (d *directory) principal(op Operator, via string) *Principal {
	perms, _ := d.ops.Permissions(op.Role)
	return &Principal{Operator: op.ID, Role: op.Role, Permissions: perms, Via: via}
}

// session returns r's live session and its key, refreshing its idle timer.
func (s *Server) session(r *http.Request) (*session, [32]byte, bool) {
	c, err := r.Cookie(CookieName)
	if err != nil || c.Value == "" {
		return nil, [32]byte{}, false
	}
	key := sha256.Sum256([]byte(c.Value))
	now := s.now()
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[key]
	if !ok {
		return nil, key, false
	}
	if !now.Before(sess.created.Add(s.ttl)) || !now.Before(sess.seen.Add(s.idle)) {
		delete(s.sessions, key)
		return nil, key, false
	}
	sess.seen = now
	cp := *sess
	return &cp, key, true
}

func unsafeMethod(m string) bool {
	return m != http.MethodGet && m != http.MethodHead && m != http.MethodOptions
}

// originAllowed reports whether r's Origin header is an allowed origin or the listener's own. With noneOK a request without an Origin header, as a command-line tool sends, passes.
func (s *Server) originAllowed(r *http.Request, noneOK bool) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return noneOK
	}
	if slices.Contains(s.origins, origin) {
		return true
	}
	u, err := url.Parse(origin)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.Host == r.Host && u.Path == ""
}

// identity is what sign-in and whoami answer.
type identity struct {
	Service     string    `json:"service,omitempty"`
	Operator    string    `json:"operator"`
	Role        string    `json:"role"`
	Permissions []string  `json:"permissions"`
	Via         string    `json:"via"`
	CSRF        string    `json:"csrf,omitempty"`
	Expires     time.Time `json:"expires,omitzero"`
}

type signInRequest struct {
	Operator string `json:"operator"`
	Password string `json:"password"`
	TOTP     string `json:"totp"`
}

// signIn serves POST /admin/v1/session.
func (s *Server) signIn(w http.ResponseWriter, r *http.Request) {
	if !s.originAllowed(r, true) {
		s.denied(r, nil, "csrf", "")
		writeError(w, http.StatusForbidden, "csrf")
		return
	}
	var req signInRequest
	r.Body = http.MaxBytesReader(w, r.Body, maxSignInBody)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
			writeError(w, http.StatusRequestEntityTooLarge, "request_too_large")
			return
		}
		writeError(w, http.StatusBadRequest, "bad_request")
		return
	}
	fail := func(reason string, status int, code string) {
		s.audit.Log(audit.Record{Actor: "anonymous", Action: ActionSignInFailed, Subject: "op:" + req.Operator, Data: map[string]any{"reason": reason}})
		writeError(w, status, code)
	}
	if !validID(req.Operator) {
		fail("unknown_operator", http.StatusUnauthorized, "invalid_credentials")
		return
	}
	if s.locked(req.Operator) {
		fail("locked", http.StatusTooManyRequests, "locked")
		return
	}
	select {
	case s.hashes <- struct{}{}:
	case <-r.Context().Done():
		writeError(w, http.StatusServiceUnavailable, "unavailable")
		return
	}
	dir := s.dir.Load()
	op, known := dir.ops.Operator(req.Operator)
	hash := s.dummy
	if known && op.Password != "" {
		hash = op.Password
	}
	match, _, err := passhash.Verify(req.Password, hash)
	<-s.hashes
	if err != nil {
		s.log.Error("admin: password hash", "operator", req.Operator, "err", err)
	}
	if !known || op.Password == "" || !match || len(req.Password) > MaxPasswordBytes {
		s.failed(req.Operator)
		fail("credentials", http.StatusUnauthorized, "invalid_credentials")
		return
	}
	if op.TOTP == TOTPRequired {
		secret, _ := dir.totp.Secret(op.ID)
		step, ok := matchTOTP(secret, req.TOTP, s.now())
		s.mu.Lock()
		if ok && step <= s.lastStep[op.ID] {
			ok = false
		}
		if ok {
			s.lastStep[op.ID] = step
		}
		s.mu.Unlock()
		if !ok {
			s.failed(req.Operator)
			fail("totp", http.StatusUnauthorized, "invalid_credentials")
			return
		}
	}
	value, err := s.token()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	csrf, err := s.token()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	now := s.now()
	s.mu.Lock()
	delete(s.failures, op.ID)
	s.purge(now, op.ID)
	s.sessions[sha256.Sum256([]byte(value))] = &session{operator: op.ID, password: op.Password, csrf: csrf, created: now, seen: now}
	s.mu.Unlock()
	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    value,
		Path:     "/admin/",
		MaxAge:   int(s.ttl / time.Second),
		HttpOnly: true,
		Secure:   r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https",
		SameSite: http.SameSiteStrictMode,
	})
	p := dir.principal(op, "session")
	s.audit.Log(audit.Record{Actor: p.Actor(), Action: ActionSignIn, Subject: p.Actor(), Data: map[string]any{"totp": op.TOTP == TOTPRequired}})
	writeJSON(w, http.StatusOK, identity{Service: s.service, Operator: p.Operator, Role: p.Role, Permissions: p.Permissions, Via: p.Via, CSRF: csrf, Expires: now.Add(s.ttl).UTC()})
}

// purge drops expired sessions and the oldest of operator's beyond maxSessionsPerOperator-1, making room for a new one. The caller holds s.mu.
func (s *Server) purge(now time.Time, operator string) {
	type owned struct {
		key     [32]byte
		created time.Time
	}
	var mine []owned
	for k, sess := range s.sessions {
		if !now.Before(sess.created.Add(s.ttl)) || !now.Before(sess.seen.Add(s.idle)) {
			delete(s.sessions, k)
			continue
		}
		if sess.operator == operator {
			mine = append(mine, owned{k, sess.created})
		}
	}
	slices.SortFunc(mine, func(a, b owned) int { return a.created.Compare(b.created) })
	for len(mine) >= maxSessionsPerOperator {
		delete(s.sessions, mine[0].key)
		mine = mine[1:]
	}
}

// locked reports whether id is locked out after too many refused sign-ins.
func (s *Server) locked(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.failures[id]
	return ok && f.count >= maxFailures && s.now().Before(f.until)
}

// failed counts a refused sign-in of id, locking it for lockout after maxFailures in a row.
func (s *Server) failed(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, ok := s.failures[id]
	if !ok {
		if len(s.failures) >= maxFailureEntries {
			clear(s.failures)
		}
		f = &failure{}
		s.failures[id] = f
	}
	if f.count >= maxFailures {
		f.count = 0
	}
	f.count++
	if f.count >= maxFailures {
		f.until = s.now().Add(lockout)
	}
}

// signOut serves DELETE /admin/v1/session.
func (s *Server) signOut(w http.ResponseWriter, r *http.Request) {
	p, ok := s.require(w, r, "")
	if !ok {
		return
	}
	if p.Via != "session" {
		writeError(w, http.StatusBadRequest, "not_a_session")
		return
	}
	if c, err := r.Cookie(CookieName); err == nil {
		s.mu.Lock()
		delete(s.sessions, sha256.Sum256([]byte(c.Value)))
		s.mu.Unlock()
	}
	http.SetCookie(w, &http.Cookie{Name: CookieName, Value: "", Path: "/admin/", MaxAge: -1, HttpOnly: true, Secure: r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https", SameSite: http.SameSiteStrictMode})
	s.audit.Log(audit.Record{Actor: p.Actor(), Action: ActionSignOut, Subject: p.Actor()})
	w.WriteHeader(http.StatusNoContent)
}

// whoami serves GET /admin/v1/whoami.
func (s *Server) whoami(w http.ResponseWriter, r *http.Request) {
	p, ok := s.require(w, r, "")
	if !ok {
		return
	}
	id := identity{Service: s.service, Operator: p.Operator, Role: p.Role, Permissions: p.Permissions, Via: p.Via}
	if p.Via == "session" {
		if sess, _, ok := s.session(r); ok {
			id.CSRF = sess.csrf
			id.Expires = sess.created.Add(s.ttl).UTC()
		}
	}
	writeJSON(w, http.StatusOK, id)
}

// auditPage is what GET /admin/v1/audit answers.
type auditPage struct {
	Records []auditRecord `json:"records"`
	Next    string        `json:"next,omitempty"`
}

type auditRecord struct {
	Time    string         `json:"time"`
	Actor   string         `json:"actor"`
	Action  string         `json:"action"`
	Subject string         `json:"subject"`
	Data    map[string]any `json:"data,omitempty"`
}

// readAudit serves GET /admin/v1/audit?from=&to=&actor=&action=&limit=&cursor=.
func (s *Server) readAudit(w http.ResponseWriter, r *http.Request) {
	if _, ok := s.require(w, r, PermAuditRead); !ok {
		return
	}
	if s.auditDir == "" {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	q := r.URL.Query()
	var query audit.Query
	for _, f := range []struct {
		name string
		dst  *time.Time
	}{{"from", &query.From}, {"to", &query.To}} {
		if v := q.Get(f.name); v != "" {
			t, err := time.Parse(time.RFC3339Nano, v)
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_request", "field": f.name})
				return
			}
			*f.dst = t
		}
	}
	query.Actor, query.Action, query.Cursor = q.Get("actor"), q.Get("action"), q.Get("cursor")
	if v := q.Get("limit"); v != "" {
		n, err := parseLimit(v)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_request", "field": "limit"})
			return
		}
		query.Limit = n
	}
	page, err := audit.Read(s.auditDir, query)
	if err != nil {
		if errors.Is(err, audit.ErrCursor) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bad_request", "field": "cursor"})
			return
		}
		s.log.Error("admin: read audit log", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	out := auditPage{Records: make([]auditRecord, 0, len(page.Records)), Next: page.Next}
	for _, rec := range page.Records {
		out.Records = append(out.Records, auditRecord{Time: rec.Time.UTC().Format("2006-01-02T15:04:05.000Z"), Actor: rec.Actor, Action: rec.Action, Subject: rec.Subject, Data: rec.Data})
	}
	writeJSON(w, http.StatusOK, out)
}

func parseLimit(v string) (int, error) {
	var n int
	if _, err := fmt.Sscan(v, &n); err != nil || fmt.Sprint(n) != v || n < 1 || n > audit.MaxReadLimit {
		return 0, errors.New("bad limit")
	}
	return n, nil
}

// token returns 32 random bytes in unpadded base64url.
func (s *Server) token() (string, error) {
	var b [32]byte
	if _, err := io.ReadFull(s.rand, b[:]); err != nil {
		return "", fmt.Errorf("admin: random: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

// statusWriter remembers the status a handler wrote.
type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) code() int {
	if w.status == 0 {
		return http.StatusOK
	}
	return w.status
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}
