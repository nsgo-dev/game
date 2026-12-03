//go:build js && wasm

package client

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"syscall/js"
)

func defaultTransport() Transport {
	return fetchTransport{}
}

type fetchTransport struct{}

func (fetchTransport) Do(ctx context.Context, req Request, maxBytes int64) (Response, error) {
	if err := ctx.Err(); err != nil {
		return Response{}, err
	}
	g := js.Global()
	fetchFn := g.Get("fetch")
	if fetchFn.Type() != js.TypeFunction {
		return Response{}, errors.New("leaderboard client: browser fetch API unavailable")
	}
	if maxBytes <= 0 {
		maxBytes = DefaultMaxResponseBytes
	}

	init := g.Get("Object").New()
	init.Set("method", req.Method)
	init.Set("redirect", "manual")
	init.Set("cache", "no-store")

	if len(req.Header) > 0 {
		headers := g.Get("Object").New()
		for k, v := range req.Header {
			headers.Set(k, v)
		}
		init.Set("headers", headers)
	}
	if len(req.Body) > 0 {
		u8 := g.Get("Uint8Array").New(len(req.Body))
		js.CopyBytesToJS(u8, req.Body)
		init.Set("body", u8)
	}

	var abort func()
	if ac := g.Get("AbortController"); ac.Type() == js.TypeFunction {
		ctrl := ac.New()
		init.Set("signal", ctrl.Get("signal"))
		var abortOnce sync.Once
		abort = func() {
			abortOnce.Do(func() {
				ctrl.Call("abort")
			})
		}
	}

	respVal, err := awaitPromise(ctx, fetchFn.Invoke(req.URL, init), abort)
	if err != nil {
		return Response{}, err
	}
	if respVal.Type() != js.TypeObject || respVal.IsNull() {
		return Response{}, errors.New("leaderboard client: fetch returned non-object response")
	}
	if t := respVal.Get("type"); t.Type() == js.TypeString {
		switch t.String() {
		case "opaqueredirect":
			if abort != nil {
				abort()
			}
			cancelResponseBody(respVal)
			return Response{}, errors.New("leaderboard client: unexpected redirect")
		case "opaque", "error":
			if abort != nil {
				abort()
			}
			cancelResponseBody(respVal)
			return Response{}, fmt.Errorf("leaderboard client: unexpected %s fetch response", t.String())
		}
	}

	statusVal := respVal.Get("status")
	if statusVal.Type() != js.TypeNumber {
		if abort != nil {
			abort()
		}
		cancelResponseBody(respVal)
		return Response{}, errors.New("leaderboard client: fetch returned non-numeric status")
	}
	status := statusVal.Int()
	if status <= 0 {
		if abort != nil {
			abort()
		}
		cancelResponseBody(respVal)
		return Response{}, fmt.Errorf("leaderboard client: unexpected fetch status %d", status)
	}
	var retryAfter string
	if headers := respVal.Get("headers"); headers.Type() == js.TypeObject && !headers.IsNull() && headers.Get("get").Type() == js.TypeFunction {
		if ra := headers.Call("get", "Retry-After"); ra.Type() == js.TypeString {
			retryAfter = ra.String()
		}
		if cl := headers.Call("get", "Content-Length"); cl.Type() == js.TypeString {
			if n, perr := strconv.ParseInt(strings.TrimSpace(cl.String()), 10, 64); perr == nil && n > maxBytes {
				if abort != nil {
					abort()
				}
				cancelResponseBody(respVal)
				return Response{}, fmt.Errorf("%w: Content-Length %d exceeds %d bytes", ErrResponseTooLarge, n, maxBytes)
			}
		}
	}

	body, err := readFetchBody(ctx, respVal, maxBytes, abort)
	if err != nil {
		return Response{}, err
	}
	return Response{
		StatusCode: status,
		RetryAfter: retryAfter,
		Body:       body,
	}, nil
}

func cancelResponseBody(respVal js.Value) {
	bodyVal := respVal.Get("body")
	if bodyVal.Type() == js.TypeObject && !bodyVal.IsNull() && bodyVal.Get("cancel").Type() == js.TypeFunction {
		ignorePromise(bodyVal.Call("cancel"))
	}
}

func readFetchBody(ctx context.Context, respVal js.Value, maxBytes int64, abort func()) ([]byte, error) {
	bodyVal := respVal.Get("body")
	if bodyVal.Type() == js.TypeObject && !bodyVal.IsNull() && bodyVal.Get("getReader").Type() == js.TypeFunction {
		reader := bodyVal.Call("getReader")
		var cancelOnce sync.Once
		cancelReader := func() {
			cancelOnce.Do(func() {
				if abort != nil {
					abort()
				}
				if reader.Type() == js.TypeObject && !reader.IsNull() && reader.Get("cancel").Type() == js.TypeFunction {
					// Attach a no-op rejection handler so canceling an already-aborted stream does not log an unhandled rejection.
					ignorePromise(reader.Call("cancel"))
				}
			})
		}
		finished := false
		defer func() {
			if !finished {
				cancelReader()
				return
			}
			if reader.Type() == js.TypeObject && !reader.IsNull() && reader.Get("releaseLock").Type() == js.TypeFunction {
				reader.Call("releaseLock")
			}
		}()

		g := js.Global()
		uint8Array := g.Get("Uint8Array")
		arrayBuffer := g.Get("ArrayBuffer")
		hasIsView := arrayBuffer.Type() == js.TypeFunction && arrayBuffer.Get("isView").Type() == js.TypeFunction
		var out []byte
		for {
			if err := ctx.Err(); err != nil {
				cancelReader()
				return nil, err
			}
			chunk, err := awaitPromise(ctx, reader.Call("read"), cancelReader)
			if err != nil {
				cancelReader()
				return nil, err
			}
			if chunk.Type() != js.TypeObject || chunk.IsNull() {
				cancelReader()
				return nil, errors.New("leaderboard client: malformed stream chunk")
			}
			if chunk.Get("done").Bool() {
				finished = true
				return out, nil
			}
			val := chunk.Get("value")
			if val.Type() != js.TypeObject || val.IsNull() {
				continue
			}
			if !val.InstanceOf(uint8Array) {
				if hasIsView && arrayBuffer.Call("isView", val).Bool() {
					val = uint8Array.New(val.Get("buffer"), val.Get("byteOffset"), val.Get("byteLength"))
				} else {
					val = uint8Array.New(val)
				}
			}
			n := val.Get("byteLength").Int()
			if n <= 0 {
				continue
			}
			if int64(len(out))+int64(n) > maxBytes {
				cancelReader()
				return nil, fmt.Errorf("%w: response exceeds %d bytes", ErrResponseTooLarge, maxBytes)
			}
			start := len(out)
			out = append(out, make([]byte, n)...)
			js.CopyBytesToGo(out[start:], val)
		}
	}

	// Fallback when Response.body stream is absent (for example minimal fetch shims): read ArrayBuffer and enforce maxBytes.
	if respVal.Get("arrayBuffer").Type() != js.TypeFunction {
		return nil, errors.New("leaderboard client: fetch response has neither body stream nor arrayBuffer")
	}
	abVal, err := awaitPromise(ctx, respVal.Call("arrayBuffer"), abort)
	if err != nil {
		return nil, err
	}
	if abVal.Type() != js.TypeObject || abVal.IsNull() {
		return nil, nil
	}
	u8 := js.Global().Get("Uint8Array").New(abVal)
	n := u8.Get("byteLength").Int()
	if n < 0 || int64(n) > maxBytes {
		return nil, fmt.Errorf("%w: response exceeds %d bytes", ErrResponseTooLarge, maxBytes)
	}
	out := make([]byte, n)
	js.CopyBytesToGo(out, u8)
	return out, nil
}

// awaitPromise waits for promise to resolve or reject, releasing both js.Func callbacks once on settlement (including post-abort rejection or callback panic).
func awaitPromise(ctx context.Context, promise js.Value, abort func()) (js.Value, error) {
	if promise.Type() != js.TypeObject || promise.IsNull() || promise.Get("then").Type() != js.TypeFunction {
		return js.Value{}, errors.New("leaderboard client: expected JavaScript Promise")
	}
	type outcome struct {
		val js.Value
		err error
	}
	ch := make(chan outcome, 1)
	var once sync.Once
	var onFulfilled, onRejected js.Func
	release := func() {
		onFulfilled.Release()
		onRejected.Release()
	}
	finish := func(res outcome) {
		once.Do(func() {
			release()
			ch <- res
		})
	}
	onFulfilled = js.FuncOf(func(_ js.Value, args []js.Value) any {
		var v js.Value
		if len(args) > 0 {
			v = args[0]
		}
		finish(outcome{val: v})
		return nil
	})
	onRejected = js.FuncOf(func(_ js.Value, args []js.Value) any {
		defer finish(outcome{err: errors.New("fetch failed")})
		msg := jsErrorMessage(args)
		finish(outcome{err: errors.New(msg)})
		return nil
	})
	attached := false
	defer func() {
		if !attached {
			once.Do(release)
		}
	}()
	promise.Call("then", onFulfilled, onRejected)
	attached = true

	select {
	case res := <-ch:
		return res.val, res.err
	case <-ctx.Done():
		if abort != nil {
			abort()
		}
		return js.Value{}, ctx.Err()
	}
}

func ignorePromise(p js.Value) {
	if p.Type() != js.TypeObject || p.IsNull() || p.Get("then").Type() != js.TypeFunction {
		return
	}
	var once sync.Once
	var fn js.Func
	fn = js.FuncOf(func(_ js.Value, _ []js.Value) any {
		once.Do(fn.Release)
		return nil
	})
	attached := false
	defer func() {
		if !attached {
			once.Do(fn.Release)
		}
	}()
	p.Call("then", fn, fn)
	attached = true
}

func jsErrorMessage(args []js.Value) string {
	const fallback = "fetch failed"
	if len(args) == 0 {
		return fallback
	}
	a := args[0]
	switch a.Type() {
	case js.TypeObject:
		if !a.IsNull() {
			if m := a.Get("message"); m.Type() == js.TypeString && m.String() != "" {
				return m.String()
			}
			if toStr := a.Get("toString"); toStr.Type() == js.TypeFunction {
				if s := a.Call("toString"); s.Type() == js.TypeString && s.String() != "" {
					return s.String()
				}
			}
		}
	case js.TypeString:
		if s := a.String(); s != "" {
			return s
		}
	}
	return fallback
}
