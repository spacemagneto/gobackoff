package backoff

import (
	"math"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestLinearStrategy(t *testing.T) {
	t.Parallel()

	t.Run("SuccessInitStrategy", func(t *testing.T) {
		linear := NewLinear(time.Second, 10*time.Second, 2*time.Second)
		assert.NotNil(t, linear)

		assert.Equal(t, time.Second, linear.baseDelay)
		assert.Equal(t, 10*time.Second, linear.maxDelay)
		assert.Equal(t, 2*time.Second, linear.increment)
	})

	t.Run("InitStrategyWithInvalidConstructorAgrs", func(t *testing.T) {
		linear := NewLinear(0, -10*time.Second, -time.Second)

		assert.Equal(t, DefaultMinBackoff, linear.baseDelay)
		assert.Equal(t, DefaultMaxBackoff, linear.maxDelay)
		// increment falls back to base
		assert.Equal(t, DefaultMinBackoff, linear.increment)
	})

	t.Run("InitStrategyWhenMaxLessEqualIncrement", func(t *testing.T) {
		baseDelay := 5 * time.Second
		linear := NewLinear(baseDelay, time.Second, time.Second)

		assert.Equal(t, baseDelay, linear.maxDelay)
	})

	t.Run("SequenceStartsAtBaseAndStopsAtCap", func(t *testing.T) {
		linear := NewLinear(time.Second, 10*time.Second, 4*time.Second)

		// 1s, 5s, 9s, then 13s is above cap
		expected := []time.Duration{1 * time.Second, 5 * time.Second, 9 * time.Second, 10 * time.Second, 10 * time.Second}
		for i, want := range expected {
			assert.Equal(t, want, linear.Next(), "call %d", i)
		}
	})

	t.Run("IncrementDefaultsEqualBase", func(t *testing.T) {
		linear := NewLinear(time.Second, time.Minute, 0)

		assert.Equal(t, 1*time.Second, linear.Next())
		assert.Equal(t, 2*time.Second, linear.Next())
		assert.Equal(t, 3*time.Second, linear.Next())
	})

	t.Run("BaseEqualsCap", func(t *testing.T) {
		linear := NewLinear(time.Second, time.Second, time.Second)

		for i := 0; i < 5; i++ {
			assert.Equal(t, time.Second, linear.Next())
		}
	})

	t.Run("AttemptStopGrowingAtCap", func(t *testing.T) {
		linear := NewLinear(time.Second, 4*time.Second, time.Second)

		for i := 0; i < 100; i++ {
			linear.Next()
		}

		// 1s, 2s, 3s, 4s on attempts 0..3
		// next attempt 4 already gives cap and counter stays there
		assert.Equal(t, 4, linear.attempt)
	})

	t.Run("ResetStartsOverFromBase", func(t *testing.T) {
		linear := NewLinear(time.Second, 10*time.Second, time.Second)
		linear.Next()
		linear.Next()

		linear.Reset()
		assert.Equal(t, time.Second, linear.Next())
	})

	t.Run("HugeAttemptDoesNotOverflow", func(t *testing.T) {
		maxDelay := time.Duration(math.MaxInt64)
		linear := NewLinear(time.Second, maxDelay, time.Hour)
		linear.attempt = math.MaxInt

		assert.Equal(t, maxDelay, linear.Next())
	})

	t.Run("ZeroValueDoesNotPanic", func(t *testing.T) {
		var linear Linear
		assert.Equal(t, time.Duration(0), linear.Next())
	})
}
