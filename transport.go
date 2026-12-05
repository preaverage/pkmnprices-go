package pkmnprices

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const (
	baseBackoff = 500 * time.Millisecond
	maxBackoff  = 8 * time.Second
	// Doubling stops here, well past maxBackoff, so a large retry count
	// cannot overflow the shift.
	maxBackoffDoublings = 10

	// An error body is a few hundred bytes. The cap keeps a misbehaving
	// proxy from handing over an unbounded one.
	maxErrorBodyBytes = 64 * 1024

	acceptJSON = "application/json"
	acceptGzip = "application/gzip"
)

type request struct {
	path  string
	query query
	// public marks the one endpoint that needs no API key.
	public bool
	accept string
}

// getJSON sends a GET, retrying what can be retried, and decodes the body.
func getJSON[T any](ctx context.Context, c *Client, req request) (*T, error) {
	result, _, err := getJSONWithHeader[T](ctx, c, req)
	return result, err
}

// getJSONWithHeader is getJSON that also returns the response's headers.
func getJSONWithHeader[T any](ctx context.Context, c *Client, req request) (*T, http.Header, error) {
	req.accept = acceptJSON

	for attempt := 0; ; attempt++ {
		result, header, err := attemptJSON[T](ctx, c, req)
		if err == nil {
			return result, header, nil
		}

		if attempt >= c.maxRetries || !isRetryable(ctx, err) {
			return nil, nil, err
		}

		if err := sleep(ctx, backoff(attempt, err)); err != nil {
			return nil, nil, err
		}
	}
}

func attemptJSON[T any](ctx context.Context, c *Client, req request) (*T, http.Header, error) {
	// The timeout covers reading the body as well, so a connection that
	// stalls mid-response fails like one that never answers.
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	response, err := c.send(ctx, req)
	if err != nil {
		return nil, nil, err
	}
	defer response.Body.Close()

	var result T
	if err := json.NewDecoder(response.Body).Decode(&result); err != nil {
		return nil, nil, fmt.Errorf("pkmnprices: decode response from %s: %w", req.path, err)
	}

	return &result, response.Header, nil
}

// send makes one attempt and returns the response only when it is a 2xx. The
// caller closes its body.
func (c *Client) send(ctx context.Context, req request) (*http.Response, error) {
	if !req.public && c.apiKey == "" {
		return nil, ErrMissingAPIKey
	}

	target := baseURL + req.path
	if len(req.query) > 0 {
		target += "?" + url.Values(req.query).Encode()
	}

	httpRequest, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, fmt.Errorf("pkmnprices: build request to %s: %w", req.path, err)
	}

	httpRequest.Header.Set("Accept", req.accept)
	httpRequest.Header.Set("User-Agent", "pkmnprices-go/"+Version)
	if !req.public {
		httpRequest.Header.Set("x-api-key", c.apiKey)
		if c.creditsSource != "" {
			httpRequest.Header.Set("x-credits-source", string(c.creditsSource))
		}
	}

	response, err := c.httpClient.Do(httpRequest)
	if err != nil {
		return nil, fmt.Errorf("pkmnprices: request to %s: %w", req.path, err)
	}

	if response.StatusCode >= 200 && response.StatusCode < 300 {
		return response, nil
	}
	defer response.Body.Close()

	return nil, readError(response, req.path)
}

type errorBody struct {
	Error struct {
		Code       string    `json:"code"`
		Message    string    `json:"message"`
		DocsURL    string    `json:"docs_url"`
		LimitType  LimitType `json:"limit_type"`
		RetryAfter *int      `json:"retry_after"`
		ResetsAt   string    `json:"resets_at"`
		UpgradeURL string    `json:"upgrade_url"`
	} `json:"error"`
}

func readError(response *http.Response, path string) *Error {
	var body errorBody

	// An error from a proxy in front of the API may not be JSON at all, in
	// which case the fields stay empty and the status speaks for itself.
	raw, _ := io.ReadAll(io.LimitReader(response.Body, maxErrorBodyBytes))
	_ = json.Unmarshal(raw, &body)

	detail := body.Error
	apiError := &Error{
		Status:     response.StatusCode,
		Code:       detail.Code,
		Message:    detail.Message,
		DocsURL:    detail.DocsURL,
		LimitType:  detail.LimitType,
		RetryAfter: retryAfter(response.Header, detail.RetryAfter),
		ResetsAt:   detail.ResetsAt,
		UpgradeURL: detail.UpgradeURL,
		RateLimit:  readRateLimit(response.Header),
	}

	if apiError.Code == "" {
		apiError.Code = "unknown"
	}
	if apiError.Message == "" {
		apiError.Message = fmt.Sprintf("request to %s failed", path)
	}

	return apiError
}

// The header and the body's retry_after carry the same number. The body is the
// fallback for a proxy that strips the header.
func retryAfter(header http.Header, bodySeconds *int) time.Duration {
	seconds := intHeader(header, "Retry-After")
	if seconds == nil {
		seconds = bodySeconds
	}
	if seconds == nil {
		return 0
	}

	return time.Duration(*seconds) * time.Second
}

func readRateLimit(header http.Header) RateLimit {
	return RateLimit{
		CreditsCharged:   intHeader(header, "x-credits-charged"),
		CreditsLimit:     intHeader(header, "x-credits-limit"),
		CreditsRemaining: intHeader(header, "x-credits-remaining"),
		CreditsReset:     intHeader(header, "x-credits-reset"),
		CreditsBalance:   intHeader(header, "x-credits-balance"),
		RateLimit:        intHeader(header, "x-rate-limit"),
		RateRemaining:    intHeader(header, "x-rate-remaining"),
		RateReset:        intHeader(header, "x-rate-reset"),
	}
}

func intHeader(header http.Header, name string) *int {
	value, err := strconv.Atoi(header.Get(name))
	if err != nil {
		return nil
	}

	return &value
}

func isRetryable(ctx context.Context, err error) bool {
	// The caller's own cancellation or deadline is final. A timeout that
	// came from the per-attempt deadline leaves ctx alive and is retried.
	if ctx.Err() != nil || errors.Is(err, ErrMissingAPIKey) {
		return false
	}

	var apiError *Error
	if !errors.As(err, &apiError) {
		return true
	}

	switch apiError.Status {
	case http.StatusInternalServerError,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout:
		return true
	}

	return errors.Is(apiError, ErrRateLimit)
}

func backoff(attempt int, err error) time.Duration {
	var apiError *Error
	if errors.As(err, &apiError) && apiError.RetryAfter > 0 {
		return apiError.RetryAfter
	}

	exponential := baseBackoff << min(attempt, maxBackoffDoublings)
	jitter := time.Duration(rand.Int64N(int64(exponential) / 4))

	return min(exponential+jitter, maxBackoff)
}

func sleep(ctx context.Context, wait time.Duration) error {
	timer := time.NewTimer(wait)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return ctx.Err()

	case <-timer.C:
		return nil
	}
}
