//go:build js && wasm

package ngio

import (
	"net/url"
	"strings"
	"syscall/js"
)

func detectSessionID() string {
	g := js.Global()
	if !g.Truthy() {
		return ""
	}
	loc := g.Get("location")
	if loc.Type() != js.TypeObject || loc.IsNull() {
		return ""
	}
	search := loc.Get("search")
	if search.Type() != js.TypeString {
		return ""
	}
	q, err := url.ParseQuery(strings.TrimPrefix(search.String(), "?"))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(q.Get("ngio_session_id"))
}
