package backoff

import (
	"math"
	"time"
)

// ProportionalJitter spreads delay randomly around exponential curve.
//
// Formula:
//
//		random(limit*(1-factor),
//		min(maxDelay, limit*(1+factor))),
//	where limit = min(maxDelay, baseDelay * step^attempt)
//
// Use when caller needs predictable timing without client sync, for example reconnect loops
// Matches gRPC connection backoff, except upper range is cut by maxDelay instead of clamping drawn value
// so retries stay spread instead of piling up at maxDelay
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

// NewProportionalJitter creates [ProportionalJitter] strategy
// Zero or negative bounds fall back to [DefaultMinBackoff] and [DefaultMaxBackoff]
// When maxDelay < baseDelay, maxDelay is raised to baseDelay
// Zero, negative, NaN, or Inf factor falls back to [DefaultJitterFactor]
// factor > 1 is capped at 1 so lower bound stays >= 0
// growth factor defaults to [DefaultStep], pass [WithStep] to override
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

// Next returns random delay in [limit*(1-factor), min(maxDelay, limit*(1+factor))] and advances attempt counter.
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

// Reset sets attempt counter back to 0.
func (p *ProportionalJitter) Reset() {
	p.attempt = 0
}

func normalizeFactor(factor float64) float64 {
	// written as !(factor > 0) on purpose: NaN fails every comparison and must land here too
	if !(factor > 0) || math.IsInf(factor, 0) {
		return DefaultJitterFactor
	}

	if factor > 1 {
		return 1
	}

	return factor
}
