// Package modelclient implements the shared HTTP wire client for Anthropic Messages
// and OpenAI-compatible Chat Completions endpoints used by both the editor's built-in
// agent and the agent evaluation harness.
package modelclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"
)

const (
	// FormatAnthropic selects the Anthropic Messages API (/v1/messages).
	FormatAnthropic = "anthropic"
	// FormatOpenAI selects the OpenAI-compatible Chat Completions API (/v1/chat/completions).
	FormatOpenAI = "openai"

	// DefaultAnthropicAPIVersion is the default anthropic-version request header.
	DefaultAnthropicAPIVersion = "2023-06-01"

	// DefaultMaxResponseBytes bounds the size of any single HTTP response body read from a model server.
	DefaultMaxResponseBytes int64 = 8 << 20
)

var (
	// ErrEndpointInsecure is returned when an endpoint URL is malformed, contains embedded credentials,
	// or uses plaintext http:// to a non-loopback host.
	ErrEndpointInsecure = errors.New("modelclient: endpoint must use https:// (or loopback http://)")

	// ErrFormatUnsupported is returned when an API format is neither anthropic nor openai.
	ErrFormatUnsupported = errors.New("modelclient: unsupported API format")

	// ErrResponseTooLarge is returned when a server response exceeds MaxResponseBytes.
	ErrResponseTooLarge = errors.New("modelclient: response exceeded maximum size")

	// ErrDecodeResponse is returned when a 2xx server response cannot be decoded as valid JSON.
	ErrDecodeResponse = errors.New("modelclient: decode response")
)

// HTTPError represents a non-2xx HTTP status returned by a model endpoint.
type HTTPError struct {
	StatusCode int
	ErrType    string
	Message    string
	Retryable  bool
}

func (e *HTTPError) Error() string {
	if e == nil {
		return ""
	}
	if strings.TrimSpace(e.Message) != "" {
		return fmt.Sprintf("HTTP %d: %s", e.StatusCode, strings.TrimSpace(e.Message))
	}
	return fmt.Sprintf("HTTP %d", e.StatusCode)
}

// IsRetryableStatus reports whether statusCode is a transient error worth retrying (429, 5xx, 529 overloaded).
func IsRetryableStatus(statusCode int) bool {
	switch statusCode {
	case http.StatusTooManyRequests, http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout, 529:
		return true
	default:
		return false
	}
}

// IsLoopbackHost reports whether host is localhost or a loopback IP address.
func IsLoopbackHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if h == "localhost" {
		return true
	}
	addr, err := netip.ParseAddr(h)
	return err == nil && addr.IsLoopback()
}

// IsLoopbackEndpoint reports whether raw parses as a URL targeting a loopback host.
func IsLoopbackEndpoint(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return false
	}
	u, err := url.Parse(raw)
	if err != nil || u == nil {
		return false
	}
	return IsLoopbackHost(u.Hostname())
}

// ValidateEndpoint parses raw and enforces https:// for remote hosts or http:// only for loopback hosts,
// refusing embedded credentials and missing hosts.
func ValidateEndpoint(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u == nil {
		return nil, fmt.Errorf("%w: invalid URL", ErrEndpointInsecure)
	}
	if u.User != nil {
		return nil, fmt.Errorf("%w: URL must not include embedded credentials", ErrEndpointInsecure)
	}
	host := u.Hostname()
	if host == "" {
		return nil, fmt.Errorf("%w: missing host", ErrEndpointInsecure)
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
	case "http":
		if !IsLoopbackHost(host) {
			return nil, fmt.Errorf("%w: refusing plaintext http:// to non-loopback host %q", ErrEndpointInsecure, host)
		}
	default:
		return nil, fmt.Errorf("%w: unsupported scheme %q", ErrEndpointInsecure, u.Scheme)
	}
	return u, nil
}

// ResolveEndpoint validates raw and resolves it to the concrete request endpoint for format.
func ResolveEndpoint(raw, format string) (string, error) {
	u, err := ValidateEndpoint(raw)
	if err != nil {
		return "", err
	}
	return resolveCompletionURL(u, format)
}

// ResolveBaseURL parses a base or full endpoint URL without rejecting non-loopback http:// (for CLI harnesses
// that connect to local network proxies) and resolves the completion endpoint for format.
func ResolveBaseURL(raw, format string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u == nil || u.Hostname() == "" {
		return "", fmt.Errorf("%w: invalid URL", ErrEndpointInsecure)
	}
	return resolveCompletionURL(u, format)
}

func resolveCompletionURL(u *url.URL, format string) (string, error) {
	cp := *u
	trimmed := strings.TrimSuffix(cp.Path, "/")
	switch format {
	case "", FormatAnthropic:
		switch {
		case trimmed == "":
			cp.Path = "/v1/messages"
		case strings.HasSuffix(trimmed, "/v1"):
			cp.Path = trimmed + "/messages"
		}
	case FormatOpenAI:
		switch {
		case trimmed == "":
			cp.Path = "/v1/chat/completions"
		case strings.HasSuffix(trimmed, "/v1"):
			cp.Path = trimmed + "/chat/completions"
		}
	default:
		return "", fmt.Errorf("%w: %q", ErrFormatUnsupported, format)
	}
	return cp.String(), nil
}

// ResolveModelsURL validates raw and returns the model-listing URL (GET .../models) for format.
func ResolveModelsURL(raw, format string) (string, error) {
	u, err := ValidateEndpoint(raw)
	if err != nil {
		return "", err
	}
	if format != "" && format != FormatAnthropic && format != FormatOpenAI {
		return "", fmt.Errorf("%w: %q", ErrFormatUnsupported, format)
	}
	cp := *u
	trimmed := strings.TrimSuffix(cp.Path, "/")
	switch {
	case trimmed == "":
		cp.Path = "/v1/models"
	case strings.HasSuffix(trimmed, "/chat/completions"):
		cp.Path = strings.TrimSuffix(trimmed, "/chat/completions") + "/models"
	case strings.HasSuffix(trimmed, "/messages"):
		cp.Path = strings.TrimSuffix(trimmed, "/messages") + "/models"
	case strings.HasSuffix(trimmed, "/models"):
		cp.Path = trimmed
	default:
		cp.Path = trimmed + "/models"
	}
	return cp.String(), nil
}

// CheckRedirect prevents credential leaks across hosts and https-to-http downgrades.
func CheckRedirect(req *http.Request, via []*http.Request) error {
	if len(via) == 0 {
		return nil
	}
	if len(via) >= 3 {
		return errors.New("modelclient: too many redirects from model endpoint")
	}
	orig := via[0].URL
	next := req.URL
	if orig == nil || next == nil {
		return ErrEndpointInsecure
	}
	if !strings.EqualFold(orig.Hostname(), next.Hostname()) || orig.Port() != next.Port() {
		return errors.New("modelclient: refusing cross-host redirect from model endpoint")
	}
	if strings.EqualFold(orig.Scheme, "https") && !strings.EqualFold(next.Scheme, "https") {
		return errors.New("modelclient: refusing https-to-http downgrade redirect from model endpoint")
	}
	return nil
}

// --- Anthropic Messages wire types ---

// AnthropicCacheControl marks a prompt block or tool definition as cacheable by Anthropic Messages.
type AnthropicCacheControl struct {
	Type string `json:"type"`
}

// AnthropicSystemBlock is one structured system prompt block in an Anthropic Messages request.
type AnthropicSystemBlock struct {
	Type         string                 `json:"type"`
	Text         string                 `json:"text"`
	CacheControl *AnthropicCacheControl `json:"cache_control,omitempty"`
}

// AnthropicTool describes a tool for the Anthropic Messages API.
type AnthropicTool struct {
	Name         string                 `json:"name"`
	Description  string                 `json:"description,omitempty"`
	InputSchema  json.RawMessage        `json:"input_schema"`
	CacheControl *AnthropicCacheControl `json:"cache_control,omitempty"`
}

// AnthropicMessage is one message turn in an Anthropic Messages request.
type AnthropicMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

// AnthropicContentBlock is one block inside an Anthropic message or response.
type AnthropicContentBlock struct {
	Type      string          `json:"type"`
	Text      string          `json:"text,omitempty"`
	ID        string          `json:"id,omitempty"`
	Name      string          `json:"name,omitempty"`
	Input     json.RawMessage `json:"input,omitempty"`
	ToolUseID string          `json:"tool_use_id,omitempty"`
	Content   string          `json:"content,omitempty"`
	IsError   bool            `json:"is_error,omitempty"`
}

// AnthropicRequest is the JSON request body for POST /v1/messages.
// When SystemBlocks is non-empty, "system" is encoded as an array of AnthropicSystemBlock
// (supporting cache_control); otherwise System is encoded as a plain string when non-empty.
type AnthropicRequest struct {
	Model        string                 `json:"model"`
	MaxTokens    int                    `json:"max_tokens"`
	System       string                 `json:"-"`
	SystemBlocks []AnthropicSystemBlock `json:"-"`
	Tools        []AnthropicTool        `json:"tools,omitempty"`
	Messages     []AnthropicMessage     `json:"messages"`
}

// MarshalJSON encodes AnthropicRequest with "system" formatted either as structured SystemBlocks
// (when non-empty) or as a plain System string.
func (r AnthropicRequest) MarshalJSON() ([]byte, error) {
	wire := struct {
		Model     string             `json:"model"`
		MaxTokens int                `json:"max_tokens"`
		System    any                `json:"system,omitempty"`
		Tools     []AnthropicTool    `json:"tools,omitempty"`
		Messages  []AnthropicMessage `json:"messages"`
	}{
		Model:     r.Model,
		MaxTokens: r.MaxTokens,
		Tools:     r.Tools,
		Messages:  r.Messages,
	}
	if len(r.SystemBlocks) > 0 {
		wire.System = r.SystemBlocks
	} else if r.System != "" {
		wire.System = r.System
	}
	return json.Marshal(wire)
}

// AnthropicUsage reports token counts returned by Anthropic Messages.
type AnthropicUsage struct {
	InputTokens              int `json:"input_tokens"`
	CacheCreationInputTokens int `json:"cache_creation_input_tokens,omitempty"`
	CacheReadInputTokens     int `json:"cache_read_input_tokens,omitempty"`
	OutputTokens             int `json:"output_tokens"`
}

// AnthropicResponse is the decoded response from POST /v1/messages.
type AnthropicResponse struct {
	ID         string                  `json:"id"`
	Model      string                  `json:"model"`
	StopReason string                  `json:"stop_reason"`
	Content    []AnthropicContentBlock `json:"content"`
	Usage      AnthropicUsage          `json:"usage"`
}

// --- OpenAI-compatible Chat Completions wire types ---

// OpenAITool describes a function tool for the OpenAI Chat Completions API.
type OpenAITool struct {
	Type     string             `json:"type"`
	Function OpenAIFunctionSpec `json:"function"`
}

// OpenAIFunctionSpec describes a function name, description, and JSON Schema parameters.
type OpenAIFunctionSpec struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters"`
}

// OpenAIToolCall describes one function call returned by an assistant message.
type OpenAIToolCall struct {
	ID       string             `json:"id"`
	Type     string             `json:"type"`
	Function OpenAIFunctionCall `json:"function"`
}

// OpenAIFunctionCall holds the tool name and JSON-encoded arguments string.
type OpenAIFunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// OpenAIMessage is one message turn in an OpenAI Chat Completions request.
type OpenAIMessage struct {
	Role       string           `json:"role"`
	Content    any              `json:"content,omitempty"`
	ToolCalls  []OpenAIToolCall `json:"tool_calls,omitempty"`
	ToolCallID string           `json:"tool_call_id,omitempty"`
}

// OpenAIRequest is the JSON request body for POST /v1/chat/completions.
type OpenAIRequest struct {
	Model     string          `json:"model"`
	MaxTokens int             `json:"max_tokens,omitempty"`
	Messages  []OpenAIMessage `json:"messages"`
	Tools     []OpenAITool    `json:"tools,omitempty"`
}

// OpenAIPromptTokensDetails reports optional cached-token counts inside OpenAI prompt_tokens.
type OpenAIPromptTokensDetails struct {
	CachedTokens int `json:"cached_tokens,omitempty"`
}

// OpenAIUsage reports token counts returned by OpenAI Chat Completions.
type OpenAIUsage struct {
	PromptTokens        int                        `json:"prompt_tokens"`
	CompletionTokens    int                        `json:"completion_tokens"`
	PromptTokensDetails *OpenAIPromptTokensDetails `json:"prompt_tokens_details,omitempty"`
}

// OpenAIChoiceMessage holds the assistant message inside a completion choice.
type OpenAIChoiceMessage struct {
	Role      string           `json:"role"`
	Content   string           `json:"content"`
	ToolCalls []OpenAIToolCall `json:"tool_calls"`
}

// OpenAIChoice is one choice returned by OpenAI Chat Completions.
type OpenAIChoice struct {
	Message      OpenAIChoiceMessage `json:"message"`
	FinishReason string              `json:"finish_reason"`
}

// OpenAIResponse is the decoded response from POST /v1/chat/completions.
type OpenAIResponse struct {
	Choices []OpenAIChoice `json:"choices"`
	Usage   OpenAIUsage    `json:"usage"`
}

// --- Client ---

// Client sends Anthropic Messages, OpenAI Chat Completions, and model-listing HTTP requests.
type Client struct {
	HTTPClient       *http.Client
	MaxResponseBytes int64
	AnthropicVersion string
}

func (c *Client) httpClient() *http.Client {
	if c != nil && c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{
		Timeout:       60 * time.Second,
		CheckRedirect: CheckRedirect,
	}
}

func (c *Client) maxResponseBytes() int64 {
	if c != nil && c.MaxResponseBytes > 0 {
		return c.MaxResponseBytes
	}
	return DefaultMaxResponseBytes
}

func (c *Client) anthropicVersion() string {
	if c != nil && strings.TrimSpace(c.AnthropicVersion) != "" {
		return strings.TrimSpace(c.AnthropicVersion)
	}
	return DefaultAnthropicAPIVersion
}

// DoAnthropic sends one Anthropic Messages request to endpoint.
func (c *Client) DoAnthropic(ctx context.Context, endpoint, apiKey string, payload AnthropicRequest) (*AnthropicResponse, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encode anthropic request: %w", err)
	}
	headers := map[string]string{
		"Content-Type":      "application/json",
		"anthropic-version": c.anthropicVersion(),
	}
	if strings.TrimSpace(apiKey) != "" {
		headers["x-api-key"] = strings.TrimSpace(apiKey)
	}
	data, err := c.doRequest(ctx, http.MethodPost, endpoint, headers, body)
	if err != nil {
		return nil, err
	}
	var decoded AnthropicResponse
	if err := json.Unmarshal(data, &decoded); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrDecodeResponse, err)
	}
	return &decoded, nil
}

// DoOpenAI sends one OpenAI-compatible Chat Completions request to endpoint.
func (c *Client) DoOpenAI(ctx context.Context, endpoint, apiKey string, payload OpenAIRequest) (*OpenAIResponse, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encode openai request: %w", err)
	}
	headers := map[string]string{
		"Content-Type": "application/json",
	}
	if strings.TrimSpace(apiKey) != "" {
		headers["Authorization"] = "Bearer " + strings.TrimSpace(apiKey)
	}
	data, err := c.doRequest(ctx, http.MethodPost, endpoint, headers, body)
	if err != nil {
		return nil, err
	}
	var decoded OpenAIResponse
	if err := json.Unmarshal(data, &decoded); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrDecodeResponse, err)
	}
	return &decoded, nil
}

// DoWithRetry executes fn up to maxRetries+1 attempts, retrying transport errors and retryable HTTPError statuses
// with exponential backoff starting at baseBackoff (negative disables delay).
func DoWithRetry[T any](ctx context.Context, maxRetries int, baseBackoff time.Duration, fn func(context.Context) (T, error)) (T, error) {
	var zero T
	var lastErr error
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 && baseBackoff > 0 {
			delay := baseBackoff * time.Duration(1<<(attempt-1))
			timer := time.NewTimer(delay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return zero, ctx.Err()
			case <-timer.C:
			}
		}
		res, err := fn(ctx)
		if err == nil {
			return res, nil
		}
		lastErr = err
		if ctx.Err() != nil {
			return zero, ctx.Err()
		}
		var httpErr *HTTPError
		if errors.As(err, &httpErr) {
			if !httpErr.Retryable {
				return zero, err
			}
			continue
		}
		if errors.Is(err, ErrEndpointInsecure) || errors.Is(err, ErrFormatUnsupported) || errors.Is(err, ErrResponseTooLarge) || errors.Is(err, ErrDecodeResponse) {
			return zero, err
		}
	}
	return zero, lastErr
}

// ListModels queries the server's /models endpoint and returns the sorted unique model IDs it advertises.
func (c *Client) ListModels(ctx context.Context, format, endpoint, apiKey string) ([]string, error) {
	modelsURL, err := ResolveModelsURL(endpoint, format)
	if err != nil {
		return nil, err
	}
	headers := map[string]string{
		"Accept": "application/json",
	}
	if format == FormatOpenAI {
		if strings.TrimSpace(apiKey) != "" {
			headers["Authorization"] = "Bearer " + strings.TrimSpace(apiKey)
		}
	} else {
		headers["anthropic-version"] = c.anthropicVersion()
		if strings.TrimSpace(apiKey) != "" {
			headers["x-api-key"] = strings.TrimSpace(apiKey)
		}
	}
	data, err := c.doRequest(ctx, http.MethodGet, modelsURL, headers, nil)
	if err != nil {
		return nil, err
	}
	var payload struct {
		Data []struct {
			ID string `json:"id"`
		} `json:"data"`
		Models []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"models"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrDecodeResponse, err)
	}
	seen := make(map[string]struct{}, len(payload.Data)+len(payload.Models))
	ids := make([]string, 0, len(payload.Data)+len(payload.Models))
	add := func(id string) {
		id = strings.TrimSpace(id)
		if id == "" {
			return
		}
		if _, dup := seen[id]; dup {
			return
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	for _, m := range payload.Data {
		add(m.ID)
	}
	for _, m := range payload.Models {
		if m.ID != "" {
			add(m.ID)
		} else {
			add(m.Name)
		}
	}
	slices.Sort(ids)
	return ids, nil
}

func (c *Client) doRequest(ctx context.Context, method, endpoint string, headers map[string]string, body []byte) ([]byte, error) {
	var bodyReader io.Reader
	if len(body) > 0 {
		bodyReader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, bodyReader)
	if err != nil {
		return nil, fmt.Errorf("build HTTP request: %w", err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := c.httpClient().Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	maxBytes := c.maxResponseBytes()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read HTTP response: %w", err)
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("%w (%d bytes)", ErrResponseTooLarge, maxBytes)
	}
	if resp.StatusCode >= 400 {
		errType, msg := parseErrorBody(data)
		return nil, &HTTPError{
			StatusCode: resp.StatusCode,
			ErrType:    errType,
			Message:    msg,
			Retryable:  IsRetryableStatus(resp.StatusCode),
		}
	}
	return data, nil
}

func parseErrorBody(data []byte) (errType, msg string) {
	var env struct {
		Error json.RawMessage `json:"error"`
	}
	if json.Unmarshal(data, &env) == nil && len(env.Error) > 0 {
		var obj struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		}
		if json.Unmarshal(env.Error, &obj) == nil {
			errType = strings.TrimSpace(obj.Type)
			msg = strings.TrimSpace(obj.Message)
		}
		if msg == "" {
			var str string
			if json.Unmarshal(env.Error, &str) == nil {
				msg = strings.TrimSpace(str)
			}
		}
	}
	if msg == "" {
		msg = strings.TrimSpace(string(data))
	}
	return errType, msg
}
