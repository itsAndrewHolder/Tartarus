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
		_ = os.WriteFile(lockPath, oldLock, 0o644)
		return nil, err
	}
	st.Amendments = append(st.Amendments, Amendment{
		Timestamp: time.Now().UTC().Format(time.RFC3339), Reason: reason,
		PrevDigest: old.LockDigest, NewDigest: lf.LockDigest, Mechanical: true,
	})
	if err := SaveState(dir, st); err != nil {
		_ = os.WriteFile(lockPath, oldLock, 0o644)
		return nil, err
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
