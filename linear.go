package backoff

import (
	"time"
)

// Linear implements deterministic linear backoff strategy
// delay grows by same increment each attempt: min(cap, base + increment*attempt), attempts counted from 0
//
// Grows slower than exponential, so caller retries more often before reaching cap:
// fits polling and short outages where long waits only add latency
// No randomness, under contention prefer jitter strategy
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

// NewLinear creates Linear strategy
// use pkg defaults if baseDelay or maxDelay is zero or negative and raises maxDelay to baseDelay if smaller
// zero or negative increment falls back to baseDelay, giving base, 2*base, 3*base sequence
func NewLinear(baseDelay, maxDelay, increment time.Duration) *Linear {
	baseDelay, maxDelay = normalizeBounds(baseDelay, maxDelay)

	if increment <= 0 {
		increment = baseDelay
	}

	return &Linear{baseDelay: baseDelay, maxDelay: maxDelay, increment: increment}
}

// Next returns delay for current attempt and advances to next one
func (l *Linear) Next() time.Duration {
	// compare attempt against whole steps left to cap instead of multiplying first:
	// increment*attempt can overflow. Counter stops here too, so endless loop cant overflow it
	if int64(l.attempt) > int64((l.maxDelay-l.baseDelay)/l.increment) {
		return l.maxDelay
	}

	delay := l.baseDelay + l.increment*time.Duration(l.attempt)
	l.attempt++

	return delay
}

// Reset restarts chain from base delay
func (l *Linear) Reset() {
	l.attempt = 0
}
