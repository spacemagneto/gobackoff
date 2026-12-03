package backoff

import (
	"math/rand/v2"
	"time"
)

// DecorrelatedJitter computes next delay from previous delay instead of attempt counter
//
// Produces random walk that grows on average and can drop back toward baseDelay
// Use to desynchronize clients in large distributed systems
//
// Formula: random(baseDelay, min(maxDelay, prev*3)), first call returns baseDelay
// differs from AWS blog on purpose: AWS clamps after draw, which piles retries onto maxDelay once prev*3 passes cap
// Cutting range before draw keeps delays spread across [baseDelay, maxDelay]
//
// Reference: https://aws.amazon.com/blogs/architecture/exponential-backoff-and-jitter/
type DecorrelatedJitter struct {
	baseDelay time.Duration
	maxDelay  time.Duration
	prev      time.Duration
}

// NewDecorrelatedJitter creates [DecorrelatedJitter] strategy
// Zero or negative bounds fall back to [DefaultMinBackoff] and [DefaultMaxBackoff]
// When maxDelay < baseDelay, maxDelay is raised to baseDelay
func NewDecorrelatedJitter(baseDelay, maxDelay time.Duration) *DecorrelatedJitter {
	baseDelay, maxDelay = normalizeBounds(baseDelay, maxDelay)

	return &DecorrelatedJitter{baseDelay: baseDelay, maxDelay: maxDelay}
}

// Next returns random delay in [baseDelay, min(maxDelay, prev*3)] and saves result for next call
// First call after creation or Reset returns baseDelay
func (d *DecorrelatedJitter) Next() time.Duration {
	d.prev = decorrelatedJitter(d.baseDelay, d.maxDelay, d.prev)

	return d.prev
}

// Reset clears previous delay so next call returns baseDelay again
func (d *DecorrelatedJitter) Reset() {
	d.prev = 0
}

func decorrelatedJitter(baseDelay, maxDelay, prev time.Duration) time.Duration {
	// compare against cap/3 instead of multiplying first: prev*3 can overflow
	high := maxDelay
	if prev <= maxDelay/3 {
		high = prev * 3
	}

	if high < baseDelay {
		high = baseDelay
	}

	// base is at least 1ns, so high-base+1 dnever overflow
	return baseDelay + time.Duration(rand.Int64N(int64(high-baseDelay)+1))
}
