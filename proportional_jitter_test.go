package backoff

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestProportionalJitter(t *testing.T) {
	t.Parallel()

	t.Run("SuccessInitStrategy", func(t *testing.T) {
		baseDelay := 1 * time.Second
		maxDelay := 10 * time.Second

		jitter := NewProportionalJitter(baseDelay, maxDelay, 0.5)
		assert.NotNil(t, jitter)

		assert.Equal(t, baseDelay, jitter.baseDelay)
		assert.Equal(t, maxDelay, jitter.maxDelay)
		assert.Equal(t, DefaultStep, jitter.step)
		assert.Equal(t, 0.5, jitter.factor)
	})

	t.Run("InitStrategyWithInvalidArgs", func(t *testing.T) {
		jitter := NewProportionalJitter(0, -10*time.Second, 0, WithStep(1))

		assert.Equal(t, DefaultMinBackoff, jitter.baseDelay)
		assert.Equal(t, DefaultMaxBackoff, jitter.maxDelay)
		assert.Equal(t, DefaultStep, jitter.step)
		assert.Equal(t, DefaultJitterFactor, jitter.factor)
	})

	t.Run("InitStrategyWhenMaxLessThanBase", func(t *testing.T) {
		baseDelay := 5 * time.Second
		jitter := NewProportionalJitter(baseDelay, time.Second, 0.2)

		assert.Equal(t, baseDelay, jitter.maxDelay)
	})

	t.Run("FactorNormalized", func(t *testing.T) {
		for _, factor := range []float64{0, -0.5, math.NaN()} {
			assert.Equal(t, DefaultJitterFactor, normalizeFactor(factor), "factor %v", factor)
		}

		// above 1 lower side of range would go below zero
		assert.Equal(t, 1.0, normalizeFactor(1.5))
		assert.Equal(t, 0.3, normalizeFactor(0.3))
	})

	t.Run("EachCallInRangeOfItsAttempt", func(t *testing.T) {
		baseDelay := 100 * time.Millisecond
		maxDelay := 3 * time.Second
		factor := 0.2

		for trial := 0; trial < 50; trial++ {
			jitter := NewProportionalJitter(baseDelay, maxDelay, factor)

			for attempt := 0; attempt < 10; attempt++ {
				limit := expLimit(baseDelay, maxDelay, DefaultStep, attempt)
				low := limit - time.Duration(float64(limit)*factor)
				high := min(maxDelay, limit+time.Duration(float64(limit)*factor))
				delay := jitter.Next()

				assert.GreaterOrEqual(t, delay, low, "attempt %d", attempt)
				assert.LessOrEqual(t, delay, high, "attempt %d", attempt)
			}
		}
	})

	t.Run("AtCapRangeIsCutNotClamped", func(t *testing.T) {
		// attempt 10: limit is cap 1s, range [800ms, 1s]
		// clamping would put most draws on exact 1s, cut range spreads them
		jitter := NewProportionalJitter(100*time.Millisecond, time.Second, 0.2)
		jitter.attempt = 10

		belowCap := 0
		for i := 0; i < 200; i++ {
			delay := jitter.Next()
			assert.GreaterOrEqual(t, delay, 800*time.Millisecond)
			assert.LessOrEqual(t, delay, time.Second)

			if delay < time.Second {
				belowCap++
			}
		}

		assert.Greater(t, belowCap, 150)
	})

	t.Run("CustomStepChangesLimit", func(t *testing.T) {
		// third call: limit = 1s * 3^2 = 9s, range [7.2s, 10.8s]
		for trial := 0; trial < 50; trial++ {
			jitter := NewProportionalJitter(time.Second, time.Minute, 0.2, WithStep(3))
			jitter.Next()
			jitter.Next()

			delay := jitter.Next()
			assert.GreaterOrEqual(t, delay, 7200*time.Millisecond)
			assert.LessOrEqual(t, delay, 10800*time.Millisecond)
		}
	})

	t.Run("ResetStartsOverFromFirstAttempt", func(t *testing.T) {
		jitter := NewProportionalJitter(time.Second, 10*time.Second, 0.2)
		for i := 0; i < 5; i++ {
			jitter.Next()
		}

		jitter.Reset()
		assert.Equal(t, 0, jitter.attempt)

		delay := jitter.Next()
		assert.GreaterOrEqual(t, delay, 800*time.Millisecond)
		assert.LessOrEqual(t, delay, 1200*time.Millisecond)
	})

	t.Run("CapAtMaxDurationDoesNotOverflow", func(t *testing.T) {
		maxDelay := time.Duration(math.MaxInt64)
		jitter := NewProportionalJitter(time.Second, maxDelay, 1)
		jitter.attempt = 1000

		// factor 1 at cap: range [0, MaxInt64]
		delay := jitter.Next()
		assert.GreaterOrEqual(t, delay, time.Duration(0))
	})
}
