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

// awaitPromise waits for a JavaScript Promise (or returns immediately if v is
// not thenable). Both js.Func callbacks are released once the promise settles,
// even if ctx cancels first, preventing both leaks and "call of released
// function" throws.
func awaitPromise(ctx context.Context, v js.Value) (js.Value, error) {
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
	finish := func(val js.Value, err error) {
		once.Do(func() {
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
	v.Call("then", resolveFn, rejectFn)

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

	script := doc.Call("createElement", "script")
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
	parent.Call("appendChild", script)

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
		return ctx.Err()
	}
}

// --- Poki HTML5 SDK ---

type pokiWebSDK struct {
	scriptURL string
	mu        sync.Mutex
	inited    bool
	closed    bool
}

func jsPokiSDK() js.Value {
	return jsObject(js.Global().Get("PokiSDK"))
}

func (s *pokiWebSDK) ensureInit(ctx context.Context) (js.Value, error) {
	s.mu.Lock()
	closed := s.closed
	inited := s.inited
	s.mu.Unlock()
	if closed {
		return js.Undefined(), errors.New("liveops: Poki SDK closed")
	}
	if inited {
		if sdk := jsPokiSDK(); sdk.Truthy() {
			return sdk, nil
		}
	}
	if err := loadPortalScript(ctx, s.scriptURL, func() bool { return jsPokiSDK().Truthy() }); err != nil {
		return js.Undefined(), err
	}
	sdk := jsPokiSDK()
	if !sdk.Truthy() {
		return js.Undefined(), errors.New("liveops: PokiSDK is unavailable")
	}
	if jsHasFunc(sdk, "init") {
		if _, err := awaitPromise(ctx, sdk.Call("init")); err != nil {
			return js.Undefined(), fmt.Errorf("liveops: PokiSDK.init: %w", err)
		}
	}
	s.mu.Lock()
	s.inited = true
	s.mu.Unlock()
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
		sdk.Call("gameLoadingFinished")
	}
	return nil
}

func (s *pokiWebSDK) GameplayStart(ctx context.Context) error {
	sdk, err := s.ensureInit(ctx)
	if err != nil {
		return err
	}
	if jsHasFunc(sdk, "gameplayStart") {
		sdk.Call("gameplayStart")
	}
	return nil
}

func (s *pokiWebSDK) GameplayStop(ctx context.Context) error {
	sdk, err := s.ensureInit(ctx)
	if err != nil {
		return err
	}
	if jsHasFunc(sdk, "gameplayStop") {
		sdk.Call("gameplayStop")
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
	_, err = awaitPromise(ctx, sdk.Call("commercialBreak"))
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
	val, err := awaitPromise(ctx, sdk.Call("rewardedBreak"))
	if err != nil {
		return false, err
	}
	return val.Type() == js.TypeBoolean && val.Bool(), nil
}

func (s *pokiWebSDK) Close() error {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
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
	closed           bool
	muted            bool
	listenerAttached bool
	listenerFn       js.Func
	nextSubID        uint64
	muteSubs         []cgMuteSub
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
	s.mu.Lock()
	closed := s.closed
	inited := s.inited
	s.mu.Unlock()
	if closed {
		return js.Undefined(), errors.New("liveops: CrazyGames SDK closed")
	}
	if inited {
		if sdk := jsCrazyGamesSDK(js.Global()); sdk.Truthy() {
			return sdk, nil
		}
	}
	if err := loadPortalScript(ctx, s.scriptURL, func() bool { return jsCrazyGamesSDK(js.Global()).Truthy() }); err != nil {
		return js.Undefined(), err
	}
	sdk := jsCrazyGamesSDK(js.Global())
	if !sdk.Truthy() {
		return js.Undefined(), errors.New("liveops: CrazyGames.SDK is unavailable")
	}
	if jsHasFunc(sdk, "init") {
		if _, err := awaitPromise(ctx, sdk.Call("init")); err != nil {
			return js.Undefined(), fmt.Errorf("liveops: CrazyGames.SDK.init: %w", err)
		}
	}
	muted := s.readMuteAudio(sdk)
	var subs []cgMuteSub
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
	attachListener := !s.listenerAttached
	if attachListener {
		gameObj := jsObject(sdk.Get("game"))
		if jsHasFunc(gameObj, "addSettingsChangeListener") {
			s.listenerAttached = true
			s.listenerFn = js.FuncOf(func(_ js.Value, args []js.Value) any {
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
			gameObj.Call("addSettingsChangeListener", s.listenerFn)
		}
	}
	s.mu.Unlock()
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
		gameObj.Call("loadingStart")
	}
	return nil
}

func (s *crazyGamesWebSDK) LoadingFinished(ctx context.Context) error {
	sdk, err := s.ensureInit(ctx)
	if err != nil {
		return err
	}
	if gameObj := jsObject(sdk.Get("game")); jsHasFunc(gameObj, "loadingStop") {
		gameObj.Call("loadingStop")
	}
	return nil
}

func (s *crazyGamesWebSDK) GameplayStart(ctx context.Context) error {
	sdk, err := s.ensureInit(ctx)
	if err != nil {
		return err
	}
	if gameObj := jsObject(sdk.Get("game")); jsHasFunc(gameObj, "gameplayStart") {
		gameObj.Call("gameplayStart")
	}
	return nil
}

func (s *crazyGamesWebSDK) GameplayStop(ctx context.Context) error {
	sdk, err := s.ensureInit(ctx)
	if err != nil {
		return err
	}
	if gameObj := jsObject(sdk.Get("game")); jsHasFunc(gameObj, "gameplayStop") {
		gameObj.Call("gameplayStop")
	}
	return nil
}

func (s *crazyGamesWebSDK) Happytime(ctx context.Context) error {
	sdk, err := s.ensureInit(ctx)
	if err != nil {
		return err
	}
	if gameObj := jsObject(sdk.Get("game")); jsHasFunc(gameObj, "happytime") {
		gameObj.Call("happytime")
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
	finish := func(ok bool, err error) {
		once.Do(func() {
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

	callbacks := map[string]any{
		"adStarted":  startedFn,
		"adFinished": finishedFn,
		"adError":    errorFn,
	}
	adObj.Call("requestAd", kind, callbacks)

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
	muted := s.muted
	inited := s.inited
	s.mu.Unlock()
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
				gameObj.Call("removeSettingsChangeListener", fn)
			}
		}
		fn.Release()
	}
	return nil
}
