package pkmnprices

import (
	"errors"
	"fmt"
	"time"
)

// Sentinel errors for [errors.Is]. Every one of them matches an [*Error],
// which carries the details:
//
//	if errors.Is(err, pkmnprices.ErrForbidden) {
//		// the plan does not include this endpoint
//	}
var (
	ErrBadRequest   = errors.New("pkmnprices: bad request")
	ErrUnauthorized = errors.New("pkmnprices: missing or invalid API key")
	ErrForbidden    = errors.New("pkmnprices: forbidden")
	ErrNotFound     = errors.New("pkmnprices: not found")
	ErrConflict     = errors.New("pkmnprices: conflict")
	// ErrRateLimit is the per-minute request limit. It clears within 60
	// seconds and is retried automatically before it is returned.
	ErrRateLimit = errors.New("pkmnprices: rate limit exceeded")
	// ErrCreditLimit is the daily credit allowance. It does not clear until
	// 00:00 UTC, so it is never retried.
	ErrCreditLimit = errors.New("pkmnprices: daily credit limit exceeded")
	ErrServer      = errors.New("pkmnprices: server error")

	// ErrMissingAPIKey is returned before any request is sent when an
	// endpoint needs a key and the client has none.
	ErrMissingAPIKey = errors.New("pkmnprices: this endpoint requires an API key")
)

const codeCreditLimit = "credit_limit_exceeded"

// LimitType says which limit a 429 hit.
type LimitType string

const (
	LimitPerMinute LimitType = "per_minute"
	LimitDaily     LimitType = "daily"
)

// RateLimit holds the credit and rate headers of a response. A header that was
// not sent is nil.
type RateLimit struct {
	CreditsCharged *int
	// CreditsLimit is the plan's daily allowance.
	CreditsLimit *int
	// CreditsRemaining is what is left of today's allowance after the request.
	CreditsRemaining *int
	// CreditsReset is the seconds until the allowance refills at 00:00 UTC.
	CreditsReset *int
	// CreditsBalance is the prepaid credits left. It is sent only while the
	// account holds a balance.
	CreditsBalance *int
	RateLimit      *int
	RateRemaining  *int
	// RateReset is the seconds until the per-minute window closes.
	RateReset *int
}

// Error is a non-2xx response from the API.
type Error struct {
	// Status is the HTTP status code.
	Status int
	// Code is the API's error code, such as "not_found" or "invalid_api_key".
	// It is "unknown" when the response carried no error body.
	Code    string
	Message string
	// DocsURL is the documentation page for this class of error: a 401 points
	// at authentication, a 403 at pricing, a 429 at rate limits.
	DocsURL string

	// LimitType is set on a 429 and empty on every other error.
	LimitType LimitType
	// RetryAfter is how long until a retry can succeed. Zero when the
	// response did not say.
	RetryAfter time.Duration
	// ResetsAt is when that wait ends, RFC 3339 in UTC. Set on a 429.
	ResetsAt string
	// UpgradeURL is the dashboard page for changing plan or adding prepaid
	// credits. Set on a daily-limit 429.
	UpgradeURL string

	RateLimit RateLimit
}

func (e *Error) Error() string {
	return fmt.Sprintf("pkmnprices: %s (%d %s)", e.Message, e.Status, e.Code)
}

// Is reports whether the error belongs to the class target names.
func (e *Error) Is(target error) bool {
	switch target {
	case ErrBadRequest:
		return e.Status == 400
	case ErrUnauthorized:
		return e.Status == 401
	case ErrForbidden:
		return e.Status == 403
	case ErrNotFound:
		return e.Status == 404
	case ErrConflict:
		return e.Status == 409
	case ErrRateLimit:
		return e.Status == 429 && e.Code != codeCreditLimit
	case ErrCreditLimit:
		return e.Status == 429 && e.Code == codeCreditLimit
	case ErrServer:
		return e.Status >= 500
	}

	return false
}
