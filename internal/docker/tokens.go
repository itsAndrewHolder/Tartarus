package docker

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/envcfg"
)

// CP 8.21e (Hecatoncheires: Briareus, the hands, and Cottus, the warden).
// Every sandbox container takes CPU tokens equal to its --cpus and reserves
// its --memory in one host-wide ledger before it starts (before its
// deadline starts): the sandboxes of every Tartarus process together never
// ask for more CPUs than the island holds or more memory than the budget
// leaves beside the host scope, and a start waits while the host's free
// memory (MemAvailable) less the reservation would fall below the RAM
// guard. An entry whose owner process is gone (a killed run) is dropped by
// the next reader, so a crash never leaks tokens.

const (
	// TokenDirEnv moves the ledger; default ~/.cache/tartarus/tokens. "off"
	// takes no tokens (unit tests whose docker is a fake).
	TokenDirEnv = "TARTARUS_TOKEN_DIR"
	// RAMGuardEnv is the free memory a start leaves the host, in bytes or
	// with a k/m/g suffix; default DefaultRAMGuard.
	RAMGuardEnv     = "TARTARUS_RAM_GUARD"
	DefaultRAMGuard = int64(2) << 30
	// JobEnv names the job a container belongs to (the label JobLabelKey);
	// default this process's owner value.
	JobEnv      = "TARTARUS_JOB"
	JobLabelKey = "tartarus.job"
	tokenPoll   = 200 * time.Millisecond
)

// tokenEntry is one live sandbox's reservation.
type tokenEntry struct {
	ID     string `json:"id"`
	Owner  string `json:"owner"`
	Job    string `json:"job"`
	CPUs   int    `json:"cpus"`
	Memory int64  `json:"memory"`
	Since  string `json:"since"`
}

type tokenLedger struct {
	Entries []tokenEntry `json:"entries"`
}

// TokenDir is the ledger's directory.
func TokenDir() string {
	if d := strings.TrimSpace(os.Getenv(TokenDirEnv)); d == "off" {
		return ""
	} else if d != "" {
		return d
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".cache", "tartarus", "tokens")
}

// JobID is the job label value of this process's containers.
func JobID() string {
	if j := strings.TrimSpace(os.Getenv(JobEnv)); j != "" {
		return j
	}
	return selfOwner()
}

// RAMGuard reads $TARTARUS_RAM_GUARD.
func RAMGuard() int64 {
	if n, ok := envcfg.ParseMemory(os.Getenv(RAMGuardEnv)); ok && n >= 0 {
		return n
	}
	return DefaultRAMGuard
}

// memAvailable reads MemAvailable from /proc/meminfo (bytes); -1 when the
// host does not report it (the guard is then not applied).
var memAvailable = func() int64 {
	raw, err := os.ReadFile("/proc/meminfo")
	if err != nil {
		return -1
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if rest, ok := strings.CutPrefix(line, "MemAvailable:"); ok {
			f := strings.Fields(rest)
			if len(f) >= 1 {
				if kb, err := strconv.ParseInt(f[0], 10, 64); err == nil {
					return kb << 10
				}
			}
		}
	}
	return -1
}

// tokenFits decides whether a reservation of cpus and mem may start beside
// the live entries.
func tokenFits(live []tokenEntry, cpus int, mem int64, b envcfg.Budget, avail, guard int64) (bool, string) {
	usedCPUs, usedMem := 0, int64(0)
	for _, e := range live {
		usedCPUs += e.CPUs
		usedMem += e.Memory
	}
	if usedCPUs+cpus > b.CPUs {
		return false, fmt.Sprintf("%d of %d island CPU tokens taken, this sandbox needs %d", usedCPUs, b.CPUs, cpus)
	}
	if b.MemoryBytes > 0 && usedMem+mem > b.MemoryBytes-envcfg.HostScopeMemory {
		return false, fmt.Sprintf("%s of %s sandbox memory reserved, this sandbox needs %s",
			envcfg.FormatMemory(usedMem), envcfg.FormatMemory(b.MemoryBytes-envcfg.HostScopeMemory), envcfg.FormatMemory(mem))
	}
	if avail >= 0 {
		// The first sandbox needs only the guard itself (its own cap is
		// within the budget); a later one needs its reservation too.
		need := guard
		if len(live) > 0 {
			need += mem
		}
		if avail < need {
			return false, fmt.Sprintf("free host memory %s is below the RAM guard (%s needed)", envcfg.FormatMemory(avail), envcfg.FormatMemory(need))
		}
	}
	return true, ""
}

// acquireSandboxTokens reserves the sandbox's CPUs and memory in the ledger
// and returns the release. The wait honours ctx and prints one line to
// stderr when it starts waiting.
func acquireSandboxTokens(ctx context.Context, cpus int, mem int64) (func(), error) {
	dir := TokenDir()
	if dir == "" || cpus <= 0 {
		return func() {}, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	budget := envcfg.HostBudget()
	id := fmt.Sprintf("%s#%d", selfOwner(), nextContainerSeq())
	said := false
	for {
		ok, why, err := tokenTry(ctx, dir, tokenEntry{
			ID: id, Owner: selfOwner(), Job: JobID(), CPUs: cpus, Memory: mem, Since: time.Now().UTC().Format(time.RFC3339),
		}, budget)
		if err != nil {
			return nil, err
		}
		if ok {
			return func() { tokenRelease(dir, id) }, nil
		}
		if !said {
			fmt.Fprintf(os.Stderr, "sandbox tokens: waiting: %s\n", why)
			said = true
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(tokenPoll):
		}
	}
}

// tokenTry takes the ledger lock, drops dead owners' entries and adds e when
// it fits.
func tokenTry(ctx context.Context, dir string, e tokenEntry, b envcfg.Budget) (bool, string, error) {
	var ok bool
	var why string
	err := withLedger(ctx, dir, func(l *tokenLedger) bool {
		ok, why = tokenFits(l.Entries, e.CPUs, e.Memory, b, memAvailable(), RAMGuard())
		if ok {
			l.Entries = append(l.Entries, e)
		}
		return true
	})
	return ok, why, err
}

func tokenRelease(dir, id string) {
	_ = withLedger(context.Background(), dir, func(l *tokenLedger) bool {
		kept := l.Entries[:0]
		for _, e := range l.Entries {
			if e.ID != id {
				kept = append(kept, e)
			}
		}
		l.Entries = kept
		return true
	})
}

// withLedger runs fn on the ledger under the lock, dropping entries whose
// owner is gone, and writes the ledger back (atomic rename) when fn says so.
func withLedger(ctx context.Context, dir string, fn func(*tokenLedger) bool) error {
	unlock, err := lockFile(ctx, filepath.Join(dir, "ledger.lock"))
	if err != nil {
		return fmt.Errorf("sandbox tokens: %w", err)
	}
	defer unlock()
	path := filepath.Join(dir, "ledger.json")
	var l tokenLedger
	if raw, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(raw, &l) // a corrupt ledger reads as empty
	}
	local := pidNamespace("self")
	live := l.Entries[:0]
	for _, e := range l.Entries {
		if ownerAlive(e.Owner, local) {
			live = append(live, e)
		}
	}
	l.Entries = live
	if !fn(&l) {
		return nil
	}
	raw, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".ledger-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// TokenUse is the ledger's live use: CPU tokens and reserved memory.
func TokenUse() (cpus int, mem int64, err error) {
	dir := TokenDir()
	if dir == "" {
		return 0, 0, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return 0, 0, err
	}
	err = withLedger(context.Background(), dir, func(l *tokenLedger) bool {
		for _, e := range l.Entries {
			cpus += e.CPUs
			mem += e.Memory
		}
		return false
	})
	return cpus, mem, err
}
