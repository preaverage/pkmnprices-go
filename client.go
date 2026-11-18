// Package pkmnprices is a client for the Pkmn Prices API: Pokemon TCG market
// prices from TCGplayer and Cardmarket, sold eBay comps, live marketplace
// listings and graded populations.
//
// Create a [Client] with an API key from https://pkmnprices.com/dashboard and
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
const Version = "0.1.0"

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

	apiKey     string
	httpClient *http.Client
	maxRetries int
	timeout    time.Duration
}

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

// Ptr returns a pointer to value. Use it for the optional parameters that are
// pointers because their zero value is meaningful:
//
//	&pkmnprices.CardmarketListingsParams{Graded: pkmnprices.Ptr(false)}
func Ptr[T any](value T) *T {
	return &value
}
