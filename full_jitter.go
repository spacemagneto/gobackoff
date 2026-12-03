package backoff

import (
	"math"
	"math/rand/v2"
	"time"
)

// FullJitter picks random delay between 0 and current exponential limit
//
// Formula: random(0, min(maxDelay, baseDelay * step^attempt))
// Use under high concurrency to spread retries and prevent thundering herd
// Trade-off: no lower bound, so delay can land near zero
//
// Reference: https://aws.amazon.com/blogs/architecture/exponential-backoff-and-jitter/
type FullJitter struct {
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

// NewFullJitter creates [FullJitter] strategy
// Zero or negative bounds fall back to [DefaultMinBackoff] and [DefaultMaxBackoff]
// When maxDelay < baseDelay, maxDelay is raised to baseDelay
// Growth factor defaults to [DefaultStep]; pass [WithStep] to override
func NewFullJitter(baseDelay, maxDelay time.Duration, opts ...Option) *FullJitter {
	baseDelay, maxDelay = normalizeBounds(baseDelay, maxDelay)
	options := applyOptions(opts)

	return &FullJitter{baseDelay: baseDelay, maxDelay: maxDelay, step: options.step}
}

// Next returns random delay in [0, limit] and advances attempt counter
func (f *FullJitter) Next() time.Duration {
	limit := expLimit(f.baseDelay, f.maxDelay, f.step, f.attempt)

	// counter stops at cap, same reason as in exponential
	if limit < f.maxDelay {
		f.attempt++
	}

	return fullJitter(limit)
}

// Reset sets attempt counter back to 0
func (f *FullJitter) Reset() {
	f.attempt = 0
}

func fullJitter(limit time.Duration) time.Duration {
	// limit+1 would overflow at the very top, and Int64 already covers [0, MaxInt64]
	if limit == math.MaxInt64 {
		return time.Duration(rand.Int64())
	}

	return time.Duration(rand.Int64N(int64(limit) + 1))
}
