package llm

import (
	"errors"
	"fmt"
	"time"
)

// ErrConnection indicates a provider request failure outside of timeout/rate/auth/model classes.
// It may represent transport-level connectivity problems or generic non-2xx provider responses.
type ErrConnection struct {
	URL string
	Err error
}

func (e *ErrConnection) Error() string {
	if e.URL == "" {
		return fmt.Sprintf("provider connection failed: %v", e.Err)
	}
	return fmt.Sprintf("provider connection failed for %s: %v", e.URL, e.Err)
}

func (e *ErrConnection) Unwrap() error { return e.Err }

// ErrTimeout indicates a provider request timed out or was canceled by context.
type ErrTimeout struct {
	URL string
	Err error
}

func (e *ErrTimeout) Error() string {
	if e.URL == "" {
		return fmt.Sprintf("provider request timed out or was canceled: %v", e.Err)
	}
	return fmt.Sprintf("provider request for %s timed out or was canceled: %v", e.URL, e.Err)
}

func (e *ErrTimeout) Unwrap() error { return e.Err }

// ErrRateLimit indicates provider throttling.
type ErrRateLimit struct {
	URL           string
	StatusCode    int
	RetryAfter    time.Duration
	HasRetryAfter bool
	Err           error
}

func (e *ErrRateLimit) Error() string {
	if e.HasRetryAfter {
		return fmt.Sprintf("provider rate limited request to %s (status %d, retry after %s): %v", e.URL, e.StatusCode, e.RetryAfter, e.Err)
	}
	return fmt.Sprintf("provider rate limited request to %s (status %d): %v", e.URL, e.StatusCode, e.Err)
}

func (e *ErrRateLimit) Unwrap() error { return e.Err }

// ErrAuth indicates provider authentication or authorization failure.
type ErrAuth struct {
	URL        string
	StatusCode int
	Err        error
}

func (e *ErrAuth) Error() string {
	return fmt.Sprintf("provider auth failed for %s (status %d): %v", e.URL, e.StatusCode, e.Err)
}

func (e *ErrAuth) Unwrap() error { return e.Err }

// ErrMalformedResponse indicates provider returned malformed or unexpected data.
type ErrMalformedResponse struct {
	URL string
	Err error
}

func (e *ErrMalformedResponse) Error() string {
	if e.URL == "" {
		return fmt.Sprintf("provider returned malformed response: %v", e.Err)
	}
	return fmt.Sprintf("provider returned malformed response from %s: %v", e.URL, e.Err)
}

func (e *ErrMalformedResponse) Unwrap() error { return e.Err }

// ErrModelNotFound indicates the requested model does not exist for the provider.
type ErrModelNotFound struct {
	URL        string
	Model      string
	StatusCode int
	Err        error
}

func (e *ErrModelNotFound) Error() string {
	if e.Model == "" {
		return fmt.Sprintf("provider model not found at %s (status %d): %v", e.URL, e.StatusCode, e.Err)
	}
	return fmt.Sprintf("provider model %q not found at %s (status %d): %v", e.Model, e.URL, e.StatusCode, e.Err)
}

func (e *ErrModelNotFound) Unwrap() error { return e.Err }

// ErrTransient indicates a temporary provider-side failure that may succeed on retry.
type ErrTransient struct {
	URL        string
	StatusCode int
	Err        error
}

func (e *ErrTransient) Error() string {
	return fmt.Sprintf("provider transient failure for %s (status %d): %v", e.URL, e.StatusCode, e.Err)
}

func (e *ErrTransient) Unwrap() error { return e.Err }

// ErrProviderRequired means the account has no model provider it may use.
// Owners use the server's providers; every other account must save its own.
// Its message is safe to show to users.
var ErrProviderRequired = errors.New("connect a model provider in Settings to use AI features")

// ErrProviderKeyUnreadable means the account saved a provider key that the
// server can no longer decrypt, for example after its secret key changed. It
// wraps ErrProviderRequired, so callers treat it as "no provider", and its
// message is safe to show to users.
var ErrProviderKeyUnreadable error = providerRequiredError{"your saved model provider key can no longer be read; save your provider key again in Settings"}

type providerRequiredError struct{ message string }

func (e providerRequiredError) Error() string { return e.message }
func (e providerRequiredError) Unwrap() error { return ErrProviderRequired }

// ProviderRequiredMessage returns the user-facing message for an error that
// wraps ErrProviderRequired.
func ProviderRequiredMessage(err error) string {
	if errors.Is(err, ErrProviderKeyUnreadable) {
		return ErrProviderKeyUnreadable.Error()
	}
	return ErrProviderRequired.Error()
}
