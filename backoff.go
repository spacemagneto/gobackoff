package backoff

import (
	"time"
)

const (
	// DefaultMinBackoff is starting delay used when baseDelay is zero or negative
	DefaultMinBackoff = 1 * time.Second

	// DefaultMaxBackoff is upper limit used when maxDelay is zero or negative
	DefaultMaxBackoff = 20 * time.Second

	// DefaultStep is growth multiplier used when [WithStep] is omitted or <= 1
	// Value 2.0 doubles delay on each retry.
	DefaultStep = 2.0

	// DefaultJitterFactor is default spread for [ProportionalJitter] around exponential delay
	// Value 0.2 gives +-20%, matching gRPC connection backoff
	// source: https://github.com/grpc/grpc/blob/master/doc/connection-backoff.md#proposed-backoff-algorithm
	DefaultJitterFactor = 0.2
)

// Backoff returns retry delays for single retry chain
//
// Strategy tracks own state (attempt counter or previous delay), so caller just asks for next delay
// One instance serves one chain and is not safe for concurrent use
// Create new instance per chain, or call Reset after chain ends
type Backoff interface {
	// Next returns delay before next retry, never above maxDelay.
	Next() time.Duration

	// Reset restarts chain so next call to Next returns first delay again.
	Reset()
}
