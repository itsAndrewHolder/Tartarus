package contract

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"
)

// FileChange is one planned rewrite, path relative to the slice directory.
type FileChange struct {
	Path string
	New  []byte
}

// MechanicalManifestKeys are the only manifest keys a mechanical re-pin may
// change (CP 3.12): the version migration itself.
var MechanicalManifestKeys = []string{"schema_version", "tartarus_version", "compliance"}

// Repin applies a mechanical migration and re-locks the slice without
// spending the amendment budget (CP 3.12, D15). In order:
//
//	(a) the slice must verify against its current lock (manifest, header,
//	    tests, harnesses hash exactly as locked), or nothing is written;
//	(b)/(c) a locked header or test may change only by the stamp-only
//	    substitution (line 1 v1 stamp -> v2 stamp, every other byte equal);
//	    the manifest only in MechanicalManifestKeys (and a removed memory
//	    policy to its replacement, CP 7.1); formal harnesses and
//	    negative probes not at all; every check runs before any write;
//	(d) the files are written (each atomically), the lock is recomputed, and
//	    an Amendment with Mechanical: true is logged.
func Repin(dir, reason string, changes []FileChange) (*Lockfile, error) {
	m, err := LoadManifestLegacy(dir)
	if err != nil {
		return nil, err
	}
	old, err := LoadLock(dir)
	unlocked := false
	switch {
	case err != nil && os.IsNotExist(err):
		// Nothing is locked, so nothing can be laundered: the planned changes
		// are still checked below, but no lock is written (the contract phase
		// locks the slice, keeping the red-phase check).
		unlocked = true
	case err != nil:
		return nil, fmt.Errorf("read lock: %w", err)
	default:
		if err := VerifyLock(dir, m); err != nil {
			return nil, fmt.Errorf("slice does not match its lock, refusing to re-pin (nothing written): %w", err)
		}
	}
	locked := map[string]string{filepath.Clean(m.Header): "header", ManifestFilename: "manifest"}
	for _, t := range m.Tests {
		locked[filepath.Clean(t)] = "test"
	}
	for _, b := range m.Benches {
		locked[filepath.Clean(b)] = "bench"
	}
	if m.LegacyOracle != nil {
		for _, o := range m.LegacyOracle.Sources {
			locked[filepath.Clean(o)] = "legacy oracle source"
		}
	}
	for _, h := range m.FormalHarnesses {
		locked[filepath.Clean(h)] = "formal harness"
	}
	for _, p := range m.NegativeProbes {
		locked[filepath.Clean(p.File)] = "negative probe"
	}
	for _, f := range m.SpillFiles() {
		locked[filepath.Clean(f)] = "spill file"
	}
	for _, g := range m.Generated {
		for _, in := range g.Inputs {
			k := filepath.Clean(in)
			if _, exists := locked[k]; !exists {
				locked[k] = "generated input"
			}
		}
		for _, out := range g.Outputs {
			k := filepath.Clean(out)
			if _, exists := locked[k]; !exists {
				locked[k] = "generated output"
			}
		}
	}
	// The new manifest decides the expected stamp (version and compliance).
	var nm *Manifest
	for _, c := range changes {
		if filepath.Clean(c.Path) == ManifestFilename {
			var probe Manifest
			if err := json.Unmarshal(c.New, &probe); err != nil {
				return nil, fmt.Errorf("migrated manifest is not JSON: %w", err)
			}
			nm = &probe
		}
	}
	if nm == nil {
		nm = m
	}
	stampVer := strings.TrimPrefix(nm.TartarusVersion, "v")
	for _, c := range changes {
		p := filepath.Clean(c.Path)
		kind, isLocked := locked[p]
		if !isLocked {
			continue
		}
		cur, err := os.ReadFile(filepath.Join(dir, p))
		if err != nil {
			return nil, err
		}
		switch kind {
		case "header", "test", "bench", "legacy oracle source":
			if !StampOnlyChange(cur, c.New, stampVer, nm.EffectiveCompliance(), nm.ComplianceReason) {
				return nil, fmt.Errorf("locked %s %s would change beyond the exact v2 stamp on line 1, refusing (nothing written)", kind, p)
			}
		case "manifest":
			if err := mechanicalManifestChange(cur, c.New); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("locked %s %s may not change in a mechanical re-pin (nothing written)", kind, p)
		}
	}
	tx, err := beginWrite(dir, changes)
	if err != nil {
		return nil, err
	}
	if unlocked {
		if _, err := LoadManifest(dir); err != nil {
			tx.rollback()
			return nil, fmt.Errorf("migrated manifest invalid: %w", err)
		}
		return nil, nil
	}
	lf, err := repinLock(dir, reason, old)
	if err != nil {
		tx.rollback()
		return nil, err
	}
	return lf, nil
}

// repinLock recomputes the lock with the locked oracle trace, checks that no
// pinned input other than the migrated files moved, and logs the mechanical
// amendment. The caller rolls the files back if it fails.
func repinLock(dir, reason string, old *Lockfile) (*Lockfile, error) {
	nm, err := LoadManifest(dir)
	if err != nil {
		return nil, fmt.Errorf("migrated manifest invalid: %w", err)
	}
	lf, err := ComputeLockWithOracle(dir, nm, old.OracleDiffLines)
	if err != nil {
		return nil, err
	}
	if !reflect.DeepEqual(lf.OracleDiffLines, old.OracleDiffLines) || !reflect.DeepEqual(lf.FormalHashes, old.FormalHashes) ||
		!reflect.DeepEqual(lf.NegativeProbeHashes, old.NegativeProbeHashes) || lf.AttestationHash != old.AttestationHash ||
		!reflect.DeepEqual(lf.DepLocks, old.DepLocks) ||
		!reflect.DeepEqual(lf.GeneratedInputHashes, old.GeneratedInputHashes) ||
		!reflect.DeepEqual(lf.SpillHashes, old.SpillHashes) ||
		!reflect.DeepEqual(lf.TreeSourceHashes, old.TreeSourceHashes) ||
		!generatedOutputsMatchIgnoringHeader(lf.GeneratedOutputHashes, old.GeneratedOutputHashes, relKey(nm.Header)) {
		return nil, fmt.Errorf("re-pin would change a pinned input beyond the migration, refusing")
	}
	lf.CarryAmendments(old)
	st, err := LoadState(dir)
	if err != nil {
		return nil, err
	}
	lockPath := filepath.Join(dir, LockFilename)
	oldLock, err := os.ReadFile(lockPath)
	if err != nil {
		return nil, err
	}
	if err := WriteLock(dir, lf); err != nil {
		return nil, err
	}
	st.Amendments = append(st.Amendments, Amendment{
		Timestamp: time.Now().UTC().Format(time.RFC3339), Reason: reason,
		PrevDigest: old.LockDigest, NewDigest: lf.LockDigest, Mechanical: true,
	})
	if err := SaveState(dir, st); err != nil {
		return nil, restoreLock(lockPath, oldLock, err)
	}
	return lf, nil
}

// StampOnlyChange reports whether next is cur with exactly one change: its
// line 1 stamp migrated to v2 or updated to the specified version. Every other byte,
// including line endings, must be equal.
func StampOnlyChange(cur, next []byte, version, compliance, reason string) bool {
	c1, rest, ok := bytes.Cut(cur, []byte("\n"))
	if !ok {
		return false
	}
	want, ok := UpgradeStampLine(string(c1), version, compliance, reason)
	return ok && bytes.Equal(next, append([]byte(want+"\n"), rest...))
}

func mechanicalManifestChange(cur, next []byte) error {
	var a, b map[string]any
	if err := json.Unmarshal(cur, &a); err != nil {
		return err
	}
	if err := json.Unmarshal(next, &b); err != nil {
		return fmt.Errorf("migrated manifest is not JSON: %w", err)
	}
	for _, k := range MechanicalManifestKeys {
		delete(a, k)
		delete(b, k)
	}
	// CP 7.1: a removed storage policy may become exactly the policy that
	// replaces it, and nothing else.
	if from, ok := a["memory"].(string); ok {
		if want, legacy := UpgradeMemoryPolicy(from); legacy && b["memory"] == want {
			delete(a, "memory")
			delete(b, "memory")
		}
	}
	if !reflect.DeepEqual(a, b) {
		return fmt.Errorf("manifest would change beyond %v (and a removed memory policy to static), refusing (nothing written)", MechanicalManifestKeys)
	}
	return nil
}

// writeTx is an applied set of file writes that can be undone.
type writeTx struct {
	dir  string
	orig map[string][]byte
	mode map[string]os.FileMode
}

// beginWrite writes every change to a temporary file first, then renames
// them into place, keeping the originals: any failure restores every file
// already replaced, so the slice is all-or-nothing.
func beginWrite(dir string, changes []FileChange) (*writeTx, error) {
	tx := &writeTx{dir: dir, orig: map[string][]byte{}, mode: map[string]os.FileMode{}}
	var tmps []string
	removeTmps := func() {
		for _, t := range tmps {
			_ = os.Remove(t)
		}
	}
	for _, c := range changes {
		p := filepath.Clean(c.Path)
		dst := filepath.Join(dir, p)
		info, err := os.Stat(dst)
		if err != nil {
			removeTmps()
			return nil, err
		}
		b, err := os.ReadFile(dst)
		if err != nil {
			removeTmps()
			return nil, err
		}
		tx.orig[p], tx.mode[p] = b, info.Mode().Perm()
		f, err := os.CreateTemp(filepath.Dir(dst), ".tartarus-upgrade-*")
		if err != nil {
			removeTmps()
			return nil, err
		}
		tmps = append(tmps, f.Name())
		_, werr := f.Write(c.New)
		cerr := f.Close()
		if werr == nil {
			werr = cerr
		}
		if werr == nil {
			werr = os.Chmod(f.Name(), info.Mode().Perm())
		}
		if werr != nil {
			removeTmps()
			return nil, werr
		}
	}
	for i, c := range changes {
		if err := os.Rename(tmps[i], filepath.Join(dir, filepath.Clean(c.Path))); err != nil {
			removeTmps()
			tx.restore(changes[:i])
			return nil, err
		}
	}
	return tx, nil
}

func (tx *writeTx) restore(done []FileChange) {
	for _, c := range done {
		p := filepath.Clean(c.Path)
		_ = os.WriteFile(filepath.Join(tx.dir, p), tx.orig[p], tx.mode[p])
	}
}

func (tx *writeTx) rollback() {
	for p, b := range tx.orig {
		_ = os.WriteFile(filepath.Join(tx.dir, p), b, tx.mode[p])
	}
}

func generatedOutputsMatchIgnoringHeader(a, b map[string]string, headerKey string) bool {
	for k, va := range a {
		if k == headerKey {
			continue
		}
		if vb, ok := b[k]; !ok || va != vb {
			return false
		}
	}
	for k, vb := range b {
		if k == headerKey {
			continue
		}
		if va, ok := a[k]; !ok || va != vb {
			return false
		}
	}
	return true
}

// DepRefreshReasonPrefix starts the reason of every amendment RepinDeps logs.
const DepRefreshReasonPrefix = "dependency re-pin (mechanical): "

// RepinDeps re-locks a slice whose own contract is unchanged against the
// current locks of its dependencies, without spending its amendment budget
// (CP 8.13, Andrew 2026-12-14). A dependency pin is the dependency's lock
// digest; when a dependency amends its contract, every slice above it fails
// T-L0-DEP-DRIFT until it is re-locked. Guards, all checked before anything
// is written:
//
//  1. the slice verifies against its lock with its old pins: its manifest,
//     header, tests, harnesses, benches, spill and every other locked input
//     are byte-identical to what was locked (only the pins may move);
//  2. every dependency verifies against its own lock (VerifyDepsLocked), so
//     each new pin is a verified lock digest; a dependency whose own pins are
//     stale must be re-pinned first (bottom-up);
//  3. every pin that moves follows the dependency's logged amendment chain
//     from the old digest to the current one (each step an Amendment whose
//     PrevDigest is the previous step), so every free re-pin traces back to
//     a change that was logged, and budgeted, in the dependency itself;
//  4. the dependency list is unchanged (adding or dropping a dependency is a
//     manifest change, so guard 1 already refuses it).
//
// The amendment is logged with Mechanical and DepRefresh set. It returns the
// new lock and the names of the moved pins; nil and no names when every pin
// is already current (nothing written).
func RepinDeps(dir, reason string) (*Lockfile, []string, error) {
	if strings.TrimSpace(reason) == "" {
		return nil, nil, fmt.Errorf("a dependency re-pin needs a reason")
	}
	m, err := LoadManifest(dir)
	if err != nil {
		return nil, nil, err
	}
	old, err := LoadLock(dir)
	if err != nil {
		return nil, nil, fmt.Errorf("read lock: %w", err)
	}
	if len(m.Deps) == 0 || len(old.DepLocks) == 0 {
		return nil, nil, fmt.Errorf("%s has no locked dependencies to re-pin", m.Name)
	}
	// Guard 1: everything but the pins is exactly as locked.
	if err := verifyLock(dir, m, old.DepLocks); err != nil {
		return nil, nil, fmt.Errorf("the slice's own contract changed since its lock, so a re-pin would hide it (use tartarus amend): %w", err)
	}
	// Guard 2: every dependency matches its own lock.
	deps, err := ResolveDeps(dir, m)
	if err != nil {
		return nil, nil, err
	}
	if err := VerifyDepsLocked(deps); err != nil {
		return nil, nil, fmt.Errorf("a dependency does not match its own lock; re-pin or amend it first: %w", err)
	}
	if len(deps) != len(old.DepLocks) {
		return nil, nil, fmt.Errorf("dependency list changed since the lock (%d locked, %d now)", len(old.DepLocks), len(deps))
	}
	var moved []string
	for _, d := range deps {
		prev, ok := old.DepLocks[d.Name]
		if !ok {
			return nil, nil, fmt.Errorf("dependency %q is not in the lock", d.Name)
		}
		if prev == d.Lock.LockDigest {
			continue
		}
		// Guard 3: the move is the dependency's own logged amendment chain.
		st, err := LoadState(d.Dir)
		if err != nil {
			return nil, nil, err
		}
		if !amendmentChain(st.Amendments, prev, d.Lock.LockDigest) {
			return nil, nil, fmt.Errorf("dependency %q moved from %.12s to %.12s without a logged amendment chain, refusing", d.Name, prev, d.Lock.LockDigest)
		}
		moved = append(moved, d.Name)
	}
	if len(moved) == 0 {
		return nil, nil, nil
	}
	lf, err := ComputeLockWithOracle(dir, m, old.OracleDiffLines)
	if err != nil {
		return nil, nil, err
	}
	// Belt and braces: every input the slice owns is pinned as before.
	if lf.ManifestHash != old.ManifestHash || lf.HeaderHash != old.HeaderHash ||
		!reflect.DeepEqual(lf.TestHashes, old.TestHashes) || !reflect.DeepEqual(lf.FormalHashes, old.FormalHashes) ||
		!reflect.DeepEqual(lf.BenchHashes, old.BenchHashes) || !reflect.DeepEqual(lf.BenchOracleHashes, old.BenchOracleHashes) ||
		!reflect.DeepEqual(lf.SpillHashes, old.SpillHashes) || !reflect.DeepEqual(lf.TreeSourceHashes, old.TreeSourceHashes) ||
		!reflect.DeepEqual(lf.NegativeProbeHashes, old.NegativeProbeHashes) ||
		!reflect.DeepEqual(lf.OracleSourceHashes, old.OracleSourceHashes) ||
		!reflect.DeepEqual(lf.OracleDiffLines, old.OracleDiffLines) ||
		!reflect.DeepEqual(lf.GeneratedInputHashes, old.GeneratedInputHashes) ||
		!reflect.DeepEqual(lf.GeneratedOutputHashes, old.GeneratedOutputHashes) ||
		!reflect.DeepEqual(lf.ExecOracleCorpusHashes, old.ExecOracleCorpusHashes) ||
		lf.AttestationHash != old.AttestationHash || lf.CleanRoomSpecHash != old.CleanRoomSpecHash ||
		lf.Compliance != old.Compliance || lf.Memory != old.Memory {
		return nil, nil, fmt.Errorf("re-pin would change a pinned input of the slice itself, refusing")
	}
	// The lock's own metadata stays as locked too: a re-pin never moves a
	// slice to a new lock schema, rulebook or release (tartarus upgrade,
	// tartarus amend do that, visibly).
	if lf.SchemaVersion != old.SchemaVersion || lf.TartarusVersion != old.TartarusVersion ||
		lf.RulebookRev != old.RulebookRev || lf.Slice != old.Slice || lf.HeaderFile != old.HeaderFile {
		return nil, nil, fmt.Errorf("re-pin would change the lock's schema, release or rulebook (%d/%q/%d -> %d/%q/%d); use tartarus upgrade or amend",
			old.SchemaVersion, old.TartarusVersion, old.RulebookRev, lf.SchemaVersion, lf.TartarusVersion, lf.RulebookRev)
	}
	lf.DepRefresh = &DepRefresh{PrevLockDigest: old.LockDigest, Moved: moved}
	lf.CarryAmendments(old)
	st, err := LoadState(dir)
	if err != nil {
		return nil, nil, err
	}
	lockPath := filepath.Join(dir, LockFilename)
	oldLock, err := os.ReadFile(lockPath)
	if err != nil {
		return nil, nil, err
	}
	if err := WriteLock(dir, lf); err != nil {
		return nil, nil, restoreLock(lockPath, oldLock, err)
	}
	st.Amendments = append(st.Amendments, Amendment{
		Timestamp:  time.Now().UTC().Format(time.RFC3339),
		Reason:     DepRefreshReasonPrefix + strings.Join(moved, ", ") + ": " + strings.TrimSpace(reason),
		PrevDigest: old.LockDigest, NewDigest: lf.LockDigest, Mechanical: true, DepRefresh: true,
	})
	if err := SaveState(dir, st); err != nil {
		return nil, nil, restoreLock(lockPath, oldLock, err)
	}
	return lf, moved, nil
}

// restoreLock puts the old lock back after a failed re-pin and reports both
// failures if the restore fails too.
func restoreLock(lockPath string, oldLock []byte, cause error) error {
	if rerr := replaceLockFile(filepath.Dir(lockPath), oldLock); rerr != nil {
		return fmt.Errorf("%w; restoring the old lock also failed: %v (restore %s by hand)", cause, rerr, lockPath)
	}
	return fmt.Errorf("%w (old lock restored, nothing logged)", cause)
}

// amendmentChain reports whether the logged amendments lead from digest from
// to digest to: in log order, each step an amendment whose PrevDigest is the
// digest reached so far.
func amendmentChain(log []Amendment, from, to string) bool {
	cur := from
	for _, a := range log {
		if a.PrevDigest == cur && a.NewDigest != "" {
			cur = a.NewDigest
		}
	}
	return cur == to && from != to
}
