package backoff

import (
	"time"
)

// Linear adds fixed increment on each retry with no randomness
//
// Formula: min(maxDelay, baseDelay + increment*attempt), attempts start at 0
// Grows slower than [Exponential] so caller retries more often before hitting cap
// Use for polling and short outages where long waits add latency
// Under contention, pick jitter strategy instead
type Linear struct {
	baseDelay time.Duration
	maxDelay  time.Duration
	increment time.Duration

	// NOTE: why i dont use mutex, atomic, why? isnt not solved race cond problem
	// state belongs to retry chain, isnt shared strategy
	// look if first goroutine got err Next return 1s,
	// second goroutine got error Next return 2s instead of 1s
	// under load counter hits cap immediately and all goroutines sleep max delay
	attempt int
}

// NewLinear creates [Linear] strategy
// Zero or negative bounds fall back to [DefaultMinBackoff] and [DefaultMaxBackoff]
// When maxDelay < baseDelay, maxDelay is raised to baseDelay
// Zero or negative increment falls back to baseDelay, giving base, 2*base, 3*base sequence
func NewLinear(baseDelay, maxDelay, increment time.Duration) *Linear {
	baseDelay, maxDelay = normalizeBounds(baseDelay, maxDelay)

	if increment <= 0 {
		increment = baseDelay
	}

	return &Linear{baseDelay: baseDelay, maxDelay: maxDelay, increment: increment}
}

// Next returns delay for current attempt and advances counter
func (l *Linear) Next() time.Duration {
	if l.increment <= 0 {
		return l.maxDelay
	}

	// compare attempt against whole steps left to cap instead of multiplying first:
	// increment*attempt can overflow. Counter stops here too, so endless loop cant overflow it
	if int64(l.attempt) > int64((l.maxDelay-l.baseDelay)/l.increment) {
		return l.maxDelay
	}

	delay := l.baseDelay + l.increment*time.Duration(l.attempt)
	l.attempt++

	return delay
}

// Reset sets attempt counter back to 0
func (l *Linear) Reset() {
	l.attempt = 0
}
