// Package ngio implements a pure-Go client for the Newgrounds.io v3 JSON gateway
// used by achievements (medals) and leaderboard (scoreboards).
package ngio

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// DefaultEndpoint is the production Newgrounds.io v3 HTTP gateway URL.
const DefaultEndpoint = "https://www.newgrounds.io/gateway_v3.php"

const (
	defaultTimeout   = 10 * time.Second
	maxResponseBytes = 1 << 20 // 1 MiB
)

var (
	// ErrUnauthenticated indicates the Newgrounds session is missing, invalid,
	// expired, or requires a signed-in user.
	ErrUnauthenticated = errors.New("ngio: unauthenticated session")
	// ErrUnavailable indicates the Newgrounds.io gateway could not be reached or
	// returned a server/protocol error.
	ErrUnavailable = errors.New("ngio: service unavailable")
)

// Config configures a Newgrounds.io v3 gateway Client.
type Config struct {
	// AppID is the Newgrounds.io application identifier (for example "12345:AbCdEfGh").
	AppID string
	// SessionID is the player's Newgrounds session token. On js/wasm, an empty
	// SessionID is populated from the page's ngio_session_id query parameter when present.
	SessionID string
	// EncryptionKey is the optional base64-encoded 16-byte AES-128 key configured
	// in Newgrounds Project Settings for encrypting call payloads.
	EncryptionKey string
	// Endpoint overrides DefaultEndpoint (useful in tests).
	Endpoint string
	// Debug enables Newgrounds.io debug mode on gateway calls.
	Debug bool
	// HTTPClient overrides the default HTTP client (useful in tests).
	HTTPClient *http.Client
}

// User is a signed-in Newgrounds player returned by App.checkSession or attached
// to a scoreboard entry.
type User struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// Score is one ranked row returned by ScoreBoard.getScores.
type Score struct {
	Value          int64  `json:"value"`
	FormattedValue string `json:"formatted_value"`
	User           User   `json:"user"`
}

// Client calls Newgrounds.io v3 components over HTTP (and browser fetch on js/wasm).
type Client struct {
	appID      string
	sessionID  string
	encKey     []byte
	endpoint   string
	debug      bool
	httpClient *http.Client
}

// NewClient validates cfg and returns a Newgrounds.io v3 gateway client.
func NewClient(cfg Config) (*Client, error) {
	appID := strings.TrimSpace(cfg.AppID)
	if appID == "" {
		return nil, errors.New("ngio: app ID is required")
	}
	var encKey []byte
	if k := strings.TrimSpace(cfg.EncryptionKey); k != "" {
		decoded, err := base64.StdEncoding.DecodeString(k)
		if err != nil {
			return nil, fmt.Errorf("ngio: invalid base64 encryption key: %w", err)
		}
		if len(decoded) != aes.BlockSize {
			return nil, fmt.Errorf("ngio: encryption key must decode to %d bytes (AES-128), got %d", aes.BlockSize, len(decoded))
		}
		encKey = decoded
	}
	endpoint := strings.TrimSpace(cfg.Endpoint)
	if endpoint == "" {
		endpoint = DefaultEndpoint
	} else if err := validateEndpoint(endpoint); err != nil {
		return nil, fmt.Errorf("ngio: invalid endpoint %q: %w", endpoint, err)
	}
	sessionID := strings.TrimSpace(cfg.SessionID)
	if sessionID == "" {
		sessionID = detectSessionID()
	}
	httpClient := cfg.HTTPClient
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultTimeout}
	}
	return &Client{
		appID:      appID,
		sessionID:  sessionID,
		encKey:     encKey,
		endpoint:   endpoint,
		debug:      cfg.Debug,
		httpClient: httpClient,
	}, nil
}

func validateEndpoint(raw string) error {
	if strings.IndexFunc(raw, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return errors.New("must not contain whitespace or control characters")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	switch strings.ToLower(u.Scheme) {
	case "https", "http":
	default:
		return errors.New("scheme must be https or http")
	}
	if u.Hostname() == "" {
		return errors.New("missing host")
	}
	return nil
}

// ParseID parses a positive decimal integer Newgrounds medal or scoreboard ID.
func ParseID(raw string) (int, error) {
	if raw == "" {
		return 0, errors.New("empty newgrounds ID")
	}
	for i := 0; i < len(raw); i++ {
		if raw[i] < '0' || raw[i] > '9' {
			return 0, fmt.Errorf("newgrounds ID %q must contain only ASCII digits", raw)
		}
	}
	if len(raw) > 1 && raw[0] == '0' {
		return 0, fmt.Errorf("newgrounds ID %q must not have leading zeros", raw)
	}
	v, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || v <= 0 || v > math.MaxInt32 {
		return 0, fmt.Errorf("newgrounds ID %q must be a positive 32-bit integer", raw)
	}
	return int(v), nil
}

// SessionID returns the configured or auto-detected session token.
func (c *Client) SessionID() string {
	if c == nil {
		return ""
	}
	return c.sessionID
}

// CheckSession calls App.checkSession and returns the authenticated Newgrounds user.
func (c *Client) CheckSession(ctx context.Context) (User, error) {
	if c.sessionID == "" {
		return User{}, ErrUnauthenticated
	}
	var data struct {
		Success bool      `json:"success"`
		Error   *apiError `json:"error"`
		Session *struct {
			ID      string `json:"id"`
			Expired bool   `json:"expired"`
			User    *User  `json:"user"`
		} `json:"session"`
	}
	if err := c.call(ctx, "App.checkSession", map[string]any{}, &data); err != nil {
		return User{}, err
	}
	if data.Error != nil {
		return User{}, data.Error.toErr()
	}
	if !data.Success || data.Session == nil || data.Session.Expired || data.Session.User == nil || data.Session.User.ID == 0 {
		return User{}, ErrUnauthenticated
	}
	return *data.Session.User, nil
}

// UnlockMedal calls Medal.unlock for medalID.
func (c *Client) UnlockMedal(ctx context.Context, medalID int) error {
	if medalID <= 0 {
		return fmt.Errorf("ngio: invalid medal ID %d", medalID)
	}
	var data struct {
		Success bool      `json:"success"`
		Error   *apiError `json:"error"`
	}
	if err := c.call(ctx, "Medal.unlock", map[string]any{"id": medalID}, &data); err != nil {
		return err
	}
	if data.Error != nil {
		return data.Error.toErr()
	}
	if !data.Success {
		return fmt.Errorf("%w: Medal.unlock failed", ErrUnavailable)
	}
	return nil
}

// PostScore calls ScoreBoard.postScore for boardID.
func (c *Client) PostScore(ctx context.Context, boardID int, value int64) error {
	if boardID <= 0 {
		return fmt.Errorf("ngio: invalid scoreboard ID %d", boardID)
	}
	var data struct {
		Success bool      `json:"success"`
		Error   *apiError `json:"error"`
	}
	if err := c.call(ctx, "ScoreBoard.postScore", map[string]any{
		"id":    boardID,
		"value": value,
	}, &data); err != nil {
		return err
	}
	if data.Error != nil {
		return data.Error.toErr()
	}
	if !data.Success {
		return fmt.Errorf("%w: ScoreBoard.postScore failed", ErrUnavailable)
	}
	return nil
}

// GetScores calls ScoreBoard.getScores for boardID. period is one of "A" (all
// time), "W" (week), "D" (day), "M" (month), or "Y" (year).
func (c *Client) GetScores(ctx context.Context, boardID int, period string, limit int, social bool) ([]Score, error) {
	if boardID <= 0 {
		return nil, fmt.Errorf("ngio: invalid scoreboard ID %d", boardID)
	}
	if period == "" {
		period = "A"
	}
	if limit <= 0 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}
	params := map[string]any{
		"id":     boardID,
		"period": period,
		"limit":  limit,
	}
	if social {
		params["social"] = true
	}
	var data struct {
		Success bool      `json:"success"`
		Error   *apiError `json:"error"`
		Scores  []Score   `json:"scores"`
	}
	if err := c.call(ctx, "ScoreBoard.getScores", params, &data); err != nil {
		return nil, err
	}
	if data.Error != nil {
		return nil, data.Error.toErr()
	}
	if !data.Success {
		return nil, fmt.Errorf("%w: ScoreBoard.getScores failed", ErrUnavailable)
	}
	return data.Scores, nil
}

type apiError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func (e *apiError) toErr() error {
	msg := e.Message
	if msg == "" {
		msg = fmt.Sprintf("error code %d", e.Code)
	}
	switch e.Code {
	case 104, 109, 110, 111:
		return fmt.Errorf("%w: %s (code %d)", ErrUnauthenticated, msg, e.Code)
	default:
		return fmt.Errorf("%w: %s (code %d)", ErrUnavailable, msg, e.Code)
	}
}

type gatewayRequest struct {
	AppID     string `json:"app_id"`
	SessionID string `json:"session_id,omitempty"`
	Debug     bool   `json:"debug,omitempty"`
	Call      any    `json:"call"`
}

type callObject struct {
	Component  string         `json:"component"`
	Parameters map[string]any `json:"parameters,omitempty"`
}

type secureCallObject struct {
	Secure string `json:"secure"`
}

type gatewayResponse struct {
	Success bool      `json:"success"`
	Error   *apiError `json:"error"`
	Result  *struct {
		Component string          `json:"component"`
		Data      json.RawMessage `json:"data"`
	} `json:"result"`
}

func (c *Client) call(ctx context.Context, component string, params map[string]any, out any) error {
	if ctx == nil {
		ctx = context.Background()
	}
	callVal := any(callObject{
		Component:  component,
		Parameters: params,
	})
	if len(c.encKey) > 0 {
		plain, err := json.Marshal(callVal)
		if err != nil {
			return fmt.Errorf("ngio: marshal %s: %w", component, err)
		}
		sec, err := encryptAES128CBC(c.encKey, plain)
		if err != nil {
			return fmt.Errorf("ngio: encrypt %s: %w", component, err)
		}
		callVal = secureCallObject{Secure: sec}
	}

	payload, err := json.Marshal(gatewayRequest{
		AppID:     c.appID,
		SessionID: c.sessionID,
		Debug:     c.debug,
		Call:      callVal,
	})
	if err != nil {
		return fmt.Errorf("ngio: marshal request: %w", err)
	}

	form := url.Values{"input": {string(payload)}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return fmt.Errorf("%w: build request: %w", ErrUnavailable, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return fmt.Errorf("%w: read response: %w", ErrUnavailable, err)
	}
	if len(body) > maxResponseBytes {
		return fmt.Errorf("%w: response exceeded %d bytes", ErrUnavailable, maxResponseBytes)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%w: HTTP %d", ErrUnavailable, resp.StatusCode)
	}

	var gw gatewayResponse
	if err := json.Unmarshal(body, &gw); err != nil {
		return fmt.Errorf("%w: decode response: %w", ErrUnavailable, err)
	}
	if gw.Error != nil {
		return gw.Error.toErr()
	}
	if !gw.Success || gw.Result == nil {
		return fmt.Errorf("%w: %s returned unsuccessful response", ErrUnavailable, component)
	}
	if out != nil && len(gw.Result.Data) > 0 {
		if err := json.Unmarshal(gw.Result.Data, out); err != nil {
			return fmt.Errorf("%w: decode %s data: %w", ErrUnavailable, component, err)
		}
	}
	return nil
}

func encryptAES128CBC(key, plaintext []byte) (string, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return "", err
	}
	iv := make([]byte, aes.BlockSize)
	if _, err := rand.Read(iv); err != nil {
		return "", err
	}
	padLen := aes.BlockSize - (len(plaintext) % aes.BlockSize)
	padded := make([]byte, len(plaintext)+padLen)
	copy(padded, plaintext)
	for i := len(plaintext); i < len(padded); i++ {
		padded[i] = byte(padLen)
	}
	out := make([]byte, aes.BlockSize+len(padded))
	copy(out[:aes.BlockSize], iv)
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(out[aes.BlockSize:], padded)
	return base64.StdEncoding.EncodeToString(out), nil
}

func decryptAES128CBC(key []byte, encoded string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, err
	}
	if len(raw) < 2*aes.BlockSize || len(raw)%aes.BlockSize != 0 {
		return nil, errors.New("invalid ciphertext length")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	iv := raw[:aes.BlockSize]
	plain := make([]byte, len(raw)-aes.BlockSize)
	cipher.NewCBCDecrypter(block, iv).CryptBlocks(plain, raw[aes.BlockSize:])
	padLen := int(plain[len(plain)-1])
	if padLen == 0 || padLen > aes.BlockSize || padLen > len(plain) {
		return nil, errors.New("invalid PKCS#7 padding")
	}
	for _, b := range plain[len(plain)-padLen:] {
		if int(b) != padLen {
			return nil, errors.New("invalid PKCS#7 padding")
		}
	}
	return plain[:len(plain)-padLen], nil
}
