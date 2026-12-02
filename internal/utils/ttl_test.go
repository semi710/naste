package utils

import (
	"testing"
	"time"
)

func TestParseTTL(t *testing.T) {
	tests := []struct {
		in      string
		want    time.Duration
		wantErr bool
	}{
		{"30m", 30 * time.Minute, false},
		{"12h", 12 * time.Hour, false},
		{"7d", 7 * 24 * time.Hour, false},
		{"1d", 24 * time.Hour, false},
		{"90s", 90 * time.Second, false},
		{"", 0, true},
		{"foo", 0, true},
		{"7x", 0, true},
		{"-5h", 0, true},
		{"0h", 0, true},
	}
	for _, tt := range tests {
		got, err := ParseTTL(tt.in)
		if tt.wantErr {
			if err == nil {
				t.Errorf("ParseTTL(%q) expected error", tt.in)
			}
			continue
		}
		if err != nil {
			t.Errorf("ParseTTL(%q) error: %v", tt.in, err)
			continue
		}
		if got != tt.want {
			t.Errorf("ParseTTL(%q) = %v, want %v", tt.in, got, tt.want)
		}
	}
}
