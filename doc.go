// Package backoff computes retry delays to spread load when calls fail.
//
// Pick strategy by failure pattern:
//   - [Fixed] - constant delay for simple polling
//   - [Exponential] - deterministic doubling, baseline without contention
//   - [Linear] - fixed step growth for polling and short outages
//   - [FullJitter] - random delay in [0, limit], best against thundering herd
//   - [EqualJitter] - half fixed and half random, keeps lower bound while spreading clients
//   - [ProportionalJitter] - random spread around exponential curve, fits reconnect loops
//   - [DecorrelatedJitter] - random walk from previous delay, fits large distributed systems
//
// All strategies implement [Backoff]. Exponential strategies accept [WithStep] to change growth multiplier.
// Zero or negative bounds fall back to [DefaultMinBackoff] and [DefaultMaxBackoff].
// When maxDelay is smaller than baseDelay, maxDelay is raised to baseDelay.
//
// # One instance per retry chain
//
// Strategies keep internal state (attempt counter or previous delay) and are not safe for concurrent use.
// Create fresh strategy inside retrying function, or call Reset when chain ends.
//
// # Usage
//
// Basic retry loop with context cancellation:
//
//	b := backoff.NewFullJitter(100*time.Millisecond, 5*time.Second)
//	for attempt := 0; attempt < 5; attempt++ {
//		err := call(ctx)
//		if err == nil {
//			return nil
//		}
//
//		timer := time.NewTimer(b.Next())
//		select {
//		case <-ctx.Done():
//			timer.Stop()
//			return ctx.Err()
//
//		case <-timer.C:
//		}
//	}
//
// Custom growth multiplier with [WithStep]:
//
//	b := backoff.NewProportionalJitter(time.Second, 2*time.Minute, 0.2, backoff.WithStep(1.6))
//	delay := b.Next()
package backoff
