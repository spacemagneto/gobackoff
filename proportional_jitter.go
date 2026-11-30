package backoff

import (
	"time"
)

// ProportionalJitter implements exponential backoff with random spread around exponential delay
// delay lands in [limit*(1-factor), limit*(1+factor)], where limit = min(cap, base * step^attempt)
//
// Full and Equal jitter draw from zero or from half of limit, so wait time swings hard between calls.
// Here delay stays close to exponential curve and still breaks client sync:
// fits cases where caller needs predictable timing, for example reconnect loops.
// gRPC connection backoff uses same scheme
//
// Range upper side is cut by cap instead of clamping drawn value:
// clamping would pile draws onto exact cap and clients would sync again at cap
//
// Reference: https://github.com/grpc/grpc/blob/master/doc/connection-backoff.md
type ProportionalJitter struct {
	baseDelay time.Duration
	maxDelay  time.Duration
	step      float64
	factor    float64

	// NOTE: why i dont use mutex, atomic, why? isnt not solved race cond problem
	// state belongs to retry chain, isnt shared strategy
	// look if first goroutine got err Next return 1s,
	// second goroutine got error Next return 2s instead of 1s
	// under load counter hits cap immediately and all goroutines sleep max delay
	attempt int
}

// NewProportionalJitter creates ProportionalJitter strategy
// use pkg defaults if baseDelay or maxDelay is zero or negative and raises maxDelay to baseDelay if smaller
// factor sets spread around delay: zero, negative or NaN(i hate js, if you know, you know FOR EMPEROR!) falls back to DefaultJitterFactor,
// above 1 is cut to 1 because lower side of range would go below zero
// growth factor defaults to DefaultStep unless WithStep is passed
func NewProportionalJitter(baseDelay, maxDelay time.Duration, factor float64, opts ...Option) *ProportionalJitter {
	baseDelay, maxDelay = normalizeBounds(baseDelay, maxDelay)
	options := applyOptions(opts)

	return &ProportionalJitter{
		baseDelay: baseDelay,
		maxDelay:  maxDelay,
		step:      options.step,
		factor:    normalizeFactor(factor),
	}
}

// Next returns random delay in [limit*(1-factor), min(cap, limit*(1+factor))] and advances to next attempt
func (p *ProportionalJitter) Next() time.Duration {
	limit := expLimit(p.baseDelay, p.maxDelay, p.step, p.attempt)

	// counter stops at cap, same reason as in exponential
	if limit < p.maxDelay {
		p.attempt++
	}

	// MaxInt64 rounds up to 1<<63 as a float, outside time.Duration.
	spread := limit
	if scaled := float64(limit) * p.factor; scaled < float64(limit) {
		spread = time.Duration(scaled)
	}

	low := limit - spread
	high := limit + min(spread, p.maxDelay-limit)

	// fullJitter already handles range up to MaxInt64 without overflow
	return low + fullJitter(high-low)
}

// Reset restarts chain from first attempt
func (p *ProportionalJitter) Reset() {
	p.attempt = 0
}

func normalizeFactor(factor float64) float64 {
	// written as !(factor > 0) on purpose: NaN fails every comparison and must land here too
	if !(factor > 0) {
		return DefaultJitterFactor
	}

	if factor > 1 {
		return 1
	}

	return factor
}
