//go:build js && wasm

package client

import (
	"context"
	"errors"
	"syscall/js"
)

func request(ctx context.Context, method, endpoint, token string, body []byte) (int, []byte, error) {
	if !js.Global().Get("fetch").Truthy() {
		return 0, nil, errors.New("browser fetch API unavailable")
	}
	headers := js.Global().Get("Object").New()
	headers.Set("Authorization", "Bearer "+token)
	opts := js.Global().Get("Object").New()
	opts.Set("method", method)
	opts.Set("headers", headers)
	if body != nil {
		headers.Set("Content-Type", "application/json")
		opts.Set("body", string(body))
	}
	promise := js.Global().Get("fetch").Invoke(endpoint, opts)
	type result struct {
		status int
		body   []byte
		err    error
	}
	done := make(chan result, 1)
	resolve := js.FuncOf(func(this js.Value, args []js.Value) any {
		if len(args) == 0 {
			done <- result{err: errors.New("fetch returned no response")}
			return nil
		}
		resp := args[0]
		textPromise := resp.Call("text")
		textResolve := js.FuncOf(func(this js.Value, args []js.Value) any {
			var b []byte
			if len(args) > 0 {
				b = []byte(args[0].String())
			}
			done <- result{status: resp.Get("status").Int(), body: b}
			return nil
		})
		textReject := js.FuncOf(func(this js.Value, args []js.Value) any {
			done <- result{err: errors.New("fetch response read failed")}
			return nil
		})
		textPromise.Call("then", textResolve).Call("catch", textReject)
		go func() { <-done; textResolve.Release(); textReject.Release() }()
		return nil
	})
	reject := js.FuncOf(func(this js.Value, args []js.Value) any { done <- result{err: errors.New("fetch failed")}; return nil })
	promise.Call("then", resolve).Call("catch", reject)
	var out result
	select {
	case out = <-done:
	case <-ctx.Done():
		resolve.Release()
		reject.Release()
		return 0, nil, ctx.Err()
	}
	resolve.Release()
	reject.Release()
	return out.status, out.body, out.err
}
