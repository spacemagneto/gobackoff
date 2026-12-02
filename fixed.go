package backoff

import (
	"time"
)

// Fixed returns same delay on every retry
//
// Use for simple polling or when delay growth is not needed
type Fixed struct {
	delay time.Duration
}

// NewFixed creates [Fixed] strategy with constant delay
// Zero or negative delay falls back to [DefaultMinBackoff]
func NewFixed(delay time.Duration) *Fixed {
	if delay <= 0 {
		delay = DefaultMinBackoff
	}

	return &Fixed{delay: delay}
}

// Next returns configured delay
func (f *Fixed) Next() time.Duration {
	return f.delay
}

// Reset does nothing because [Fixed] keeps no state
func (f *Fixed) Reset() {}
