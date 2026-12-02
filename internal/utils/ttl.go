package utils

import (
	"fmt"
	"time"
)

// ParseTTL parses a duration like "30m", "12h" or "7d". Days are not part of
// time.ParseDuration, so the d suffix is expanded to 24h first.
func ParseTTL(s string) (time.Duration, error) {
	if s == "" {
		return 0, fmt.Errorf("empty ttl")
	}
	if n := len(s); s[n-1] == 'd' {
		h, err := time.ParseDuration(s[:n-1] + "h")
		if err != nil {
			return 0, fmt.Errorf("invalid ttl: %s", s)
		}
		return h * 24, nil
	}
	d, err := time.ParseDuration(s)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("invalid ttl: %s", s)
	}
	return d, nil
}
