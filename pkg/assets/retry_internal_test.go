package assets

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/url"
	"testing"
)

type stubHTTPStatusError int

func (c stubHTTPStatusError) Error() string   { return fmt.Sprintf("http %d", int(c)) }
func (c stubHTTPStatusError) HTTPStatus() int { return int(c) }

type stubRetryableError struct {
	msg       string
	retryable bool
	wrapped   error
}

func (e stubRetryableError) Error() string   { return e.msg }
func (e stubRetryableError) Retryable() bool { return e.retryable }
func (e stubRetryableError) Unwrap() error   { return e.wrapped }

type stubNetError struct {
	msg       string
	timeout   bool
	temporary bool
}

func (e stubNetError) Error() string   { return e.msg }
func (e stubNetError) Timeout() bool   { return e.timeout }
func (e stubNetError) Temporary() bool { return e.temporary }

func TestStructuralRetryAndErrorClassification(t *testing.T) {
	cases := []struct {
		name      string
		err       error
		wantKind  loadErrorKind
		wantRetry bool
	}{
		{name: "nil", err: nil, wantKind: loadErrOther, wantRetry: false},
		{name: "http 404", err: fmt.Errorf("fetch: %w", stubHTTPStatusError(404)), wantKind: loadErrNotFound, wantRetry: false},
		{name: "http 410", err: fmt.Errorf("fetch: %w", stubHTTPStatusError(410)), wantKind: loadErrNotFound, wantRetry: false},
		{name: "http 400", err: fmt.Errorf("fetch: %w", stubHTTPStatusError(400)), wantKind: loadErrOther, wantRetry: false},
		{name: "http 403", err: fmt.Errorf("fetch: %w", stubHTTPStatusError(403)), wantKind: loadErrOther, wantRetry: false},
		{name: "http 429", err: fmt.Errorf("fetch: %w", stubHTTPStatusError(429)), wantKind: loadErrOther, wantRetry: true},
		{name: "http 500", err: fmt.Errorf("fetch: %w", stubHTTPStatusError(500)), wantKind: loadErrOther, wantRetry: true},
		{name: "http 503", err: fmt.Errorf("fetch: %w", stubHTTPStatusError(503)), wantKind: loadErrOther, wantRetry: true},
		{name: "non-retryable sentinel", err: fmt.Errorf("verify: %w", stubRetryableError{msg: "sha256 mismatch", retryable: false}), wantKind: loadErrOther, wantRetry: false},
		{name: "non-retryable suppresses net error", err: stubRetryableError{msg: "integrity failed", retryable: false, wrapped: stubNetError{msg: "i/o timeout", timeout: true}}, wantKind: loadErrOffline, wantRetry: false},
		{name: "explicitly retryable", err: stubRetryableError{msg: "try again", retryable: true}, wantKind: loadErrOther, wantRetry: true},
		{name: "net.Error timeout", err: fmt.Errorf("dial: %w", stubNetError{msg: "i/o timeout", timeout: true}), wantKind: loadErrOffline, wantRetry: true},
		{name: "net.Error non-timeout", err: stubNetError{msg: "no such host"}, wantKind: loadErrOffline, wantRetry: true},
		{name: "url.Error", err: &url.Error{Op: "Get", URL: "https://cdn.example.com/a", Err: errors.New("broken pipe")}, wantKind: loadErrOffline, wantRetry: true},
		{name: "url.Error wrapping canceled", err: &url.Error{Op: "Get", URL: "https://cdn.example.com/a", Err: context.Canceled}, wantKind: loadErrOther, wantRetry: false},
		{name: "unexpected EOF", err: io.ErrUnexpectedEOF, wantKind: loadErrOffline, wantRetry: true},
		{name: "context.Canceled", err: context.Canceled, wantKind: loadErrOther, wantRetry: false},
		// context.DeadlineExceeded implements net.Error (Timeout/Temporary), so it classifies as offline while remaining non-retryable.
		{name: "context.DeadlineExceeded", err: context.DeadlineExceeded, wantKind: loadErrOffline, wantRetry: false},
		{name: "MemoryBudgetError", err: &MemoryBudgetError{Group: "level1", GroupBytes: 20, GroupBudget: 10}, wantKind: loadErrOther, wantRetry: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := classifyLoadError(tc.err); got != tc.wantKind {
				t.Errorf("classifyLoadError(%v) = %v, want %v", tc.err, got, tc.wantKind)
			}
			if got := isTransientNetworkError(tc.err); got != tc.wantRetry {
				t.Errorf("isTransientNetworkError(%v) = %v, want %v", tc.err, got, tc.wantRetry)
			}
		})
	}
}
