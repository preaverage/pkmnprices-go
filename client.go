// Package pkmnprices is a client for the Pkmn Prices API: Pokemon TCG market
// prices from TCGplayer and Cardmarket, sold eBay comps, live marketplace
// listings and graded populations.
//
// Create a [Client] with an API key from https://www.pkmnprices.com/dashboard and
// call the endpoints through its Sets, Cards and Sealed services:
//
//	client := pkmnprices.NewClient("pk_your_key_here")
//
//	page, err := client.Cards.List(ctx, &pkmnprices.CardListParams{Name: "charizard"})
//
// Request parameters are plain structs whose zero values are left off the
// request. A parameter where zero or false means something is a pointer, set
// with [Ptr]. Responses follow the same rule in reverse: a nullable string
// decodes to "", and a nullable number or boolean is a pointer, so nil can be
// told apart from zero.
package pkmnprices

import (
	"context"
	"net/http"
	"time"
)

// Version is the version of this module, sent in the User-Agent header.
const Version = "0.5.0"

const (
	// Request paths carry their own /v1 prefix and /health has none, so this
	// is the origin only.
	baseURL = "https://api.pkmnprices.com"

	defaultMaxRetries = 2
	defaultTimeout    = 30 * time.Second
)

// Client calls the Pkmn Prices API. It is safe for concurrent use.
type Client struct {
	Sets   *SetsService
	Cards  *CardsService
	Sealed *SealedService

	apiKey        string
	httpClient    *http.Client
	maxRetries    int
	timeout       time.Duration
	creditsSource CreditsSource
}

// CreditsSource says where a request's credits may come from.
type CreditsSource string

const (
	// CreditsAllowance keeps requests off the prepaid balance. A request the
	// daily allowance cannot cover fails with [ErrCreditLimit] and nothing is
	// charged.
	CreditsAllowance CreditsSource = "allowance"
	// CreditsAny is the API's default: the allowance first, then the balance.
	CreditsAny CreditsSource = "any"
)

// Option configures a [Client].
type Option func(*Client)

// WithHTTPClient sets the HTTP client requests are sent with. Leave its
// Timeout at zero: it would also cut off the catalog export, which streams for
// longer than any one request should wait. Use [WithTimeout] instead.
func WithHTTPClient(httpClient *http.Client) Option {
	return func(c *Client) {
		c.httpClient = httpClient
	}
}

// WithMaxRetries sets how many times a request is retried after a per-minute
// rate limit, a 5xx response or a network error. The default is 2.
func WithMaxRetries(maxRetries int) Option {
	return func(c *Client) {
		c.maxRetries = max(maxRetries, 0)
	}
}

// WithTimeout sets how long one attempt may take, from sending the request to
// reading the whole response. The default is 30 seconds. The catalog export is
// bounded by its context alone.
func WithTimeout(timeout time.Duration) Option {
	return func(c *Client) {
		c.timeout = timeout
	}
}

// WithCreditsSource sends x-credits-source on every request that carries the
// API key. With [CreditsAllowance], a job that stops on [ErrCreditLimit] never
// spends prepaid credits. Without this option the header is not sent.
func WithCreditsSource(source CreditsSource) Option {
	return func(c *Client) {
		c.creditsSource = source
	}
}

// NewClient returns a client that authenticates with apiKey. The key may be
// empty for a client that only calls [Client.Health].
func NewClient(apiKey string, options ...Option) *Client {
	client := &Client{
		apiKey:     apiKey,
		httpClient: &http.Client{},
		maxRetries: defaultMaxRetries,
		timeout:    defaultTimeout,
	}

	for _, option := range options {
		option(client)
	}

	client.Sets = &SetsService{client: client}
	client.Cards = &CardsService{
		client:   client,
		Listings: &CardListingsService{client: client},
	}
	client.Sealed = &SealedService{
		client:   client,
		Listings: &SealedListingsService{client: client},
	}

	return client
}

// Health reports whether the API and its database are up. It needs no API key.
type Health struct {
	// Status is "healthy", "degraded" or "unreachable".
	Status   string `json:"status"`
	Database string `json:"database"`
	// Timestamp is the server time this check ran, which tells a live
	// response from a cached one.
	Timestamp string `json:"timestamp"`
	// Version is the deployed API version.
	Version string `json:"version"`
}

// Health checks the API. An unhealthy API answers 503, which is returned as an
// [*Error] after the retries are spent.
func (c *Client) Health(ctx context.Context) (*Health, error) {
	return getJSON[Health](ctx, c, request{path: "/health", public: true})
}

// Quota is what is left of the account's credits. The figures are for the
// whole account: all keys share one allowance and one balance.
type Quota struct {
	Plan string `json:"plan"`
	// CreditsLimit is the daily allowance.
	CreditsLimit int `json:"credits_limit"`
	// CreditsUsed is everything spent today across all keys, prepaid credits
	// included.
	CreditsUsed int `json:"credits_used"`
	// CreditsRemaining is what is left of today's allowance.
	CreditsRemaining int `json:"credits_remaining"`
	// CreditsBalance is the prepaid balance, 0 when the account holds none.
	CreditsBalance int `json:"credits_balance"`
	// CreditsReset is the seconds until the allowance refills at 00:00 UTC.
	CreditsReset int `json:"credits_reset"`
	// ResetsAt is when the allowance refills, RFC 3339 in UTC.
	ResetsAt string `json:"resets_at"`
	// RateLimit holds the response's credit and rate headers.
	RateLimit RateLimit `json:"-"`
}

// Quota reads what is left of the account's credits. It costs no credits and
// still answers once the allowance is spent, so a scheduled job can check
// before it starts. It counts toward the per-minute rate limit.
func (c *Client) Quota(ctx context.Context) (*Quota, error) {
	quota, header, err := getJSONWithHeader[Quota](ctx, c, request{path: "/v1/quota"})
	if err != nil {
		return nil, err
	}

	quota.RateLimit = readRateLimit(header)
	return quota, nil
}

// Ptr returns a pointer to value. Use it for the optional parameters that are
// pointers because their zero value is meaningful:
//
//	&pkmnprices.CardmarketListingsParams{Graded: pkmnprices.Ptr(false)}
func Ptr[T any](value T) *T {
	return &value
}
