package version

import (
	"os"
	"strings"
	"testing"
)

// TestGeneratedMatchesVERSION fails when VERSION was edited without
// running `go generate ./internal/version`.
func TestGeneratedMatchesVERSION(t *testing.T) {
	raw, err := os.ReadFile("../../VERSION")
	if err != nil {
		t.Fatalf("read VERSION: %v", err)
	}
	if got := strings.TrimSpace(string(raw)); got != Number {
		t.Fatalf("VERSION is %q but version.Number is %q: run go generate ./internal/version", got, Number)
	}
	if Tag != "v"+Number {
		t.Fatalf("Tag %q is not v+Number", Tag)
	}
}
