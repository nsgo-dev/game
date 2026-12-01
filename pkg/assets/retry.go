package assets

import (
	"context"
	"errors"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

const (
	// DefaultItemRetries is the default number of additional attempts for a
	// network-backed asset item that fails with a transient error during a
	// group load.
	DefaultItemRetries = 2
	// DefaultItemRetryBackoff is the initial wait before the first per-item
	// retry; each subsequent attempt doubles the wait.
	DefaultItemRetryBackoff = 200 * time.Millisecond
)

type loadErrorKind uint8

const (
	loadErrOther loadErrorKind = iota
	loadErrOffline
	loadErrNotFound
)

func classifyLoadError(err error) loadErrorKind {
	if isNotFoundError(err) {
		return loadErrNotFound
	}
	if isOfflineError(err) {
		return loadErrOffline
	}
	return loadErrOther
}

func isNotFoundError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, core.ErrAssetNotFound) || errors.Is(err, fs.ErrNotExist) || errors.Is(err, os.ErrNotExist) {
		return true
	}
	var statusErr *remoteHTTPStatusError
	if errors.As(err, &statusErr) {
		return statusErr.statusCode == http.StatusNotFound || statusErr.statusCode == http.StatusGone
	}
	return false
}

func isOfflineError(err error) bool {
	if err == nil || errors.Is(err, context.Canceled) || isNotFoundError(err) {
		return false
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return true
	}
	var urlErr *url.Error
	if errors.As(err, &urlErr) {
		return !errors.Is(urlErr.Err, context.Canceled)
	}
	if errors.Is(err, io.ErrUnexpectedEOF) {
		return true
	}
	// Browser fetch() rejections in js/wasm and wrapped transport errors surface
	// as string errors rather than net.Error.
	msg := strings.ToLower(err.Error())
	for _, needle := range []string{
		"failed to fetch",
		"networkerror",
		"network request failed",
		"load failed",
		"net::err_",
		"err_internet_disconnected",
		"offline",
		"connection refused",
		"connection reset",
		"network is unreachable",
		"no route to host",
	} {
		if strings.Contains(msg, needle) {
			return true
		}
	}
	return false
}

func isTransientNetworkError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	if errors.Is(err, ErrHashMismatch) || errors.Is(err, ErrSizeMismatch) || isNotFoundError(err) {
		return false
	}
	var budget *MemoryBudgetError
	if errors.As(err, &budget) {
		return false
	}
	var statusErr *remoteHTTPStatusError
	if errors.As(err, &statusErr) {
		return statusErr.retryable()
	}
	if isOfflineError(err) {
		return true
	}
	var tempErr interface{ Temporary() bool }
	if errors.As(err, &tempErr) && tempErr.Temporary() {
		return true
	}
	var timeoutErr interface{ Timeout() bool }
	if errors.As(err, &timeoutErr) && timeoutErr.Timeout() {
		return true
	}
	return false
}

func (g *Group) itemRetryPolicy(uri string) (retries int, backoff time.Duration) {
	// Avoid double-retrying when WithRemote already retries this URI itself.
	if g.m.remote != nil && g.m.remote.has(uri) && g.m.remote.retries > 0 {
		return 0, 0
	}
	return g.m.itemRetries, g.m.itemRetryBackoff
}

func (g *Group) readWithRetry(ctx context.Context, uri string, read func(context.Context, string) ([]byte, error)) ([]byte, error) {
	retries, backoff := g.itemRetryPolicy(uri)
	var lastErr error
	for attempt := 0; attempt <= retries; attempt++ {
		if attempt > 0 {
			delay := backoff << (attempt - 1)
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, ctx.Err()
			case <-timer.C:
			}
		}
		data, err := read(ctx, uri)
		if err == nil {
			return data, nil
		}
		lastErr = err
		if !isTransientNetworkError(err) || attempt == retries {
			return nil, err
		}
	}
	return nil, lastErr
}
