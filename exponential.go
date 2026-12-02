package backoff

import (
	"time"
)

// Exponential grows delay by fixed multiplier on each retry with no randomness
//
// Formula: min(maxDelay, baseDelay * step^attempt), attempts start at 0 so first delay is baseDelay
// Use for baseline retries without contention
// Under load, pick jitter strategy instead to avoid thundering herd
type Exponential struct {
	baseDelay time.Duration
	maxDelay  time.Duration
	step      float64

	// NOTE: why i dont use mutex, atomic, why? isnt not solved race cond problem
	// state belongs to retry chain, isnt shared strategy
	// look if first goroutine got err Next return 1s,
	// second goroutine got error Next return 2s instead of 1s
	// under load counter hits cap immediately and all goroutines sleep max delay
	attempt int
}

// NewExponential creates [Exponential] strategy
// Zero or negative bounds fall back to [DefaultMinBackoff] and [DefaultMaxBackoff]
// When maxDelay < baseDelay, maxDelay is raised to baseDelay
// Growth factor defaults to [DefaultStep]; pass [WithStep] to override
func NewExponential(baseDelay, maxDelay time.Duration, opts ...Option) *Exponential {
	baseDelay, maxDelay = normalizeBounds(baseDelay, maxDelay)
	options := applyOptions(opts)

	return &Exponential{baseDelay: baseDelay, maxDelay: maxDelay, step: options.step}
}

// Next returns delay for current attempt and advances counter
func (e *Exponential) Next() time.Duration {
	delay := expLimit(e.baseDelay, e.maxDelay, e.step, e.attempt)

	// counter stop at cap further growth changes nothing
	// and endless retry loop would eventually overflow it
	if delay < e.maxDelay {
		e.attempt++
	}

	return delay
}

// Reset sets attempt counter back to 0
func (e *Exponential) Reset() {
	e.attempt = 0
}
