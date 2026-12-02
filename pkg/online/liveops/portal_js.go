//go:build js && wasm

package liveops

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"syscall/js"
)

const (
	defaultPokiScriptURL       = "https://game-cdn.poki.com/scripts/v2/poki-sdk.js"
	defaultCrazyGamesScriptURL = "https://sdk.crazygames.com/crazygames-sdk-v3.js"
)

func detectCurrentPortalProvider() PortalProvider {
	g := js.Global()
	if !g.Truthy() {
		return PortalNone
	}
	var hostname, referrer string
	if loc := g.Get("location"); loc.Type() == js.TypeObject && !loc.IsNull() {
		if h := loc.Get("hostname"); h.Type() == js.TypeString {
			hostname = h.String()
		}
	}
	if doc := g.Get("document"); doc.Type() == js.TypeObject && !doc.IsNull() {
		if ref := doc.Get("referrer"); ref.Type() == js.TypeString {
			referrer = ref.String()
		}
	}
	hasPoki := jsObject(g.Get("PokiSDK")).Truthy()
	hasCG := jsCrazyGamesSDK(g).Truthy()
	return detectPortalFromPage(hostname, referrer, hasPoki, hasCG)
}

func newPlatformPortalSDK(provider PortalProvider, scriptURL string) PortalSDK {
	switch provider {
	case PortalPoki:
		if scriptURL == "" {
			scriptURL = defaultPokiScriptURL
		}
		return &pokiWebSDK{scriptURL: scriptURL}
	case PortalCrazyGames:
		if scriptURL == "" {
			scriptURL = defaultCrazyGamesScriptURL
		}
		return &crazyGamesWebSDK{scriptURL: scriptURL}
	default:
		return nil
	}
}

func jsObject(v js.Value) js.Value {
	if v.Type() == js.TypeObject && !v.IsNull() {
		return v
	}
	return js.Undefined()
}

func jsHasFunc(obj js.Value, name string) bool {
	return obj.Type() == js.TypeObject && !obj.IsNull() && obj.Get(name).Type() == js.TypeFunction
}

// jsTryCall invokes obj.Call(method, args...) and converts any thrown JS
// exception into a Go error so a broken portal SDK cannot crash the Wasm app.
func jsTryCall(obj js.Value, method string, args ...any) (val js.Value, err error) {
	defer func() {
		if r := recover(); r != nil {
			switch e := r.(type) {
			case js.Error:
				err = fmt.Errorf("liveops: JS %s threw: %s", method, jsErrorMessage(e.Value, e.Error()))
			case error:
				err = fmt.Errorf("liveops: JS %s failed: %w", method, e)
			default:
				err = fmt.Errorf("liveops: JS %s panicked: %v", method, r)
			}
			val = js.Undefined()
		}
	}()
	return obj.Call(method, args...), nil
}

func jsErrorMessage(v js.Value, fallback string) string {
	switch v.Type() {
	case js.TypeString:
		if s := v.String(); s != "" {
			return s
		}
	case js.TypeObject:
		if !v.IsNull() {
			if m := v.Get("message"); m.Type() == js.TypeString && m.String() != "" {
				return m.String()
			}
			if m := v.Get("error"); m.Type() == js.TypeString && m.String() != "" {
				return m.String()
			}
			if m := v.Get("code"); m.Type() == js.TypeString && m.String() != "" {
				return m.String()
			}
		}
	}
	return fallback
}

// jsFuncTracker tracks active pending js.Func release callbacks so Close()
// releases any callbacks belonging to hung promises or ad requests that never
// settled before shutdown.
type jsFuncTracker struct {
	mu      sync.Mutex
	closed  bool
	nextID  uint64
	pending map[uint64]func()
}

func (t *jsFuncTracker) track(release func()) (func(), bool) {
	if t == nil || release == nil {
		return func() {}, true
	}
	t.mu.Lock()
	if t.closed {
		t.mu.Unlock()
		return func() {}, false
	}
	if t.pending == nil {
		t.pending = make(map[uint64]func())
	}
	t.nextID++
	id := t.nextID
	t.pending[id] = release
	t.mu.Unlock()
	return func() {
		t.mu.Lock()
		delete(t.pending, id)
		t.mu.Unlock()
	}, true
}

func (t *jsFuncTracker) releaseAll() {
	if t == nil {
		return
	}
	t.mu.Lock()
	t.closed = true
	fns := make([]func(), 0, len(t.pending))
	for id, fn := range t.pending {
		fns = append(fns, fn)
		delete(t.pending, id)
	}
	t.mu.Unlock()
	for _, fn := range fns {
		fn()
	}
}

// awaitPromise waits for a JavaScript Promise (or returns immediately if v is
// not thenable). Both js.Func callbacks are released once the promise settles,
// on synchronous throw, or when tracker.releaseAll runs on SDK Close.
func awaitPromise(ctx context.Context, tracker *jsFuncTracker, v js.Value) (js.Value, error) {
	if !jsHasFunc(v, "then") {
		return v, nil
	}
	type result struct {
		val js.Value
		err error
	}
	ch := make(chan result, 1)
	var once sync.Once
	var resolveFn, rejectFn js.Func
	var untrack func()
	releaseFuncs := func() {
		once.Do(func() {
			resolveFn.Release()
			rejectFn.Release()
		})
	}
	finish := func(val js.Value, err error) {
		once.Do(func() {
			untrack()
			resolveFn.Release()
			rejectFn.Release()
			ch <- result{val: val, err: err}
		})
	}
	resolveFn = js.FuncOf(func(_ js.Value, args []js.Value) any {
		var val js.Value
		if len(args) > 0 {
			val = args[0]
		}
		finish(val, nil)
		return nil
	})
	rejectFn = js.FuncOf(func(_ js.Value, args []js.Value) any {
		var reason js.Value
		if len(args) > 0 {
			reason = args[0]
		}
		finish(js.Undefined(), errors.New(jsErrorMessage(reason, "portal SDK rejected")))
		return nil
	})
	var ok bool
	untrack, ok = tracker.track(releaseFuncs)
	if !ok {
		releaseFuncs()
		return js.Undefined(), errors.New("liveops: portal SDK closed")
	}

	if _, err := jsTryCall(v, "then", resolveFn, rejectFn); err != nil {
		untrack()
		releaseFuncs()
		return js.Undefined(), err
	}

	select {
	case res := <-ch:
		return res.val, res.err
	case <-ctx.Done():
		return js.Undefined(), ctx.Err()
	}
}

// loadPortalScript ensures the portal SDK global is present, injecting a
// <script> tag into document.head when absent.
func loadPortalScript(ctx context.Context, scriptURL string, ready func() bool) error {
	if ready() {
		return nil
	}
	if err := validatePortalScriptURL(scriptURL); err != nil {
		return fmt.Errorf("liveops: invalid portal SDK script URL %q: %w", scriptURL, err)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	doc := jsObject(js.Global().Get("document"))
	if !doc.Truthy() || !jsHasFunc(doc, "createElement") {
		return errors.New("liveops: document is unavailable for portal SDK script loading")
	}
	parent := jsObject(doc.Get("head"))
	if !parent.Truthy() {
		parent = jsObject(doc.Get("documentElement"))
	}
	if !parent.Truthy() || !jsHasFunc(parent, "appendChild") {
		return errors.New("liveops: document head is unavailable for portal SDK script loading")
	}

	script, err := jsTryCall(doc, "createElement", "script")
	if err != nil {
		return err
	}
	script.Set("src", scriptURL)
	script.Set("async", true)

	ch := make(chan error, 1)
	var once sync.Once
	var loadFn, errFn js.Func
	finish := func(err error) {
		once.Do(func() {
			script.Set("onload", js.Null())
			script.Set("onerror", js.Null())
			loadFn.Release()
			errFn.Release()
			ch <- err
		})
	}
	loadFn = js.FuncOf(func(_ js.Value, _ []js.Value) any {
		finish(nil)
		return nil
	})
	errFn = js.FuncOf(func(_ js.Value, _ []js.Value) any {
		finish(fmt.Errorf("liveops: failed to load portal SDK script %q", scriptURL))
		return nil
	})
	script.Set("onload", loadFn)
	script.Set("onerror", errFn)
	if _, err := jsTryCall(parent, "appendChild", script); err != nil {
		finish(err)
		return err
	}

	select {
	case err := <-ch:
		if err != nil {
			return err
		}
		if !ready() {
			return fmt.Errorf("liveops: portal SDK global missing after loading %q", scriptURL)
		}
		return nil
	case <-ctx.Done():
		// Detach DOM handlers and release both js.Func callbacks immediately on timeout/cancel.
		finish(ctx.Err())
		return ctx.Err()
	}
}

// --- Poki HTML5 SDK ---

type pokiWebSDK struct {
	scriptURL string
	mu        sync.Mutex
	inited    bool
	initCh    chan struct{}
	closed    bool
	tracker   jsFuncTracker
}

func jsPokiSDK() js.Value {
	return jsObject(js.Global().Get("PokiSDK"))
}

func (s *pokiWebSDK) ensureInit(ctx context.Context) (js.Value, error) {
	for {
		s.mu.Lock()
		if s.closed {
			s.mu.Unlock()
			return js.Undefined(), errors.New("liveops: Poki SDK closed")
		}
		if s.inited {
			s.mu.Unlock()
			if sdk := jsPokiSDK(); sdk.Truthy() {
				return sdk, nil
			}
			return js.Undefined(), errors.New("liveops: PokiSDK is unavailable")
		}
		if s.initCh != nil {
			ch := s.initCh
			s.mu.Unlock()
			select {
			case <-ch:
				continue
			case <-ctx.Done():
				return js.Undefined(), ctx.Err()
			}
		}
		ch := make(chan struct{})
		s.initCh = ch
		s.mu.Unlock()

		sdk, err := s.doInit(ctx)
		s.mu.Lock()
		if err == nil && !s.closed {
			s.inited = true
		}
		s.initCh = nil
		close(ch)
		closed := s.closed
		s.mu.Unlock()
		if closed {
			return js.Undefined(), errors.New("liveops: Poki SDK closed")
		}
		return sdk, err
	}
}

func (s *pokiWebSDK) doInit(ctx context.Context) (js.Value, error) {
	if err := loadPortalScript(ctx, s.scriptURL, func() bool { return jsPokiSDK().Truthy() }); err != nil {
		return js.Undefined(), err
	}
	sdk := jsPokiSDK()
	if !sdk.Truthy() {
		return js.Undefined(), errors.New("liveops: PokiSDK is unavailable")
	}
	if jsHasFunc(sdk, "init") {
		p, err := jsTryCall(sdk, "init")
		if err != nil {
			return js.Undefined(), fmt.Errorf("liveops: PokiSDK.init: %w", err)
		}
		if _, err := awaitPromise(ctx, &s.tracker, p); err != nil {
			return js.Undefined(), fmt.Errorf("liveops: PokiSDK.init: %w", err)
		}
	}
	return sdk, nil
}

func (s *pokiWebSDK) Init(ctx context.Context) error {
	_, err := s.ensureInit(ctx)
	return err
}

func (s *pokiWebSDK) LoadingFinished(ctx context.Context) error {
	sdk, err := s.ensureInit(ctx)
	if err != nil {
		return err
	}
	if jsHasFunc(sdk, "gameLoadingFinished") {
		_, err = jsTryCall(sdk, "gameLoadingFinished")
		return err
	}
	return nil
}

func (s *pokiWebSDK) GameplayStart(ctx context.Context) error {
	sdk, err := s.ensureInit(ctx)
	if err != nil {
		return err
	}
	if jsHasFunc(sdk, "gameplayStart") {
		_, err = jsTryCall(sdk, "gameplayStart")
		return err
	}
	return nil
}

func (s *pokiWebSDK) GameplayStop(ctx context.Context) error {
	sdk, err := s.ensureInit(ctx)
	if err != nil {
		return err
	}
	if jsHasFunc(sdk, "gameplayStop") {
		_, err = jsTryCall(sdk, "gameplayStop")
		return err
	}
	return nil
}

func (s *pokiWebSDK) CommercialBreak(ctx context.Context) error {
	sdk, err := s.ensureInit(ctx)
	if err != nil {
		return err
	}
	if !jsHasFunc(sdk, "commercialBreak") {
		return nil
	}
	p, err := jsTryCall(sdk, "commercialBreak")
	if err != nil {
		return err
	}
	_, err = awaitPromise(ctx, &s.tracker, p)
	return err
}

func (s *pokiWebSDK) RewardedBreak(ctx context.Context) (bool, error) {
	sdk, err := s.ensureInit(ctx)
	if err != nil {
		return false, err
	}
	if !jsHasFunc(sdk, "rewardedBreak") {
		return false, errors.New("liveops: PokiSDK.rewardedBreak is unavailable")
	}
	p, err := jsTryCall(sdk, "rewardedBreak")
	if err != nil {
		return false, err
	}
	val, err := awaitPromise(ctx, &s.tracker, p)
	if err != nil {
		return false, err
	}
	return val.Type() == js.TypeBoolean && val.Bool(), nil
}

func (s *pokiWebSDK) Close() error {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
	s.tracker.releaseAll()
	return nil
}

// --- CrazyGames SDK v3 ---

type cgMuteSub struct {
	id uint64
	fn func(bool)
}

type crazyGamesWebSDK struct {
	scriptURL string

	mu               sync.Mutex
	inited           bool
	initCh           chan struct{}
	closed           bool
	muted            bool
	listenerAttached bool
	listenerFn       js.Func
	nextSubID        uint64
	muteSubs         []cgMuteSub
	tracker          jsFuncTracker
}

func jsCrazyGamesSDK(g js.Value) js.Value {
	cg := jsObject(g.Get("CrazyGames"))
	if !cg.Truthy() {
		return js.Undefined()
	}
	return jsObject(cg.Get("SDK"))
}

func (s *crazyGamesWebSDK) readMuteAudio(sdk js.Value) bool {
	gameObj := jsObject(sdk.Get("game"))
	if !gameObj.Truthy() {
		return false
	}
	settings := jsObject(gameObj.Get("settings"))
	if !settings.Truthy() {
		return false
	}
	v := settings.Get("muteAudio")
	return v.Type() == js.TypeBoolean && v.Bool()
}

func (s *crazyGamesWebSDK) ensureInit(ctx context.Context) (js.Value, error) {
	for {
		s.mu.Lock()
		if s.closed {
			s.mu.Unlock()
			return js.Undefined(), errors.New("liveops: CrazyGames SDK closed")
		}
		if s.inited {
			s.mu.Unlock()
			if sdk := jsCrazyGamesSDK(js.Global()); sdk.Truthy() {
				return sdk, nil
			}
			return js.Undefined(), errors.New("liveops: CrazyGames.SDK is unavailable")
		}
		if s.initCh != nil {
			ch := s.initCh
			s.mu.Unlock()
			select {
			case <-ch:
				continue
			case <-ctx.Done():
				return js.Undefined(), ctx.Err()
			}
		}
		ch := make(chan struct{})
		s.initCh = ch
		s.mu.Unlock()

		sdk, err := s.doInit(ctx)
		s.mu.Lock()
		s.initCh = nil
		close(ch)
		closed := s.closed
		s.mu.Unlock()
		if closed {
			return js.Undefined(), errors.New("liveops: CrazyGames SDK closed")
		}
		return sdk, err
	}
}

func (s *crazyGamesWebSDK) doInit(ctx context.Context) (js.Value, error) {
	if err := loadPortalScript(ctx, s.scriptURL, func() bool { return jsCrazyGamesSDK(js.Global()).Truthy() }); err != nil {
		return js.Undefined(), err
	}
	sdk := jsCrazyGamesSDK(js.Global())
	if !sdk.Truthy() {
		return js.Undefined(), errors.New("liveops: CrazyGames.SDK is unavailable")
	}
	if jsHasFunc(sdk, "init") {
		p, err := jsTryCall(sdk, "init")
		if err != nil {
			return js.Undefined(), fmt.Errorf("liveops: CrazyGames.SDK.init: %w", err)
		}
		if _, err := awaitPromise(ctx, &s.tracker, p); err != nil {
			return js.Undefined(), fmt.Errorf("liveops: CrazyGames.SDK.init: %w", err)
		}
	}
	muted := s.readMuteAudio(sdk)

	var (
		subs       []cgMuteSub
		needAttach bool
	)
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return js.Undefined(), errors.New("liveops: CrazyGames SDK closed")
	}
	s.inited = true
	changed := s.muted != muted
	s.muted = muted
	if changed && len(s.muteSubs) > 0 {
		subs = append(subs, s.muteSubs...)
	}
	needAttach = !s.listenerAttached
	s.mu.Unlock()

	if needAttach {
		gameObj := jsObject(sdk.Get("game"))
		if jsHasFunc(gameObj, "addSettingsChangeListener") {
			fn := js.FuncOf(func(_ js.Value, args []js.Value) any {
				if len(args) == 0 {
					return nil
				}
				settings := jsObject(args[0])
				if !settings.Truthy() {
					return nil
				}
				mv := settings.Get("muteAudio")
				if mv.Type() != js.TypeBoolean {
					return nil
				}
				s.handleMuteChange(mv.Bool())
				return nil
			})
			// Call addSettingsChangeListener outside s.mu to avoid deadlock if
			// the SDK synchronously invokes the callback during registration.
			if _, err := jsTryCall(gameObj, "addSettingsChangeListener", fn); err != nil {
				fn.Release()
			} else {
				s.mu.Lock()
				if s.closed || s.listenerAttached {
					s.mu.Unlock()
					if jsHasFunc(gameObj, "removeSettingsChangeListener") {
						_, _ = jsTryCall(gameObj, "removeSettingsChangeListener", fn)
					}
					fn.Release()
				} else {
					s.listenerAttached = true
					s.listenerFn = fn
					s.mu.Unlock()
				}
			}
		}
	}

	for _, sub := range subs {
		sub.fn(muted)
	}
	return sdk, nil
}

func (s *crazyGamesWebSDK) handleMuteChange(muted bool) {
	s.mu.Lock()
	if s.closed || s.muted == muted {
		s.mu.Unlock()
		return
	}
	s.muted = muted
	subs := make([]cgMuteSub, len(s.muteSubs))
	copy(subs, s.muteSubs)
	s.mu.Unlock()
	for _, sub := range subs {
		sub.fn(muted)
	}
}

func (s *crazyGamesWebSDK) Init(ctx context.Context) error {
	_, err := s.ensureInit(ctx)
	return err
}

func (s *crazyGamesWebSDK) LoadingStart(ctx context.Context) error {
	sdk, err := s.ensureInit(ctx)
	if err != nil {
		return err
	}
	if gameObj := jsObject(sdk.Get("game")); jsHasFunc(gameObj, "loadingStart") {
		_, err = jsTryCall(gameObj, "loadingStart")
		return err
	}
	return nil
}

func (s *crazyGamesWebSDK) LoadingFinished(ctx context.Context) error {
	sdk, err := s.ensureInit(ctx)
	if err != nil {
		return err
	}
	if gameObj := jsObject(sdk.Get("game")); jsHasFunc(gameObj, "loadingStop") {
		_, err = jsTryCall(gameObj, "loadingStop")
		return err
	}
	return nil
}

func (s *crazyGamesWebSDK) GameplayStart(ctx context.Context) error {
	sdk, err := s.ensureInit(ctx)
	if err != nil {
		return err
	}
	if gameObj := jsObject(sdk.Get("game")); jsHasFunc(gameObj, "gameplayStart") {
		_, err = jsTryCall(gameObj, "gameplayStart")
		return err
	}
	return nil
}

func (s *crazyGamesWebSDK) GameplayStop(ctx context.Context) error {
	sdk, err := s.ensureInit(ctx)
	if err != nil {
		return err
	}
	if gameObj := jsObject(sdk.Get("game")); jsHasFunc(gameObj, "gameplayStop") {
		_, err = jsTryCall(gameObj, "gameplayStop")
		return err
	}
	return nil
}

func (s *crazyGamesWebSDK) Happytime(ctx context.Context) error {
	sdk, err := s.ensureInit(ctx)
	if err != nil {
		return err
	}
	if gameObj := jsObject(sdk.Get("game")); jsHasFunc(gameObj, "happytime") {
		_, err = jsTryCall(gameObj, "happytime")
		return err
	}
	return nil
}

func (s *crazyGamesWebSDK) requestAd(ctx context.Context, kind string) (bool, error) {
	sdk, err := s.ensureInit(ctx)
	if err != nil {
		return false, err
	}
	adObj := jsObject(sdk.Get("ad"))
	if !jsHasFunc(adObj, "requestAd") {
		return false, errors.New("liveops: CrazyGames.SDK.ad.requestAd is unavailable")
	}

	type result struct {
		ok  bool
		err error
	}
	ch := make(chan result, 1)
	var once sync.Once
	var startedFn, finishedFn, errorFn js.Func
	var untrack func()
	releaseFuncs := func() {
		once.Do(func() {
			startedFn.Release()
			finishedFn.Release()
			errorFn.Release()
		})
	}
	finish := func(ok bool, err error) {
		once.Do(func() {
			untrack()
			startedFn.Release()
			finishedFn.Release()
			errorFn.Release()
			ch <- result{ok: ok, err: err}
		})
	}
	startedFn = js.FuncOf(func(_ js.Value, _ []js.Value) any {
		return nil
	})
	finishedFn = js.FuncOf(func(_ js.Value, _ []js.Value) any {
		finish(true, nil)
		return nil
	})
	errorFn = js.FuncOf(func(_ js.Value, args []js.Value) any {
		var reason js.Value
		if len(args) > 0 {
			reason = args[0]
		}
		finish(false, fmt.Errorf("liveops: CrazyGames %s ad error: %s", kind, jsErrorMessage(reason, "adError")))
		return nil
	})
	var ok bool
	untrack, ok = s.tracker.track(releaseFuncs)
	if !ok {
		releaseFuncs()
		return false, errors.New("liveops: CrazyGames SDK closed")
	}

	callbacks := map[string]any{
		"adStarted":  startedFn,
		"adFinished": finishedFn,
		"adError":    errorFn,
	}
	if _, err := jsTryCall(adObj, "requestAd", kind, callbacks); err != nil {
		untrack()
		releaseFuncs()
		return false, err
	}

	select {
	case res := <-ch:
		return res.ok, res.err
	case <-ctx.Done():
		return false, ctx.Err()
	}
}

func (s *crazyGamesWebSDK) CommercialBreak(ctx context.Context) error {
	_, err := s.requestAd(ctx, "midgame")
	return err
}

func (s *crazyGamesWebSDK) RewardedBreak(ctx context.Context) (bool, error) {
	return s.requestAd(ctx, "rewarded")
}

func (s *crazyGamesWebSDK) AudioMuted() bool {
	s.mu.Lock()
	closed := s.closed
	muted := s.muted
	inited := s.inited
	s.mu.Unlock()
	if closed {
		return false
	}
	if inited {
		return muted
	}
	if sdk := jsCrazyGamesSDK(js.Global()); sdk.Truthy() {
		return s.readMuteAudio(sdk)
	}
	return false
}

func (s *crazyGamesWebSDK) OnAudioMuteChange(fn func(muted bool)) func() {
	if fn == nil {
		return func() {}
	}
	s.mu.Lock()
	s.nextSubID++
	id := s.nextSubID
	s.muteSubs = append(s.muteSubs, cgMuteSub{id: id, fn: fn})
	s.mu.Unlock()
	return func() {
		s.mu.Lock()
		for i, sub := range s.muteSubs {
			if sub.id == id {
				s.muteSubs = append(s.muteSubs[:i], s.muteSubs[i+1:]...)
				break
			}
		}
		s.mu.Unlock()
	}
}

func (s *crazyGamesWebSDK) Close() error {
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	attached := s.listenerAttached
	s.listenerAttached = false
	fn := s.listenerFn
	s.muteSubs = nil
	s.mu.Unlock()

	if attached {
		if sdk := jsCrazyGamesSDK(js.Global()); sdk.Truthy() {
			if gameObj := jsObject(sdk.Get("game")); jsHasFunc(gameObj, "removeSettingsChangeListener") {
				_, _ = jsTryCall(gameObj, "removeSettingsChangeListener", fn)
			}
		}
		fn.Release()
	}
	s.tracker.releaseAll()
	return nil
}
