package backoff

import (
	"math/rand/v2"
	"time"
)

// EqualJitter splits exponential limit in half: first half is fixed, second half is random
//
// Formula: limit/2 + random(0, limit/2), where limit = min(maxDelay, baseDelay * step^attempt)
// Use to keep predictable lower bound while still spreading clients apart
//
// Reference: https://aws.amazon.com/blogs/architecture/exponential-backoff-and-jitter/
type EqualJitter struct {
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

// NewEqualJitter creates [EqualJitter] strategy
// Zero or negative bounds fall back to [DefaultMinBackoff] and [DefaultMaxBackoff]
// When maxDelay < baseDelay, maxDelay is raised to baseDelay
// Growth factor defaults to [DefaultStep]; pass [WithStep] to override
func NewEqualJitter(baseDelay, maxDelay time.Duration, opts ...Option) *EqualJitter {
	baseDelay, maxDelay = normalizeBounds(baseDelay, maxDelay)
	options := applyOptions(opts)

	return &EqualJitter{baseDelay: baseDelay, maxDelay: maxDelay, step: options.step}
}

// Next returns random delay in [limit/2, limit] and advances attempt counter
func (e *EqualJitter) Next() time.Duration {
	limit := expLimit(e.baseDelay, e.maxDelay, e.step, e.attempt)

	// counter stops at cap, same reason as in exponential
	if limit < e.maxDelay {
		e.attempt++
	}

	return equalJitter(limit)
}

// Reset sets attempt counter back to 0
func (e *EqualJitter) Reset() {
	e.attempt = 0
}

func equalJitter(limit time.Duration) time.Duration {
	half := limit / 2

	// random part covers limit-half instead of half: with odd limit top nanosecond would be lost
	// limit-half is at most MaxInt64/2+1, so +1 never overflows
	return half + time.Duration(rand.Int64N(int64(limit-half)+1))
}
