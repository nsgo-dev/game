package liveops

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const maxInboxResponseBytes = 4 << 20

var (
	// ErrInboxNotFound reports that the requested inbox message does not exist for the signed-in player.
	ErrInboxNotFound = errors.New("liveops: inbox message not found")
	// ErrInboxExpired reports that the requested inbox message has expired.
	ErrInboxExpired = errors.New("liveops: inbox message expired")
	// ErrInboxUnavailable reports a network, token or server error while calling the inbox or code service.
	ErrInboxUnavailable = errors.New("liveops: inbox service unavailable")
	// ErrCodeUnknown reports that a gift or promo code is unknown or failed validation.
	ErrCodeUnknown = errors.New("liveops: unknown code")
	// ErrCodeUsed reports that a unique gift code has already been redeemed.
	ErrCodeUsed = errors.New("liveops: code already used")
	// ErrCodeExpired reports that a code campaign is outside its validity window.
	ErrCodeExpired = errors.New("liveops: code expired")
	// ErrCodeLimit reports that a code campaign's total or per-account redemption limit was reached.
	ErrCodeLimit = errors.New("liveops: code redemption limit reached")
	// ErrCodeDisabled reports that a code campaign has been disabled.
	ErrCodeDisabled = errors.New("liveops: code campaign disabled")
	// ErrCodeRateLimited reports that the player or IP exceeded the code redemption rate limit.
	ErrCodeRateLimited = errors.New("liveops: code redemption rate limited")
)

// InboxClientOptions configures NewInboxClient.
type InboxClientOptions struct {
	// URL is the base URL of the service serving /v1/inbox and /v1/codes/redeem, such as "https://economy.example.com". Must use https except on a loopback host during development. Required.
	URL string
	// Token returns a current bearer token for the economy audience. Required.
	Token func(ctx context.Context) (string, error)
	// HTTPClient sends requests; http.DefaultClient when nil. A copy that refuses redirects is used.
	HTTPClient *http.Client
}

// InboxAmount names a currency or item reward quantity inside an InboxAttachment.
type InboxAmount struct {
	ID     string `json:"id"`
	Amount int64  `json:"amount"`
}

// InboxAttachment is the economy reward bundle attached to an InboxMessage.
type InboxAttachment struct {
	Currencies []InboxAmount `json:"currencies,omitempty"`
	Items      []InboxAmount `json:"items,omitempty"`
}

// InboxMessage is one player inbox message returned by GET /v1/inbox.
type InboxMessage struct {
	ID         string           `json:"id"`
	Account    string           `json:"account,omitempty"`
	Segment    string           `json:"segment,omitempty"`
	Broadcast  bool             `json:"broadcast,omitempty"`
	TitleKey   string           `json:"titleKey,omitempty"`
	BodyKey    string           `json:"bodyKey,omitempty"`
	Title      string           `json:"title,omitempty"`
	Body       string           `json:"body,omitempty"`
	Attachment *InboxAttachment `json:"attachment,omitempty"`
	Created    time.Time        `json:"created"`
	Expires    *time.Time       `json:"expires,omitempty"`
	Read       bool             `json:"read"`
	ReadAt     *time.Time       `json:"readAt,omitempty"`
	Claimed    bool             `json:"claimed"`
	ClaimedAt  *time.Time       `json:"claimedAt,omitempty"`
}

// InboxClaimResult is the outcome of InboxClient.Claim.
type InboxClaimResult struct {
	Message InboxMessage  `json:"message"`
	Entry   *EconomyEntry `json:"entry,omitempty"`
	Already bool          `json:"already,omitempty"`
}

// CodeRedeemResult is the outcome of InboxClient.Redeem.
type CodeRedeemResult struct {
	CampaignID string       `json:"campaignId"`
	Code       string       `json:"code"`
	Entry      EconomyEntry `json:"entry"`
}

// InboxClient talks to the server's player inbox and redeemable code routes over HTTPS as the signed-in player.
// It imports no server packages, works on every target including the web, and is safe for concurrent use.
type InboxClient struct {
	base  *url.URL
	token func(context.Context) (string, error)
	http  *http.Client
}

// NewInboxClient returns a client for opts, or an error when URL or Token is missing or invalid.
func NewInboxClient(opts InboxClientOptions) (*InboxClient, error) {
	if opts.Token == nil {
		return nil, errors.New("liveops: inbox client needs a Token source")
	}
	u, err := url.Parse(opts.URL)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("liveops: inbox client URL %q is not a base URL such as https://economy.example.com", opts.URL)
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && isLoopback(u.Hostname())) {
		return nil, fmt.Errorf("liveops: inbox client URL %q must use https", opts.URL)
	}
	u.Path, u.RawPath = strings.TrimSuffix(u.Path, "/"), strings.TrimSuffix(u.RawPath, "/")
	hc := http.DefaultClient
	if opts.HTTPClient != nil {
		hc = opts.HTTPClient
	}
	noRedirect := *hc
	noRedirect.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &InboxClient{base: u, token: opts.Token, http: &noRedirect}, nil
}

// List returns the signed-in player's non-expired inbox messages, newest first.
func (c *InboxClient) List(ctx context.Context) ([]InboxMessage, error) {
	var resp struct {
		Messages []InboxMessage `json:"messages"`
	}
	if err := c.doJSON(ctx, "list", http.MethodGet, "/v1/inbox", nil, &resp); err != nil {
		return nil, err
	}
	if resp.Messages == nil {
		resp.Messages = []InboxMessage{}
	}
	return resp.Messages, nil
}

// MarkRead marks messageID as read for the signed-in player.
func (c *InboxClient) MarkRead(ctx context.Context, messageID string) (InboxMessage, error) {
	if messageID == "" {
		return InboxMessage{}, ErrInboxNotFound
	}
	var out InboxMessage
	if err := c.doJSON(ctx, "mark read", http.MethodPost, "/v1/inbox/"+url.PathEscape(messageID)+"/read", nil, &out); err != nil {
		return InboxMessage{}, err
	}
	return out, nil
}

// Claim atomically claims the economy attachments of messageID for the signed-in player.
func (c *InboxClient) Claim(ctx context.Context, messageID string) (InboxClaimResult, error) {
	if messageID == "" {
		return InboxClaimResult{}, ErrInboxNotFound
	}
	var out InboxClaimResult
	if err := c.doJSON(ctx, "claim", http.MethodPost, "/v1/inbox/"+url.PathEscape(messageID)+"/claim", nil, &out); err != nil {
		return InboxClaimResult{}, err
	}
	return out, nil
}

// Redeem submits a gift or promo code to POST /v1/codes/redeem and returns the granted economy ledger entry
// or a typed error (ErrCodeUnknown, ErrCodeUsed, ErrCodeExpired, ErrCodeLimit, ErrCodeDisabled, ErrCodeRateLimited).
func (c *InboxClient) Redeem(ctx context.Context, code string) (CodeRedeemResult, error) {
	if strings.TrimSpace(code) == "" {
		return CodeRedeemResult{}, ErrCodeUnknown
	}
	var out CodeRedeemResult
	if err := c.doJSON(ctx, "redeem", http.MethodPost, "/v1/codes/redeem", map[string]string{"code": code}, &out); err != nil {
		return CodeRedeemResult{}, err
	}
	return out, nil
}

func (c *InboxClient) doJSON(ctx context.Context, op, method, path string, reqBody, respOut any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	tok, err := c.token(ctx)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		return fmt.Errorf("liveops: inbox %s: %w: token: %v", op, ErrInboxUnavailable, err)
	}
	if tok == "" {
		return fmt.Errorf("liveops: inbox %s: %w: empty token", op, ErrInboxUnavailable)
	}
	var body io.Reader
	if reqBody != nil {
		raw, err := json.Marshal(reqBody)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base.String()+path, body)
	if err != nil {
		return fmt.Errorf("liveops: inbox %s: %w: %v", op, ErrInboxUnavailable, err)
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	if reqBody != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		return fmt.Errorf("liveops: inbox %s: %w: %v", op, ErrInboxUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxInboxResponseBytes+1))
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		return fmt.Errorf("liveops: inbox %s: %w: %v", op, ErrInboxUnavailable, err)
	}
	if len(data) > maxInboxResponseBytes {
		return fmt.Errorf("liveops: inbox %s: %w: response too large", op, ErrInboxUnavailable)
	}
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(data, respOut); err != nil {
			return fmt.Errorf("liveops: inbox %s: %w: decode: %v", op, ErrInboxUnavailable, err)
		}
		return nil
	}
	return mapInboxError(op, resp.StatusCode, data)
}

func mapInboxError(op string, status int, data []byte) error {
	var body struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(data, &body)
	switch body.Error {
	case "message_not_found":
		return fmt.Errorf("liveops: inbox %s: %w", op, ErrInboxNotFound)
	case "message_expired":
		return fmt.Errorf("liveops: inbox %s: %w", op, ErrInboxExpired)
	case "code_unknown":
		return fmt.Errorf("liveops: inbox %s: %w", op, ErrCodeUnknown)
	case "code_used":
		return fmt.Errorf("liveops: inbox %s: %w", op, ErrCodeUsed)
	case "code_expired":
		return fmt.Errorf("liveops: inbox %s: %w", op, ErrCodeExpired)
	case "code_limit":
		return fmt.Errorf("liveops: inbox %s: %w", op, ErrCodeLimit)
	case "code_disabled":
		return fmt.Errorf("liveops: inbox %s: %w", op, ErrCodeDisabled)
	case "rate_limited":
		return fmt.Errorf("liveops: inbox %s: %w", op, ErrCodeRateLimited)
	case "cap_exceeded":
		return fmt.Errorf("liveops: inbox %s: %w", op, ErrEconomyCapExceeded)
	default:
		if body.Error != "" {
			return fmt.Errorf("liveops: inbox %s: %w (status %d %s)", op, ErrInboxUnavailable, status, body.Error)
		}
		return fmt.Errorf("liveops: inbox %s: %w (status %d)", op, ErrInboxUnavailable, status)
	}
}
