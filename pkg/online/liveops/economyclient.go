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
	"strconv"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo/core"
)

// maxEconomyResponseBytes bounds JSON responses EconomyClient reads from the economy service.
const maxEconomyResponseBytes = 4 << 20

// purchaseVerifyTimeout bounds a single VerifyPurchase HTTP call made from Purchases.
const purchaseVerifyTimeout = 30 * time.Second

var (
	// ErrEconomyInsufficient reports that a balance or item count was too low for an exchange.
	ErrEconomyInsufficient = errors.New("liveops: economy insufficient balance")
	// ErrEconomyCapExceeded reports that an exchange or purchase would exceed a currency or item cap.
	ErrEconomyCapExceeded = errors.New("liveops: economy balance cap exceeded")
	// ErrEconomyDuplicateKey reports that an idempotency key was already used for a different change.
	ErrEconomyDuplicateKey = errors.New("liveops: economy idempotency key already used")
	// ErrEconomyNotFound reports an unknown exchange, product, currency or item ID.
	ErrEconomyNotFound = errors.New("liveops: economy resource not found")
	// ErrEconomyPurchaseClaimed reports that a store transaction ID was already credited to another account.
	ErrEconomyPurchaseClaimed = errors.New("liveops: economy purchase already claimed")
	// ErrEconomyPurchaseRevoked reports that a store transaction has been refunded or revoked.
	ErrEconomyPurchaseRevoked = errors.New("liveops: economy purchase revoked")
	// ErrEconomyInvalidPurchase reports that the store transaction payload was malformed or failed verification.
	ErrEconomyInvalidPurchase = errors.New("liveops: economy invalid purchase")
	// ErrEconomyUnavailable reports a network, token, authentication or server failure.
	ErrEconomyUnavailable = errors.New("liveops: economy service unavailable")
)

// EconomyClientOptions configures NewEconomyClient.
type EconomyClientOptions struct {
	// URL is the base URL of the self-hosted economy service (package economy), such as "https://economy.example.com". Must use https, except on a loopback host during development. Required.
	URL string
	// Token returns a current bearer token from the account service for the economy audience ("economy" by default: POST /v1/refresh {"session", "audience": "economy"}). Required.
	Token func(ctx context.Context) (string, error)
	// HTTPClient sends requests; http.DefaultClient when nil. The client uses a copy that does not follow redirects.
	HTTPClient *http.Client
}

// EconomyBalanceDelta is one currency change in an EconomyEntry or EconomyPurchase.
type EconomyBalanceDelta struct {
	Currency string `json:"currency"`
	Amount   int64  `json:"amount"`
	Balance  int64  `json:"balance"`
}

// EconomyItemDelta is one item quantity change in an EconomyEntry or EconomyPurchase.
type EconomyItemDelta struct {
	Item     string `json:"item"`
	Amount   int64  `json:"amount"`
	Quantity int64  `json:"quantity"`
}

// EconomyWallet is the player's server-owned balances and inventory.
type EconomyWallet struct {
	Account   string           `json:"account"`
	Balances  map[string]int64 `json:"balances"`
	Inventory map[string]int64 `json:"inventory"`
	Sequence  int64            `json:"sequence"`
}

// EconomyEntry is one entry from the player's append-only server transaction history.
type EconomyEntry struct {
	Seq        int64                 `json:"seq"`
	Kind       string                `json:"kind"`
	Key        string                `json:"key"`
	CatalogID  string                `json:"catalogId,omitempty"`
	ProductID  string                `json:"productId,omitempty"`
	Reason     string                `json:"reason,omitempty"`
	Actor      string                `json:"actor,omitempty"`
	Currencies []EconomyBalanceDelta `json:"currencies,omitempty"`
	Items      []EconomyItemDelta    `json:"items,omitempty"`
	Created    time.Time             `json:"created"`
}

// EconomyHistory is one page of the player's transaction history, newest first.
type EconomyHistory struct {
	Entries    []EconomyEntry `json:"entries"`
	NextCursor int64          `json:"nextCursor,omitempty"`
}

// EconomyPurchase is the server's confirmation of a verified in-app purchase credit.
type EconomyPurchase struct {
	TransactionID string                `json:"transactionId"`
	ProductID     string                `json:"productId,omitempty"`
	Account       string                `json:"account,omitempty"`
	Status        string                `json:"status"`
	Quantity      int                   `json:"quantity,omitempty"`
	Currencies    []EconomyBalanceDelta `json:"currencies,omitempty"`
	Items         []EconomyItemDelta    `json:"items,omitempty"`
	Entry         *EconomyEntry         `json:"entry,omitempty"`
}

// EconomyClient talks to the self-hosted economy service (pkg/online/economy) over HTTPS as the signed-in player.
// It imports no server packages, works on every target including the web, and is safe for concurrent use.
type EconomyClient struct {
	base  *url.URL
	token func(context.Context) (string, error)
	http  *http.Client
}

// NewEconomyClient returns a client for opts, or an error when URL or Token is missing or invalid.
func NewEconomyClient(opts EconomyClientOptions) (*EconomyClient, error) {
	if opts.Token == nil {
		return nil, errors.New("liveops: economy client needs a Token source")
	}
	u, err := url.Parse(opts.URL)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("liveops: economy client URL %q is not a base URL such as https://economy.example.com", opts.URL)
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && isLoopback(u.Hostname())) {
		return nil, fmt.Errorf("liveops: economy client URL %q must use https", opts.URL)
	}
	u.Path, u.RawPath = strings.TrimSuffix(u.Path, "/"), strings.TrimSuffix(u.RawPath, "/")
	hc := http.DefaultClient
	if opts.HTTPClient != nil {
		hc = opts.HTTPClient
	}
	noRedirect := *hc
	noRedirect.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &EconomyClient{base: u, token: opts.Token, http: &noRedirect}, nil
}

// Wallet reads the signed-in player's server-owned balances and inventory.
func (c *EconomyClient) Wallet(ctx context.Context) (EconomyWallet, error) {
	var out EconomyWallet
	if err := c.doJSON(ctx, "wallet", http.MethodGet, "/v1/wallet", nil, &out); err != nil {
		return EconomyWallet{}, err
	}
	if out.Balances == nil {
		out.Balances = map[string]int64{}
	}
	if out.Inventory == nil {
		out.Inventory = map[string]int64{}
	}
	return out, nil
}

// Exchange runs a catalog-defined exchange declared in economy.yaml under idempotency key.
func (c *EconomyClient) Exchange(ctx context.Context, exchangeID, key string) (EconomyEntry, error) {
	if exchangeID == "" || key == "" {
		return EconomyEntry{}, fmt.Errorf("liveops: exchange: %w", ErrEconomyInvalidPurchase)
	}
	var out EconomyEntry
	path := "/v1/exchanges/" + url.PathEscape(exchangeID)
	if err := c.doJSON(ctx, "exchange "+exchangeID, http.MethodPost, path, map[string]string{"key": key}, &out); err != nil {
		return EconomyEntry{}, err
	}
	return out, nil
}

// History reads one page of the signed-in player's append-only transaction history, newest first.
// Pass limit 0 for the server default and beforeSeq 0 for the newest page.
func (c *EconomyClient) History(ctx context.Context, limit int, beforeSeq int64) (EconomyHistory, error) {
	q := url.Values{}
	if limit > 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	if beforeSeq > 0 {
		q.Set("before", strconv.FormatInt(beforeSeq, 10))
	}
	path := "/v1/history"
	if enc := q.Encode(); enc != "" {
		path += "?" + enc
	}
	var out EconomyHistory
	if err := c.doJSON(ctx, "history", http.MethodGet, path, nil, &out); err != nil {
		return EconomyHistory{}, err
	}
	if out.Entries == nil {
		out.Entries = []EconomyEntry{}
	}
	return out, nil
}

// VerifyPurchase submits a StoreKit 2 signed transaction JWS to POST /v1/purchases/verify so the economy service verifies it and credits the product's contents to the player's server wallet idempotently.
func (c *EconomyClient) VerifyPurchase(ctx context.Context, signedTransaction string) (EconomyPurchase, error) {
	if signedTransaction == "" {
		return EconomyPurchase{}, ErrEconomyInvalidPurchase
	}
	var out EconomyPurchase
	if err := c.doJSON(ctx, "verify purchase", http.MethodPost, "/v1/purchases/verify", map[string]string{"signedTransaction": signedTransaction}, &out); err != nil {
		return EconomyPurchase{}, err
	}
	return out, nil
}

// PurchaseVerifier returns a PurchasesOptions.Verify callback that verifies and credits consumable transactions on the economy service via VerifyPurchase, while accepting device-verified non-consumables and subscriptions.
func (c *EconomyClient) PurchaseVerifier() func(tr core.Transaction, done func(error)) {
	return func(tr core.Transaction, done func(error)) {
		if tr.ProductType != core.ProductConsumable {
			if !tr.Verified {
				done(errors.New("liveops: the device could not verify transaction " + tr.ID))
				return
			}
			done(nil)
			return
		}
		if !tr.RevocationDate.IsZero() {
			// Refunds and revocations are applied server-side via the App Store Server Notifications webhook.
			done(nil)
			return
		}
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), purchaseVerifyTimeout)
			defer cancel()
			_, err := c.VerifyPurchase(ctx, tr.Signed)
			done(err)
		}()
	}
}

func (c *EconomyClient) doJSON(ctx context.Context, op, method, path string, reqBody, respOut any) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	tok, err := c.token(ctx)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		return fmt.Errorf("liveops: economy %s: %w: token: %v", op, ErrEconomyUnavailable, err)
	}
	if tok == "" {
		return fmt.Errorf("liveops: economy %s: %w: empty token", op, ErrEconomyUnavailable)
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
		return fmt.Errorf("liveops: economy %s: %w: %v", op, ErrEconomyUnavailable, err)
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
		return fmt.Errorf("liveops: economy %s: %w: %v", op, ErrEconomyUnavailable, err)
	}
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxEconomyResponseBytes+1))
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		return fmt.Errorf("liveops: economy %s: %w: %v", op, ErrEconomyUnavailable, err)
	}
	if len(data) > maxEconomyResponseBytes {
		return fmt.Errorf("liveops: economy %s: %w: response too large", op, ErrEconomyUnavailable)
	}
	if resp.StatusCode == http.StatusOK {
		if err := json.Unmarshal(data, respOut); err != nil {
			return fmt.Errorf("liveops: economy %s: %w: decode: %v", op, ErrEconomyUnavailable, err)
		}
		return nil
	}
	return mapEconomyError(op, resp.StatusCode, data)
}

func mapEconomyError(op string, status int, data []byte) error {
	var body struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(data, &body)
	switch body.Error {
	case "insufficient_balance":
		return fmt.Errorf("liveops: economy %s: %w", op, ErrEconomyInsufficient)
	case "cap_exceeded":
		return fmt.Errorf("liveops: economy %s: %w", op, ErrEconomyCapExceeded)
	case "duplicate_key":
		return fmt.Errorf("liveops: economy %s: %w", op, ErrEconomyDuplicateKey)
	case "unknown_currency", "unknown_item", "unknown_exchange", "unknown_product":
		return fmt.Errorf("liveops: economy %s: %w (%s)", op, ErrEconomyNotFound, body.Error)
	case "purchase_already_claimed":
		return fmt.Errorf("liveops: economy %s: %w", op, ErrEconomyPurchaseClaimed)
	case "purchase_revoked":
		return fmt.Errorf("liveops: economy %s: %w", op, ErrEconomyPurchaseRevoked)
	case "invalid_purchase", "bad_request":
		return fmt.Errorf("liveops: economy %s: %w (%s)", op, ErrEconomyInvalidPurchase, body.Error)
	default:
		if body.Error != "" {
			return fmt.Errorf("liveops: economy %s: %w (status %d %s)", op, ErrEconomyUnavailable, status, body.Error)
		}
		return fmt.Errorf("liveops: economy %s: %w (status %d)", op, ErrEconomyUnavailable, status)
	}
}
