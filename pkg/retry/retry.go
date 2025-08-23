package retry

// Moved from pkg/utils/retry.go to a dedicated retry package
// This improves organization and makes retry functionality more discoverable

import (
	"fmt"
	"time"
)

// Config defines the retry behavior
type Config struct {
	MaxAttempts int
	Delay       time.Duration
	MaxDelay    time.Duration
	Factor      float64
}

// DefaultConfig returns a default retry configuration
func DefaultConfig() Config {
	return Config{
		MaxAttempts: 3,
		Delay:       100 * time.Millisecond,
		MaxDelay:    2 * time.Second,
		Factor:      2.0,
	}
}

// Do executes the provided function with retry logic
func Do(config Config, operation func() error) error {
	var err error
	delay := config.Delay

	for attempt := 1; attempt <= config.MaxAttempts; attempt++ {
		err = operation()
		if err == nil {
			return nil
		}

		if attempt == config.MaxAttempts {
			break
		}

		time.Sleep(delay)
		delay = time.Duration(float64(delay) * config.Factor)
		if delay > config.MaxDelay {
			delay = config.MaxDelay
		}
	}

	return fmt.Errorf("all %d attempts failed: %w", config.MaxAttempts, err)
}
