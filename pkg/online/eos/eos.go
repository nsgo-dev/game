// Package eos is experimental: its API and documented formats may change in a minor release; see https://nsgo.games/docs/stability/.
//
// Package eos binds Epic Online Services for desktop Epic Games Store builds (via purego with no cgo or hand-written C) and provides an injectable callback Driver contract for tests and non-desktop targets (where opening the native library returns ErrUnavailable).
package eos

import (
	"errors"
	"maps"
	"strings"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

var (
	// ErrUnavailable is returned by New without a driver, by Open on non-desktop targets, and by the native driver when the EOS shared library cannot be loaded or initialized.
	ErrUnavailable = errors.New("eos: unavailable")
	// ErrClosed is reported for a request made after Close.
	ErrClosed = errors.New("eos: closed")
	// ErrUnauthenticated is reported by Login without valid credentials and by a request made before Login succeeds.
	ErrUnauthenticated = errors.New("eos: unauthenticated")
	// ErrInvalidConfig is returned by New or Open when a product, sandbox or deployment ID is empty or cx is nil.
	ErrInvalidConfig = errors.New("eos: invalid config")
	// ErrInvalidArgument is reported for an empty ID or an out-of-range argument.
	ErrInvalidArgument = errors.New("eos: invalid argument")
)

// AuthType selects how Platform.Login authenticates with Epic Online Services.
type AuthType string

const (
	// AuthExchangeCode authenticates using the single-use exchange code passed by the Epic Games Launcher (-AUTH_TYPE=exchangecode -AUTH_PASSWORD=<code>).
	AuthExchangeCode AuthType = "exchangecode"
	// AuthDeveloper authenticates against a locally running EOS Developer Authentication Tool (-AUTH_TYPE=developer -AUTH_LOGIN=localhost:6547 -AUTH_PASSWORD=<credential>).
	AuthDeveloper AuthType = "developer"
)

// AuthCredentials holds parsed command-line or explicit EOS authentication parameters.
type AuthCredentials struct {
	// Type is AuthExchangeCode or AuthDeveloper, or empty when no supported auth type was found.
	Type AuthType
	// ID is the Developer Authentication Tool host:port (-AUTH_LOGIN) when Type is AuthDeveloper.
	ID string
	// Token is the exchange code or developer credential name (-AUTH_PASSWORD).
	Token string
}

// Config identifies an Epic product and optional native SDK and login parameters.
// ExchangeCode is the code the Epic launcher passes with -AUTH_PASSWORD; ExchangeCodeFromArgs and WithArgs read launcher or developer auth flags from os.Args[1:].
type Config struct {
	// ProductID is the Epic Developer Portal Product ID.
	ProductID string
	// SandboxID is the Epic Developer Portal Sandbox ID.
	SandboxID string
	// DeploymentID is the Epic Developer Portal Deployment ID.
	DeploymentID string
	// ExchangeCode is the launcher exchange code (-AUTH_PASSWORD with -AUTH_TYPE=exchangecode).
	ExchangeCode string
	// ClientID is the EOS Desktop Client Policy ClientId required by EOS_Platform_Create.
	ClientID string
	// ClientSecret is the EOS Desktop Client Policy ClientSecret required by EOS_Platform_Create.
	ClientSecret string
	// ProductName is passed to EOS_Initialize; defaults to ProductID when empty.
	ProductName string
	// ProductVersion is passed to EOS_Initialize; defaults to "1.0.0" when empty.
	ProductVersion string
	// EncryptionKey is an optional 64-hex-character key used by EOS storage and stats.
	EncryptionKey string
	// CacheDirectory is an optional writable directory path for EOS SDK caches.
	CacheDirectory string
	// LibraryPath overrides standard shared library discovery for the native EOS SDK binary.
	LibraryPath string
	// AuthType selects AuthExchangeCode (default) or AuthDeveloper for Platform.Login.
	AuthType AuthType
	// DevAuthHost is the EOS Developer Authentication Tool address (such as "localhost:6547") when AuthType is AuthDeveloper.
	DevAuthHost string
	// DevAuthCredential is the credential name registered in the Developer Authentication Tool when AuthType is AuthDeveloper.
	DevAuthCredential string
	// IsServer marks the EOS platform instance as a dedicated server (false for desktop game clients).
	IsServer bool
	// DisableOverlay disables the Epic Social Overlay (EOS_PF_DISABLE_OVERLAY) when true.
	DisableOverlay bool
}

func (c Config) validate() error {
	if strings.TrimSpace(c.ProductID) == "" || strings.TrimSpace(c.SandboxID) == "" || strings.TrimSpace(c.DeploymentID) == "" {
		return ErrInvalidConfig
	}
	return nil
}

// WithArgs returns a copy of c populated with any Epic launcher exchange-code or developer auth tool flags found in args (typically os.Args[1:]).
func (c Config) WithArgs(args []string) Config {
	creds := AuthFromArgs(args)
	switch creds.Type {
	case AuthExchangeCode:
		c.AuthType = AuthExchangeCode
		c.ExchangeCode = creds.Token
	case AuthDeveloper:
		c.AuthType = AuthDeveloper
		c.DevAuthHost = creds.ID
		c.DevAuthCredential = creds.Token
	}
	return c
}

func (c Config) credentials() (AuthCredentials, error) {
	switch c.AuthType {
	case AuthDeveloper:
		if strings.TrimSpace(c.DevAuthHost) == "" || strings.TrimSpace(c.DevAuthCredential) == "" {
			return AuthCredentials{}, ErrUnauthenticated
		}
		return AuthCredentials{
			Type:  AuthDeveloper,
			ID:    strings.TrimSpace(c.DevAuthHost),
			Token: c.DevAuthCredential,
		}, nil
	case "", AuthExchangeCode:
		if strings.TrimSpace(c.ExchangeCode) != "" {
			return AuthCredentials{
				Type:  AuthExchangeCode,
				Token: c.ExchangeCode,
			}, nil
		}
		if c.AuthType == "" && strings.TrimSpace(c.DevAuthHost) != "" && strings.TrimSpace(c.DevAuthCredential) != "" {
			return AuthCredentials{
				Type:  AuthDeveloper,
				ID:    strings.TrimSpace(c.DevAuthHost),
				Token: c.DevAuthCredential,
			}, nil
		}
		return AuthCredentials{}, ErrUnauthenticated
	default:
		return AuthCredentials{}, ErrInvalidArgument
	}
}

// AuthFromArgs parses Epic Games Launcher (-AUTH_TYPE=exchangecode -AUTH_PASSWORD=<code>) or Developer Authentication Tool (-AUTH_TYPE=developer -AUTH_LOGIN=<host:port> -AUTH_PASSWORD=<name>) flags from args, supporting both -FLAG=value and -FLAG value forms. Pass os.Args[1:].
func AuthFromArgs(args []string) AuthCredentials {
	var login, password, typ string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if !strings.HasPrefix(a, "-") {
			continue
		}
		name, value, hasEq := strings.Cut(strings.TrimLeft(a, "-"), "=")
		upper := strings.ToUpper(name)
		switch upper {
		case "AUTH_LOGIN", "AUTH_PASSWORD", "AUTH_TYPE":
		default:
			continue
		}
		if !hasEq {
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "-") {
				continue
			}
			i++
			value = args[i]
		}
		switch upper {
		case "AUTH_LOGIN":
			login = value
		case "AUTH_PASSWORD":
			password = value
		case "AUTH_TYPE":
			typ = value
		}
	}
	switch strings.ToLower(strings.TrimSpace(typ)) {
	case string(AuthExchangeCode):
		if strings.TrimSpace(password) == "" {
			return AuthCredentials{}
		}
		return AuthCredentials{Type: AuthExchangeCode, Token: password}
	case string(AuthDeveloper):
		if strings.TrimSpace(login) == "" || strings.TrimSpace(password) == "" {
			return AuthCredentials{}
		}
		return AuthCredentials{Type: AuthDeveloper, ID: strings.TrimSpace(login), Token: password}
	default:
		return AuthCredentials{}
	}
}

// ExchangeCodeFromArgs returns the exchange code the Epic launcher passes as -AUTH_PASSWORD=<code> together with -AUTH_TYPE=exchangecode, or "" when args carry no exchange-code login. Pass os.Args[1:].
func ExchangeCodeFromArgs(args []string) string {
	creds := AuthFromArgs(args)
	if creds.Type != AuthExchangeCode {
		return ""
	}
	return creds.Token
}

// Player is the local Epic account returned by Login.
type Player struct {
	// ProductUserID is the EOS Connect ProductUserId used by Achievements, Stats and Leaderboards.
	ProductUserID string
	// DisplayName is the player's Epic account display name when available.
	DisplayName string
	// EpicAccountID is the Epic Account Services EpicAccountId used by Presence and Friends.
	EpicAccountID string
}

// LeaderboardEntry is one row returned by QueryLeaderboard.
type LeaderboardEntry struct {
	Rank    int
	UserID  string
	Display string
	Score   int64
}

// PresenceUpdate describes a rich presence update published to Epic Online Services.
type PresenceUpdate struct {
	// RichText is the human-readable status text shown in the Epic Games Launcher friends list (at most 255 UTF-8 bytes).
	RichText string
	// JoinInfo is the opaque session join token passed to friends joining via the Epic overlay (at most 255 UTF-8 bytes).
	JoinInfo string
	// Data holds optional custom key-value presence records.
	Data map[string]string
}

// Clone returns a deep copy of u with an independent Data map.
func (u PresenceUpdate) Clone() PresenceUpdate {
	if u.Data != nil {
		u.Data = maps.Clone(u.Data)
	}
	return u
}

// Driver is the native boundary implemented by an EOS SDK adapter. Every operation is asynchronous, as in the EOS SDK: a method starts the request and returns, and the driver calls done exactly once when the request completes, normally from inside Tick, where the EOS SDK dispatches its callbacks, or at once when the request cannot start. Platform calls every method and Tick on the engine goroutine and posts each done result back to its scope, so a driver may also call done from another goroutine.
type Driver interface {
	Login(exchangeCode string, done func(Player, error))
	UnlockAchievement(id string, done func(error))
	ProgressAchievement(id string, percent float64, done func(error))
	SubmitScore(board string, score int64, done func(error))
	QueryLeaderboard(board string, friends bool, limit int, done func([]LeaderboardEntry, error))
	SetPresence(details, status string, done func(error))
	Tick()
	Close() error
}

// AuthDriver is an optional Driver extension implemented by the desktop purego driver and FakeDriver to support developer auth tool logins (AuthDeveloper) in addition to launcher exchange codes.
type AuthDriver interface {
	LoginWithCredentials(creds AuthCredentials, done func(Player, error))
}

// StatsDriver is an optional Driver extension implemented by the desktop purego driver and FakeDriver to ingest EOS stats directly (EOS_Stats_IngestStat) for stepped achievements and stat-backed leaderboards.
type StatsDriver interface {
	IngestStat(stat string, amount int32, done func(error))
}

// RichPresenceDriver is an optional Driver extension implemented by the desktop purego driver and FakeDriver to publish rich text, join info, and custom presence data, and to clear presence.
type RichPresenceDriver interface {
	SetRichPresence(update PresenceUpdate, done func(error))
	ClearPresence(done func(error))
}

// OpenOption configures Open.
type OpenOption func(*openOptions)

type openOptions struct {
	driver Driver
}

// WithDriver injects a custom or fake Driver into Open instead of loading the native EOS shared library.
func WithDriver(driver Driver) OpenOption {
	return func(o *openOptions) {
		o.driver = driver
	}
}

var (
	currentMu       sync.Mutex
	currentPlatform *Platform
)

// Current returns the currently open shared Platform created by Open, or nil if none is open or it has been closed.
func Current() *Platform {
	currentMu.Lock()
	defer currentMu.Unlock()
	if currentPlatform == nil || currentPlatform.Closed() {
		return nil
	}
	return currentPlatform
}

type closeSub struct {
	id uint64
	fn func()
}

// Platform owns one EOS connection and its driver. Its methods are safe only on the engine goroutine, matching sound and game services. Every done callback runs on the engine goroutine under the scope given to New or Open, never inside the call that started the request; results that arrive after Close or after the scope is disposed are dropped.
type Platform struct {
	cx     *core.Scope
	cfg    Config
	driver Driver
	player *core.Signal[Player]

	mu         sync.Mutex
	closed     bool
	signedIn   bool
	shared     bool
	cancelPump func()
	nextSubID  uint64
	closeSubs  []closeSub
}

// New creates a platform around an injected driver and closes it when cx is disposed. Native adapters should return ErrUnavailable when the EOS shared library cannot be loaded; a nil driver yields ErrUnavailable.
func New(cx *core.Scope, cfg Config, driver Driver) (*Platform, error) {
	if cx == nil {
		return nil, ErrInvalidConfig
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	if driver == nil {
		return nil, ErrUnavailable
	}
	p := &Platform{cx: cx, cfg: cfg, driver: driver, player: core.NewSignal(cx, Player{})}
	cx.Cleanup(func() { _ = p.Close() })
	return p, nil
}

// Open creates and registers a shared EOS Platform bound to cx, ticking it automatically on every display frame on the engine goroutine and shutting it down when cx is disposed.
//
// Without WithDriver, Open loads the desktop EOS shared library via purego (EOSSDK-Win64-Shipping.dll, libEOSSDK-Linux-Shipping.so, or libEOSSDK-Mac-Shipping.dylib) and returns ErrUnavailable on non-desktop targets or when the library cannot be loaded. Packages such as achievements, leaderboard and presence discover the open platform through Current.
func Open(cx *core.Scope, cfg Config, opts ...OpenOption) (*Platform, error) {
	if cx == nil {
		return nil, ErrInvalidConfig
	}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	var o openOptions
	for _, opt := range opts {
		if opt != nil {
			opt(&o)
		}
	}
	driver := o.driver
	if driver == nil {
		var err error
		driver, err = openNativeDriver(cfg)
		if err != nil {
			return nil, err
		}
	}
	p, err := New(cx, cfg, driver)
	if err != nil {
		_ = driver.Close()
		return nil, err
	}
	p.mu.Lock()
	p.shared = true
	p.mu.Unlock()

	currentMu.Lock()
	currentPlatform = p
	currentMu.Unlock()

	p.startPump(cx)
	return p, nil
}

func (p *Platform) startPump(cx *core.Scope) {
	var frame func(time.Time)
	frame = func(time.Time) {
		p.mu.Lock()
		if p.closed {
			p.cancelPump = nil
			p.mu.Unlock()
			return
		}
		p.cancelPump = cx.RequestAnimationFrame(frame)
		p.mu.Unlock()
		p.Tick()
	}
	cx.Run(func() {
		p.mu.Lock()
		if !p.closed {
			p.cancelPump = cx.RequestAnimationFrame(frame)
		}
		p.mu.Unlock()
	})
}

// Closed reports whether p has been closed.
func (p *Platform) Closed() bool {
	if p == nil {
		return true
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.closed
}

// OnClose registers fn to run when Close shuts down p and returns an unregister function. If p is already closed, fn is not invoked and a no-op unregister function is returned.
func (p *Platform) OnClose(fn func()) func() {
	if p == nil || fn == nil {
		return func() {}
	}
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return func() {}
	}
	p.nextSubID++
	id := p.nextSubID
	p.closeSubs = append(p.closeSubs, closeSub{id: id, fn: fn})
	p.mu.Unlock()

	return func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		for i, sub := range p.closeSubs {
			if sub.id == id {
				p.closeSubs = append(p.closeSubs[:i], p.closeSubs[i+1:]...)
				return
			}
		}
	}
}

// Player returns the authenticated player, or zero while signed out. It is a reactive read.
func (p *Platform) Player() Player {
	if p == nil || p.player == nil {
		return Player{}
	}
	return p.player.Get()
}

// SignedIn reports whether Login succeeded.
func (p *Platform) SignedIn() bool { return p.Player().ProductUserID != "" }

// Tick pumps the native EOS callback queue once. Call it every step of the fixed game loop (Open also ticks on each display frame).
func (p *Platform) Tick() {
	if p != nil && !p.Closed() {
		p.driver.Tick()
	}
}

// post runs fn on the engine goroutine unless the platform has been closed by then.
func (p *Platform) post(fn func()) {
	p.cx.Post(func() {
		if !p.Closed() {
			fn()
		}
	})
}

func (p *Platform) isSignedIn() bool {
	if p == nil {
		return false
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.signedIn
}

func (p *Platform) setSignedIn(v bool) {
	p.mu.Lock()
	p.signedIn = v
	p.mu.Unlock()
}

// fail reports err to done on the engine goroutine, for requests that never reach the driver.
func (p *Platform) fail(done func(error), err error) {
	if done == nil || p == nil || p.cx == nil {
		return
	}
	p.cx.Post(func() { done(err) })
}

// Login authenticates with the configured exchange code or developer auth tool credentials. On success Player and SignedIn report the account; on failure they report signed out. done may be nil.
func (p *Platform) Login(done func(Player, error)) {
	if p == nil {
		return
	}
	if p.Closed() {
		if done != nil {
			p.cx.Post(func() { done(Player{}, ErrClosed) })
		}
		return
	}
	creds, err := p.cfg.credentials()
	if err != nil {
		if done != nil {
			p.cx.Post(func() { done(Player{}, err) })
		}
		return
	}
	finish := func(player Player, err error) {
		p.post(func() {
			if err == nil && player.ProductUserID == "" {
				err = ErrUnauthenticated
			}
			if err != nil {
				player = Player{}
			}
			p.setSignedIn(player.ProductUserID != "")
			p.player.Set(player)
			if done != nil {
				done(player, err)
			}
		})
	}
	if creds.Type == AuthDeveloper {
		ad, ok := p.driver.(AuthDriver)
		if !ok {
			if done != nil {
				p.cx.Post(func() { done(Player{}, ErrUnavailable) })
			}
			return
		}
		ad.LoginWithCredentials(creds, finish)
		return
	}
	p.driver.Login(creds.Token, finish)
}

// complete wraps done so the driver's result is posted to the engine goroutine.
func (p *Platform) complete(done func(error)) func(error) {
	return func(err error) {
		p.post(func() {
			if done != nil {
				done(err)
			}
		})
	}
}

// start reports ErrClosed, ErrUnauthenticated or ErrInvalidArgument through done and returns false when a reporting request must not reach the driver.
func (p *Platform) start(id string, done func(error)) bool {
	switch {
	case p.Closed():
		p.fail(done, ErrClosed)
	case !p.isSignedIn():
		p.fail(done, ErrUnauthenticated)
	case strings.TrimSpace(id) == "":
		p.fail(done, ErrInvalidArgument)
	default:
		return true
	}
	return false
}

// UnlockAchievement reports an achievement ID to EOS. done may be nil.
func (p *Platform) UnlockAchievement(id string, done func(error)) {
	if p.start(id, done) {
		p.driver.UnlockAchievement(id, p.complete(done))
	}
}

// ProgressAchievement reports achievement progress in [0,100]; other values yield ErrInvalidArgument. done may be nil.
func (p *Platform) ProgressAchievement(id string, percent float64, done func(error)) {
	if p.Closed() {
		p.fail(done, ErrClosed)
		return
	}
	if !(percent >= 0 && percent <= 100) {
		p.fail(done, ErrInvalidArgument)
		return
	}
	if p.start(id, done) {
		p.driver.ProgressAchievement(id, percent, p.complete(done))
	}
}

// IngestStat ingests an integer stat amount through EOS Stats (EOS_Stats_IngestStat), used by stat-backed achievements and leaderboards. Returns ErrUnavailable if the driver does not implement StatsDriver. done may be nil.
func (p *Platform) IngestStat(stat string, amount int32, done func(error)) {
	if !p.start(stat, done) {
		return
	}
	sd, ok := p.driver.(StatsDriver)
	if !ok {
		p.fail(done, ErrUnavailable)
		return
	}
	sd.IngestStat(stat, amount, p.complete(done))
}

// SubmitScore submits a score to a named EOS leaderboard (via its backing stat). done may be nil.
func (p *Platform) SubmitScore(board string, score int64, done func(error)) {
	if p.start(board, done) {
		p.driver.SubmitScore(board, score, p.complete(done))
	}
}

// QueryLeaderboard loads up to limit global or friends rows from an EOS leaderboard; limit must be positive. done must not be nil.
func (p *Platform) QueryLeaderboard(board string, friends bool, limit int, done func([]LeaderboardEntry, error)) {
	if p == nil || done == nil {
		return
	}
	failed := func(err error) { p.cx.Post(func() { done(nil, err) }) }
	if p.Closed() {
		failed(ErrClosed)
		return
	}
	if limit <= 0 {
		failed(ErrInvalidArgument)
		return
	}
	if !p.start(board, func(err error) { done(nil, err) }) {
		return
	}
	p.driver.QueryLeaderboard(board, friends, limit, func(entries []LeaderboardEntry, err error) {
		p.post(func() { done(entries, err) })
	})
}

// SetPresence publishes rich presence details and status. done may be nil.
func (p *Platform) SetPresence(details, status string, done func(error)) {
	switch {
	case p.Closed():
		p.fail(done, ErrClosed)
	case !p.isSignedIn():
		p.fail(done, ErrUnauthenticated)
	default:
		p.driver.SetPresence(details, status, p.complete(done))
	}
}

// SetRichPresence publishes EOS rich text, join info, and optional custom presence data. Drivers that do not implement RichPresenceDriver fall back to Driver.SetPresence(update.RichText, update.JoinInfo). done may be nil.
func (p *Platform) SetRichPresence(update PresenceUpdate, done func(error)) {
	switch {
	case p.Closed():
		p.fail(done, ErrClosed)
	case !p.isSignedIn():
		p.fail(done, ErrUnauthenticated)
	default:
		if rpd, ok := p.driver.(RichPresenceDriver); ok {
			rpd.SetRichPresence(update.Clone(), p.complete(done))
			return
		}
		p.driver.SetPresence(update.RichText, update.JoinInfo, p.complete(done))
	}
}

// ClearPresence clears the local player's EOS rich presence and join info. Drivers that do not implement RichPresenceDriver fall back to Driver.SetPresence("", ""). done may be nil.
func (p *Platform) ClearPresence(done func(error)) {
	switch {
	case p.Closed():
		p.fail(done, ErrClosed)
	case !p.isSignedIn():
		p.fail(done, ErrUnauthenticated)
	default:
		if rpd, ok := p.driver.(RichPresenceDriver); ok {
			rpd.ClearPresence(p.complete(done))
			return
		}
		p.driver.SetPresence("", "", p.complete(done))
	}
}

// Close shuts down the native driver, clears Current if p was opened with Open, notifies OnClose handlers, and signs the player out. It is idempotent.
func (p *Platform) Close() error {
	if p == nil {
		return nil
	}
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	p.signedIn = false
	shared := p.shared
	cancelPump := p.cancelPump
	p.cancelPump = nil
	subs := p.closeSubs
	p.closeSubs = nil
	p.mu.Unlock()

	if cancelPump != nil {
		cancelPump()
	}

	if shared {
		currentMu.Lock()
		if currentPlatform == p {
			currentPlatform = nil
		}
		currentMu.Unlock()
	}

	p.player.Set(Player{})
	for _, sub := range subs {
		sub.fn()
	}
	return p.driver.Close()
}
