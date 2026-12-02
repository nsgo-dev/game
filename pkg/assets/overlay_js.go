//go:build js && wasm

package assets

import (
	"encoding/json"
	"io/fs"
	"syscall/js"
)

func safeJS(fn func()) (ok bool) {
	ok = true
	defer func() {
		if recover() != nil {
			ok = false
		}
	}()
	fn()
	return ok
}

func webOverlayToken() string {
	var token string
	safeJS(func() {
		loc := js.Global().Get("location")
		if !loc.Truthy() {
			return
		}
		search := loc.Get("search").String()
		if search == "" {
			return
		}
		params := js.Global().Get("URLSearchParams").New(search)
		v := params.Call("get", "overlay")
		if v.Type() == js.TypeString {
			token = v.String()
		}
	})
	if !isValidOverlayToken(token) {
		return ""
	}
	return token
}

func stringifyJSValue(v js.Value) ([]byte, bool) {
	if !v.Truthy() {
		return nil, false
	}
	if v.Type() == js.TypeString {
		return []byte(v.String()), true
	}
	var raw string
	ok := safeJS(func() {
		res := js.Global().Get("JSON").Call("stringify", v)
		if res.Type() == js.TypeString {
			raw = res.String()
		}
	})
	if !ok || raw == "" {
		return nil, false
	}
	return []byte(raw), true
}

func readRawWebOverlay() []byte {
	global := js.Global()

	// 1. Direct object injected on the iframe window (tests or custom hosts).
	var direct js.Value
	if safeJS(func() { direct = global.Get("__nsgoPlaygroundOverlay") }) && direct.Truthy() {
		if raw, ok := stringifyJSValue(direct); ok {
			return raw
		}
	}

	token := webOverlayToken()
	if token == "" {
		return nil
	}

	// 2. Same-origin parent window registry populated before iframe mount.
	var parentEntry js.Value
	if safeJS(func() {
		parent := global.Get("parent")
		if !parent.Truthy() || parent.Equal(global) {
			return
		}
		reg := parent.Get("__nsgoPlaygroundOverlays")
		if !reg.Truthy() {
			return
		}
		hasOwn := global.Get("Object").Get("prototype").Get("hasOwnProperty").Call("call", reg, token)
		if !hasOwn.Bool() {
			return
		}
		parentEntry = reg.Get(token)
	}) && parentEntry.Truthy() {
		if raw, ok := stringifyJSValue(parentEntry); ok {
			return raw
		}
	}

	// 3. Same-origin sessionStorage fallback (also enables "Open in a new tab").
	var stored string
	if safeJS(func() {
		storage := global.Get("sessionStorage")
		if !storage.Truthy() {
			return
		}
		item := storage.Call("getItem", webOverlayStoragePrefix+token)
		if item.Type() == js.TypeString {
			stored = item.String()
		}
	}) && stored != "" {
		return []byte(stored)
	}

	return nil
}

func webOverlay(app string) fs.FS {
	raw := readRawWebOverlay()
	if len(raw) == 0 {
		return nil
	}
	fsys, err := parseWebOverlayJSON(app, raw)
	if err != nil {
		return nil
	}
	return fsys
}

func reportWebOverlay(app string, applied []string, loadErr error) {
	status := buildWebOverlayStatus(app, webOverlayToken(), applied, loadErr)
	raw, err := json.Marshal(status)
	if err != nil {
		return
	}
	safeJS(func() {
		global := js.Global()
		obj := global.Get("JSON").Call("parse", string(raw))
		global.Set("__nsgoPlaygroundStatus", obj)

		parent := global.Get("parent")
		if !parent.Truthy() || parent.Equal(global) {
			return
		}
		loc := global.Get("location")
		if !loc.Truthy() {
			return
		}
		origin := loc.Get("origin").String()
		if origin == "" || origin == "null" {
			return
		}
		parent.Call("postMessage", obj, origin)
	})
}
