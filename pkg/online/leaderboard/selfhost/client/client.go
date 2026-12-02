// Package client provides a small player client for the self-hosted leaderboard HTTP API.
// It accepts a token source so callers can refresh an accounts service token for the
// leaderboard audience when a request needs one. The package has a browser transport
// on js/wasm and therefore does not import net/http in web builds.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strconv"
	"strings"
	"time"
)

var (
	ErrInvalidToken    = errors.New("leaderboard client: invalid token")
	ErrUnknownBoard    = errors.New("leaderboard client: unknown board")
	ErrUnknownPeriod   = errors.New("leaderboard client: unknown period")
	ErrNotRanked       = errors.New("leaderboard client: not ranked")
	ErrBadRequest      = errors.New("leaderboard client: bad request")
	ErrRequestTooLarge = errors.New("leaderboard client: request too large")
	ErrForbidden       = errors.New("leaderboard client: forbidden")
	ErrUnavailable     = errors.New("leaderboard client: unavailable")
	ErrInternal        = errors.New("leaderboard client: internal error")
)

type Options struct {
	URL   string
	Token func(context.Context) (string, error)
}

type Client struct {
	base  *url.URL
	token func(context.Context) (string, error)
}

func New(opts Options) (*Client, error) {
	if opts.Token == nil {
		return nil, errors.New("leaderboard client: Token is required")
	}
	u, err := url.Parse(opts.URL)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("leaderboard client: URL %q is not a base URL", opts.URL)
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && isLoopback(u.Hostname())) {
		return nil, fmt.Errorf("leaderboard client: URL %q must use https", opts.URL)
	}
	u.Path, u.RawPath = strings.TrimSuffix(u.Path, "/"), strings.TrimSuffix(u.RawPath, "/")
	return &Client{base: u, token: opts.Token}, nil
}

func isLoopback(host string) bool { return host == "localhost" || host == "127.0.0.1" || host == "::1" }

type Period struct {
	ID    string `json:"id"`
	Start string `json:"start,omitempty"`
	End   string `json:"end,omitempty"`
}
type Entry struct {
	Rank     int             `json:"rank"`
	Account  string          `json:"account"`
	Score    int64           `json:"score"`
	Subscore int64           `json:"subscore,omitempty"`
	Metadata json.RawMessage `json:"metadata,omitempty"`
	Achieved time.Time       `json:"achieved"`
}
type Board struct {
	Name             string   `json:"name"`
	Order            string   `json:"order"`
	Operator         string   `json:"operator,omitempty"`
	MetadataMaxBytes int      `json:"metadataMaxBytes,omitempty"`
	Reset            string   `json:"reset"`
	Validation       string   `json:"validation,omitempty"`
	Current          Period   `json:"current"`
	Previous         []Period `json:"previous"`
}
type Submission struct {
	Score    int64           `json:"score"`
	Subscore int64           `json:"subscore,omitempty"`
	Metadata json.RawMessage `json:"metadata,omitempty"`
	Proof    string          `json:"proof,omitempty"`
}
type Result struct {
	Period   Period `json:"period"`
	Entry    Entry  `json:"entry"`
	Total    int    `json:"total"`
	Improved bool   `json:"improved"`
}
type Page struct {
	Board   string  `json:"board"`
	Period  Period  `json:"period"`
	Total   int     `json:"total"`
	Entries []Entry `json:"entries"`
}

func (c *Client) Boards(ctx context.Context) ([]Board, error) {
	var out struct {
		Boards []Board `json:"boards"`
	}
	if err := c.do(ctx, "GET", "/v1/boards", nil, &out); err != nil {
		return nil, err
	}
	if out.Boards == nil {
		out.Boards = []Board{}
	}
	return out.Boards, nil
}
func (c *Client) Submit(ctx context.Context, board string, in Submission) (Result, error) {
	var out Result
	err := c.do(ctx, "POST", "/v1/boards/"+url.PathEscape(board)+"/scores", in, &out)
	return out, err
}
func (c *Client) Top(ctx context.Context, board, period string, offset, limit int) (Page, error) {
	q := url.Values{}
	if period != "" {
		q.Set("period", period)
	}
	if offset != 0 {
		q.Set("offset", strconv.Itoa(offset))
	}
	if limit != 0 {
		q.Set("limit", strconv.Itoa(limit))
	}
	return c.page(ctx, "/v1/boards/"+url.PathEscape(board)+"/top", q)
}
func (c *Client) Around(ctx context.Context, board, period string, radius int) (Page, error) {
	q := url.Values{}
	if period != "" {
		q.Set("period", period)
	}
	if radius != 0 {
		q.Set("radius", strconv.Itoa(radius))
	}
	return c.page(ctx, "/v1/boards/"+url.PathEscape(board)+"/around", q)
}
func (c *Client) Friends(ctx context.Context, board, period string, accounts []string) (Page, error) {
	q := url.Values{}
	if period != "" {
		q.Set("period", period)
	}
	var out Page
	body := struct {
		Accounts []string `json:"accounts"`
	}{Accounts: accounts}
	err := c.doQuery(ctx, "POST", "/v1/boards/"+url.PathEscape(board)+"/friends", q, body, &out)
	return out, err
}
func (c *Client) page(ctx context.Context, path string, q url.Values) (Page, error) {
	var out Page
	err := c.doQuery(ctx, "GET", path, q, nil, &out)
	return out, err
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	return c.doQuery(ctx, method, path, nil, body, out)
}
func (c *Client) doQuery(ctx context.Context, method, path string, q url.Values, body, out any) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	token, err := c.token(ctx)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		return fmt.Errorf("%w: token: %v", ErrUnavailable, err)
	}
	if token == "" {
		return fmt.Errorf("%w: empty token", ErrUnavailable)
	}
	var raw []byte
	if body != nil {
		raw, err = json.Marshal(body)
		if err != nil {
			return err
		}
	}
	endpoint := *c.base
	endpoint.Path = strings.TrimSuffix(endpoint.Path, "/") + path
	endpoint.RawQuery = q.Encode()
	status, response, err := request(ctx, method, endpoint.String(), token, raw)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		return fmt.Errorf("%w: %v", ErrUnavailable, err)
	}
	if status < 200 || status >= 300 {
		return responseError(status, response)
	}
	if out == nil || len(response) == 0 {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(response))
	if err := dec.Decode(out); err != nil {
		return fmt.Errorf("%w: invalid response: %v", ErrUnavailable, err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return fmt.Errorf("%w: trailing response data", ErrUnavailable)
	}
	return nil
}

// ClientOptions is kept as an explicit name for callers that prefer option structs in APIs.
type ClientOptions = Options

// ListBoards is an alias for Boards.
func (c *Client) ListBoards(ctx context.Context) ([]Board, error) { return c.Boards(ctx) }

// SubmitScore submits a score to board.
func (c *Client) SubmitScore(ctx context.Context, board string, in Submission) (Result, error) {
	return c.Submit(ctx, board, in)
}

// GetTop returns a page of the highest-ranked entries.
func (c *Client) GetTop(ctx context.Context, board, period string, offset, limit int) (Page, error) {
	return c.Top(ctx, board, period, offset, limit)
}

// GetAround returns a page around the authenticated account.
func (c *Client) GetAround(ctx context.Context, board, period string, radius int) (Page, error) {
	return c.Around(ctx, board, period, radius)
}

// GetFriends returns a page containing the requested accounts.
func (c *Client) GetFriends(ctx context.Context, board, period string, accounts []string) (Page, error) {
	return c.Friends(ctx, board, period, accounts)
}

type errorBody struct {
	Error string `json:"error"`
}

func responseError(status int, body []byte) error {
	var e errorBody
	_ = json.Unmarshal(body, &e)
	var sentinel error
	switch e.Error {
	case "invalid_token":
		sentinel = ErrInvalidToken
	case "unknown_board":
		sentinel = ErrUnknownBoard
	case "unknown_period":
		sentinel = ErrUnknownPeriod
	case "not_ranked":
		sentinel = ErrNotRanked
	case "bad_request", "invalid_account", "score_out_of_range", "invalid_metadata":
		sentinel = ErrBadRequest
	case "request_too_large":
		sentinel = ErrRequestTooLarge
	case "proof_required", "invalid_proof", "proof_expired":
		sentinel = ErrForbidden
	case "unavailable":
		sentinel = ErrUnavailable
	default:
		if status >= 500 {
			sentinel = ErrInternal
		} else {
			sentinel = ErrBadRequest
		}
	}
	return fmt.Errorf("%w: %s", sentinel, e.Error)
}
