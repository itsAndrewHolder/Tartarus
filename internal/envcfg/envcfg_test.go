package envcfg

import (
	"testing"
	"time"
)

func TestFormalTimeout(t *testing.T) {
	tests := []struct {
		env  string
		want time.Duration
	}{
		{"", 30 * time.Second},
		{"120", 120 * time.Second},
		{" 90 ", 90 * time.Second},
		{"5", 30 * time.Second},
		{"-1", 30 * time.Second},
		{"9999", 600 * time.Second},
		{"abc", 30 * time.Second},
	}
	for _, tc := range tests {
		t.Setenv(FormalTimeoutEnv, tc.env)
		if got := FormalTimeout(); got != tc.want {
			t.Errorf("FormalTimeout(%q) = %v, want %v", tc.env, got, tc.want)
		}
		if got := FormalTimeoutExtra(); got != tc.want-30*time.Second {
			t.Errorf("FormalTimeoutExtra(%q) = %v", tc.env, got)
		}
	}
}
