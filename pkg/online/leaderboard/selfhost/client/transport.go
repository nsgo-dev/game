package client

import "context"

// Request is an HTTP request passed to a Transport.
type Request struct {
	// Method is the HTTP method ("GET" or "POST").
	Method string
	// URL is the full request URL, including any escaped path and query string.
	URL string
	// Header holds single-valued HTTP request headers (such as Authorization and Content-Type).
	Header map[string]string
	// Body is the optional request body bytes.
	Body []byte
}

// Response is an HTTP response returned by a Transport.
type Response struct {
	// StatusCode is the HTTP status code.
	StatusCode int
	// RetryAfter is the raw Retry-After response header value, if present.
	RetryAfter string
	// Body is the response body bytes, bounded by the maxBytes argument passed to Transport.Do.
	Body []byte
}

// Transport executes a single HTTP request and reads its response body up to maxBytes.
// Implementations must respect ctx cancellation, must not follow HTTP redirects (so bearer tokens are never forwarded),
// and must return an error wrapping ErrResponseTooLarge when the response body exceeds maxBytes.
type Transport interface {
	Do(ctx context.Context, req Request, maxBytes int64) (Response, error)
}

// TransportFunc adapts a function to Transport.
type TransportFunc func(ctx context.Context, req Request, maxBytes int64) (Response, error)

// Do calls f(ctx, req, maxBytes).
func (f TransportFunc) Do(ctx context.Context, req Request, maxBytes int64) (Response, error) {
	return f(ctx, req, maxBytes)
}

// DefaultTransport returns the platform default Transport: net/http on native targets and the browser fetch API on js/wasm.
func DefaultTransport() Transport {
	return defaultTransport()
}
