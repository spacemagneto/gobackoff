[![codecov](https://codecov.io/github/spacemagneto/gobackoff/graph/badge.svg?token=8JPX53474U)](https://codecov.io/github/spacemagneto/gobackoff)
[![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](https://opensource.org/licenses/Apache-2.0)

# backoff

A Go package providing composable retry delay strategies based on the recommendations from the [AWS Architecture Blog](https://aws.amazon.com/blogs/architecture/exponential-backoff-and-jitter/).

---

## Overview

When a service call fails, naive retry logic that immediately retries or retries at fixed intervals can make things worse under load. This package provides several well-known backoff strategies that help distribute retry pressure across clients, reducing contention and improving system resilience.

The `retry` subpackage runs operations with a fresh backoff per call and a shared retry budget in memory or Redis. Run `go run ./cmd/retrydemo` to see how the budget changes the number of HTTP requests when twelve clients receive a 503. [Usage and design guide (Russian)](docs/distributed-retry-coordination.md)

Learn how to handle a lost response after commit, duplicate events, and retry storms in the [hands-on distributed retries tutorial (Russian)](docs/distributed-retries-tutorial.md).

---

## Installation

```bash
go get github.com/spacemagneto/gobackoff/v2
```

---

## Defaults

| Constant              | Value | Description                                           |
|-----------------------|-------|-------------------------------------------------------|
| `DefaultMinBackoff`   | `1s`  | Starting delay if strategy is initialized with `<= 0` |
| `DefaultMaxBackoff`   | `20s` | Cap used if strategy is initialized with `<= 0`       |
| `DefaultStep`         | `2.0` | Growth factor if `WithStep` is not passed or `<= 1`   |
| `DefaultJitterFactor` | `0.2` | Spread of `ProportionalJitter` if factor is `<= 0`    |

If the cap is less than the base, the cap is lifted to the base.

---

## Interface

```go
type Backoff interface {
    Next() time.Duration // delay before the next retry, never above the cap
    Reset()              // start the chain over from the first delay
}
```

All strategies implement `Backoff` and are interchangeable. Each strategy keeps its own state
(attempt counter or previous delay), so the caller never tracks anything.

Attempts are counted from `0`: the first delay of exponential strategies is computed from `base`.

> **One instance per retry chain.** Strategies hold state and are not safe for concurrent use.
> Create a new instance per chain, or call `Reset()` when the chain is over.

Sharing one instance between goroutines is not only a data race. Even with a lock it would be wrong:
attempts of different callers would add up in one counter, and under load every caller would wait the cap.
Constructors are cheap, so create the strategy inside the operation that retries:

```go
// wrong: one instance in a struct field, used by every request
type Client struct{ backoff backoff.Backoff }

// right: every call gets its own chain
func (c *Client) Fetch(ctx context.Context) error {
    b := backoff.NewEqualJitter(100*time.Millisecond, 5*time.Second)
    for {
        err := c.do(ctx)
        if err == nil {
            return nil
        }

        // ... stop on non-retryable error or ctx.Done()
        time.Sleep(b.Next())
    }
}
```

### Growth factor

`Exponential`, `FullJitter`, `EqualJitter` and `ProportionalJitter` accept `WithStep`:

```go
b := backoff.NewFullJitter(1*time.Second, 20*time.Second, backoff.WithStep(1.5))
```

---

## Strategies

### Fixed

Always returns the same delay regardless of attempts or state. Useful for simple polling or scenarios where growth is not desired.

**Formula:** `sleep = delay`

```go
b := backoff.NewFixed(2 * time.Second)

b.Next() // 2s
b.Next() // 2s
b.Next() // 2s
```

---

### Exponential

A deterministic exponential backoff without any randomness. The delay grows by a fixed multiplier on every attempt. Predictable, but susceptible to thundering herd under high concurrency — consider a jitter strategy instead.

**Formula:** `sleep = min(cap, base * step^attempt)`

```go
b := backoff.NewExponential(1*time.Second, 20*time.Second)
// or with a custom step:
b := backoff.NewExponential(1*time.Second, 20*time.Second, backoff.WithStep(3.0))

b.Next() // 1s
b.Next() // 2s
b.Next() // 4s
```

---

### Linear

A deterministic backoff where the delay grows by the same increment on every attempt. Grows slower than exponential, so the caller retries more often before reaching the cap. Fits polling and short outages, where long waits only add latency.

**Formula:** `sleep = min(cap, base + increment * attempt)`

If `increment <= 0`, it falls back to `base`, which gives `base, 2*base, 3*base, ...`. `WithStep` does not apply.

```go
b := backoff.NewLinear(1*time.Second, 10*time.Second, 4*time.Second)

b.Next() // 1s
b.Next() // 5s
b.Next() // 9s
b.Next() // 10s (13s is above the cap)
```

---

### FullJitter

Exponential backoff with a fully randomized delay. For each attempt the maximum possible delay is computed, and a random value in `[0, max]` is returned. Provides the best protection against thundering herd by maximizing desynchronization between clients.

**Formula:** `sleep = random_between(0, min(cap, base * step^attempt))`

```go
b := backoff.NewFullJitter(1*time.Second, 20*time.Second)

b.Next() // random in [0s, 1s]
b.Next() // random in [0s, 2s]
b.Next() // random in [0s, 4s]
```

---

### EqualJitter

Exponential backoff where the delay is always at least half of the current exponential limit. Provides a more predictable lower bound than Full Jitter while still preventing client synchronization.

**Formula:**
```
temp  = min(cap, base * step^attempt)
sleep = temp/2 + random_between(0, temp/2)
```

```go
b := backoff.NewEqualJitter(1*time.Second, 20*time.Second)

b.Next() // random in [0.5s, 1s]
b.Next() // random in [1s, 2s]
b.Next() // random in [2s, 4s]
```

---

### ProportionalJitter

Exponential backoff with a random spread around the exponential delay. Full and Equal Jitter draw from zero or from half of the limit, so the wait swings hard between calls. Here the delay stays close to the exponential curve and still breaks client synchronization. Fits cases that need predictable timing, such as reconnect loops. The same scheme is used by gRPC connection backoff.

**Formula:**
```
limit = min(cap, base * step^attempt)
sleep = random_between(limit * (1 - factor), min(cap, limit * (1 + factor)))
```

`factor <= 0` (or NaN) falls back to `DefaultJitterFactor`, `factor > 1` is cut to `1`.

> **The cap cuts the range instead of clamping the value.** gRPC lets the delay go above the cap; here it never does.
> Clamping a drawn value to the cap would put most draws on exactly `cap`, and clients would synchronize again.
> At the cap the range becomes `[cap * (1 - factor), cap]`.

```go
b := backoff.NewProportionalJitter(1*time.Second, 20*time.Second, 0.2) // ±20%
// gRPC-like growth:
b := backoff.NewProportionalJitter(1*time.Second, 120*time.Second, 0.2, backoff.WithStep(1.6))

b.Next() // random in [0.8s, 1.2s]
b.Next() // random in [1.6s, 2.4s]
b.Next() // random in [3.2s, 4.8s]
```

---

### DecorrelatedJitter

A state-aware strategy where each delay is derived from the **previous delay** rather than the attempt number. This produces a "random walk" behavior with excellent desynchronization properties. AWS recommends this alongside Full Jitter as one of the most effective strategies.

**Formula:** `sleep = random_between(base, min(cap, previous_sleep * 3))`, the first delay is `base`.

> **Differs from the AWS blog on purpose.** AWS caps after drawing: `min(cap, random_between(base, previous_sleep * 3))`.
> Once `previous_sleep * 3` passes the cap, a large share of draws collapses onto exactly `cap`, and clients synchronize again.
> Here the cap is applied to the range, so delays stay spread across `[base, cap]`.

```go
b := backoff.NewDecorrelatedJitter(1*time.Second, 20*time.Second)

b.Next() // 1s
b.Next() // random in [1s, 3s]
b.Next() // random in [1s, previous * 3], never above 20s
```

---

## Strategy Comparison

| Strategy             | Jitter | State-aware | Lower bound guaranteed | Best for                                  |
|----------------------|--------|-------------|------------------------|-------------------------------------------|
| `Fixed`              | ✗      | ✗           | ✓                      | Simple polling                            |
| `Exponential`        | ✗      | ✗           | ✓                      | Baseline / non-concurrent scenarios       |
| `Linear`             | ✗      | ✗           | ✓                      | Polling, short outages                    |
| `FullJitter`         | ✓      | ✗           | ✗                      | High-concurrency, thundering herd         |
| `EqualJitter`        | ✓      | ✗           | ✓                      | Balance between predictability and spread |
| `ProportionalJitter` | ✓      | ✗           | ✓ (`factor < 1`)       | Predictable timing, reconnect loops       |
| `DecorrelatedJitter` | ✓      | ✓           | ✓                      | Large-scale distributed systems           |

---

## Usage Example

```go
package main

import (
	"fmt"
	"time"

	backoff "github.com/spacemagneto/gobackoff/v2"
)

func main() {
	b := backoff.NewFullJitter(500*time.Millisecond, 30*time.Second)

	for attempt := 0; attempt < 5; attempt++ {
		delay := b.Next()
		fmt.Printf("Attempt %d: waiting %s\n", attempt, delay)
		time.Sleep(delay)

		// ... perform operation
	}
}
```

---

## References

- [Exponential Backoff and Jitter — AWS Architecture Blog](https://aws.amazon.com/blogs/architecture/exponential-backoff-and-jitter/)
- [gRPC Connection Backoff Protocol](https://github.com/grpc/grpc/blob/master/doc/connection-backoff.md)
