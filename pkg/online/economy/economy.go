package economy

import (
	"errors"
	"math"
	"sync"
)

var (
	// ErrInsufficient is returned by Spend, Exchange, CatalogExchange and AdminDebit when a currency balance or item quantity would go below zero.
	ErrInsufficient = errors.New("economy: insufficient balance")
	// ErrCapExceeded is returned by Grant, Exchange, CatalogExchange, CreditPurchase and AdminGrant when a balance or item count would go over its cap or past the largest int64.
	ErrCapExceeded = errors.New("economy: balance cap exceeded")
	// ErrUnknownCurrency is returned for a currency the Config does not declare.
	ErrUnknownCurrency = errors.New("economy: unknown currency")
	// ErrUnknownItem is returned for an item kind the Config does not declare.
	ErrUnknownItem = errors.New("economy: unknown item")
	// ErrUnknownExchange is returned for a catalog exchange ID the Config does not declare.
	ErrUnknownExchange = errors.New("economy: unknown exchange")
	// ErrUnknownProduct is returned for a store product ID the Config does not declare.
	ErrUnknownProduct = errors.New("economy: unknown product")
	// ErrDuplicateKey is returned when an idempotency key already used for one change arrives with a different operation, currency, item, exchange or amount.
	ErrDuplicateKey = errors.New("economy: idempotency key already used")
	// ErrInvalidAmount is returned for an amount that is zero or negative, or an empty or invalid idempotency key.
	ErrInvalidAmount = errors.New("economy: invalid amount or idempotency key")
	// ErrInvalidAccount is returned when an account ID is empty, too long, not UTF-8 or holds a control character.
	ErrInvalidAccount = errors.New("economy: invalid account ID")
	// ErrInvalidReason is returned when a reason is too long, not UTF-8 or holds a control character (or is missing on an operator mutation).
	ErrInvalidReason = errors.New("economy: invalid reason")
	// ErrInvalidQuery is returned for an invalid pagination cursor or limit.
	ErrInvalidQuery = errors.New("economy: invalid query")
	// ErrPurchaseClaimed is returned when a store transaction ID was already credited to another account.
	ErrPurchaseClaimed = errors.New("economy: purchase already claimed by another account")
	// ErrPurchaseRevoked is returned when crediting a purchase whose transaction is already revoked or refunded.
	ErrPurchaseRevoked = errors.New("economy: purchase has been revoked")
	// ErrInvalidPurchase is returned when a store transaction payload is missing, malformed or fails verification.
	ErrInvalidPurchase = errors.New("economy: invalid purchase transaction")
	// ErrStoreNotConfigured is returned when purchase verification or App Store notifications are called without Options.AppStore.
	ErrStoreNotConfigured = errors.New("economy: store verification is not configured")
	// ErrUnavailable is returned when the backing store cannot complete the operation or optimistic retries are exhausted.
	ErrUnavailable = errors.New("economy: store unavailable")
)

// Currency declares one currency of the economy by ID, with the most a wallet may hold of it (0 for no cap).
type Currency struct {
	ID  string `yaml:"id"`
	Cap int64  `yaml:"cap,omitempty"`
}

// Item declares one stackable item kind of the economy by ID, with the most an account may hold of it (0 for no cap).
type Item struct {
	ID  string `yaml:"id"`
	Cap int64  `yaml:"cap,omitempty"`
}

// Amount names a positive quantity of one currency or item in a catalog exchange, product or bundle grant.
type Amount struct {
	ID     string `yaml:"id" json:"id"`
	Amount int64  `yaml:"amount" json:"amount"`
}

// CatalogExchange declares one player-callable atomic exchange: spending declared currencies and/or items to receive declared currencies and/or items.
type CatalogExchange struct {
	ID              string   `yaml:"id"`
	SpendCurrencies []Amount `yaml:"spendCurrencies,omitempty"`
	SpendItems      []Amount `yaml:"spendItems,omitempty"`
	GrantCurrencies []Amount `yaml:"grantCurrencies,omitempty"`
	GrantItems      []Amount `yaml:"grantItems,omitempty"`
}

// Product declares the currencies and/or items granted for one unit of an in-app store product ID.
type Product struct {
	ID         string   `yaml:"id"`
	Currencies []Amount `yaml:"currencies,omitempty"`
	Items      []Amount `yaml:"items,omitempty"`
}

// Wallet holds one account's balances in the currencies of a Config. Every change carries an idempotency key, so a retried request applies once. It is safe for concurrent use.
type Wallet struct {
	mu       sync.Mutex
	caps     map[string]int64
	balances map[string]int64
	keys     map[string]change
}

// change is the request and outcome recorded under an idempotency key, so a replay can be told apart from a different request reusing the key.
type change struct {
	op                 string
	from, to           string
	amount, receive    int64
	result, exchangeTo Result
}

// Result is the outcome of one wallet change: the currency, the signed amount applied and the balance after it.
type Result struct {
	Currency string
	Amount   int64
	Balance  int64
}

// NewWallet validates c and returns an empty wallet for its currencies.
func NewWallet(c Config) (*Wallet, error) {
	if err := c.Validate(); err != nil {
		return nil, err
	}
	w := &Wallet{caps: map[string]int64{}, balances: map[string]int64{}, keys: map[string]change{}}
	for _, cur := range c.Currencies {
		w.caps[cur.ID] = cur.Cap
	}
	return w, nil
}

// Balance returns the wallet's balance of currency, or ErrUnknownCurrency.
func (w *Wallet) Balance(currency string) (int64, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, ok := w.caps[currency]; !ok {
		return 0, ErrUnknownCurrency
	}
	return w.balances[currency], nil
}

// Grant adds amount of currency under the idempotency key: a key used before for the same grant returns that change's result and changes nothing, and a key used for any other change is ErrDuplicateKey. A balance over the currency's cap is ErrCapExceeded, and an amount that is not positive is ErrInvalidAmount.
func (w *Wallet) Grant(currency string, amount int64, key string) (Result, error) {
	return w.apply("grant", currency, amount, key)
}

// Spend removes amount of currency under the idempotency key, as Grant does; a balance that would go negative is ErrInsufficient.
func (w *Wallet) Spend(currency string, amount int64, key string) (Result, error) {
	return w.apply("spend", currency, amount, key)
}

func (w *Wallet) apply(op, currency string, amount int64, key string) (Result, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if _, ok := w.caps[currency]; !ok {
		return Result{}, ErrUnknownCurrency
	}
	if amount <= 0 || key == "" {
		return Result{}, ErrInvalidAmount
	}
	req := change{op: op, from: currency, amount: amount}
	if prior, ok := w.keys[key]; ok {
		if prior.op != req.op || prior.from != req.from || prior.amount != req.amount {
			return Result{}, ErrDuplicateKey
		}
		return prior.result, nil
	}
	old := w.balances[currency]
	var next int64
	if op == "spend" {
		if old < amount {
			return Result{}, ErrInsufficient
		}
		next = old - amount
	} else {
		if amount > math.MaxInt64-old || (w.caps[currency] > 0 && old+amount > w.caps[currency]) {
			return Result{}, ErrCapExceeded
		}
		next = old + amount
	}
	r := Result{Currency: currency, Amount: next - old, Balance: next}
	w.balances[currency] = next
	req.result = r
	w.keys[key] = req
	return r, nil
}

// Exchange spends amount of from and grants receive of to as one change under the idempotency key, returning both results. A key used before for the same exchange returns that exchange's results and changes nothing, and a key used for any other change is ErrDuplicateKey.
func (w *Wallet) Exchange(from, to string, amount, receive int64, key string) (Result, Result, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if amount <= 0 || receive <= 0 || key == "" || from == to {
		return Result{}, Result{}, errors.New("economy: invalid exchange")
	}
	if _, ok := w.caps[from]; !ok {
		return Result{}, Result{}, ErrUnknownCurrency
	}
	if _, ok := w.caps[to]; !ok {
		return Result{}, Result{}, ErrUnknownCurrency
	}
	req := change{op: "exchange", from: from, to: to, amount: amount, receive: receive}
	if prior, ok := w.keys[key]; ok {
		if prior.op != req.op || prior.from != from || prior.to != to || prior.amount != amount || prior.receive != receive {
			return Result{}, Result{}, ErrDuplicateKey
		}
		return prior.result, prior.exchangeTo, nil
	}
	if w.balances[from] < amount {
		return Result{}, Result{}, ErrInsufficient
	}
	old := w.balances[to]
	if receive > math.MaxInt64-old || (w.caps[to] > 0 && old+receive > w.caps[to]) {
		return Result{}, Result{}, ErrCapExceeded
	}
	sp := Result{Currency: from, Amount: -amount, Balance: w.balances[from] - amount}
	gr := Result{Currency: to, Amount: receive, Balance: old + receive}
	w.balances[from] = sp.Balance
	w.balances[to] = gr.Balance
	req.result, req.exchangeTo = sp, gr
	w.keys[key] = req
	return sp, gr, nil
}
