package docker

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/envcfg"
)

// TestTokenFits (CP 8.21e): CPU tokens, the memory budget and the RAM guard.
func TestTokenFits(t *testing.T) {
	const g = int64(1) << 30
	b := envcfg.Budget{CPUs: 12, MemoryBytes: 17 * g}
	six := tokenEntry{CPUs: 6, Memory: 6 * g}
	cases := []struct {
		name  string
		live  []tokenEntry
		cpus  int
		mem   int64
		avail int64
		want  bool
	}{
		{"empty ledger", nil, 6, 6 * g, 20 * g, true},
		{"second hand fits", []tokenEntry{six}, 6, 6 * g, 20 * g, true},
		{"third hand waits for CPUs", []tokenEntry{six, six}, 6, 1 * g, 20 * g, false},
		{"memory budget", []tokenEntry{six}, 4, 8 * g, 20 * g, false},
		{"RAM guard waits", []tokenEntry{six}, 6, 6 * g, 7 * g, false},
		{"first sandbox needs only the guard", nil, 6, 6 * g, 3 * g, true},
		{"first sandbox below the guard waits", nil, 6, 6 * g, 1 * g, false},
		{"no MemAvailable: no guard", []tokenEntry{six}, 6, 6 * g, -1, true},
	}
	for _, tc := range cases {
		if got, why := tokenFits(tc.live, tc.cpus, tc.mem, b, tc.avail, DefaultRAMGuard); got != tc.want {
			t.Errorf("%s: fits = %v (%s), want %v", tc.name, got, why, tc.want)
		}
	}
}

// TestTokenLedger: a reservation is held until released, a second waits for
// it, and a dead owner's entry is dropped by the next reader.
func TestTokenLedger(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(TokenDirEnv, dir)
	t.Setenv(RAMGuardEnv, "0")
	island := envcfg.HostBudget().CPUs
	ctx := context.Background()

	release, err := acquireSandboxTokens(ctx, island, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if cpus, _, err := TokenUse(); err != nil || cpus != island {
		t.Fatalf("TokenUse = %d, %v; want %d", cpus, err, island)
	}
	short, cancel := context.WithTimeout(ctx, 600*time.Millisecond)
	defer cancel()
	if _, err := acquireSandboxTokens(short, 1, 1<<20); err == nil {
		t.Fatal("a second sandbox took a token beside a full island")
	}
	release()
	got := make(chan error, 1)
	go func() {
		r, err := acquireSandboxTokens(ctx, 1, 1<<20)
		if err == nil {
			r()
		}
		got <- err
	}()
	select {
	case err := <-got:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a released token was never taken")
	}

	// A killed run's entry: an owner that is not alive.
	dead := `{"entries":[{"id":"x","owner":"999999999:1:` + pidNamespace("self") + `","job":"j","cpus":` + strconv.Itoa(island) + `,"memory":1}]}`
	if err := os.WriteFile(filepath.Join(dir, "ledger.json"), []byte(dead), 0o600); err != nil {
		t.Fatal(err)
	}
	if cpus, _, err := TokenUse(); err != nil || cpus != 0 {
		t.Fatalf("a dead owner's tokens: TokenUse = %d, %v; want 0", cpus, err)
	}
}
