package contract

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// ---------------------------------------------------------------------------
// CP 4.12 (D13): shrink-only per-slice compliance-tier ratchet.
//
// .tartarus-tier.json records the strictest (most portable) tier a slice has
// ever honestly reached. Like the brownfield debt ratchet in ratchet.go the
// record only ever tightens: a manifest that declares a weaker tier than the
// recorded best tier fails T-TIER-REGRESSION. Ranks come from tiers.go so
// audit --tiers (8.42), the dependency firewall in tiers.go and this ratchet
// can never drift apart.
// ---------------------------------------------------------------------------

const (
	// TierRatchetFilename is the per-slice tier record written next to
	// tartarus.json and read by CheckTierRatchet.
	TierRatchetFilename = ".tartarus-tier.json"

	// TierRatchetSchema is the only supported .tartarus-tier.json schema.
	TierRatchetSchema = 1

	// maxTierRatchetBytes bounds .tartarus-tier.json reads against DoS (a
	// symlink or a giant file inside an untrusted slice).
	maxTierRatchetBytes = 1 << 20

	// TierRegressionRuleID is the rule a weaker declaration fails with.
	TierRegressionRuleID = "T-TIER-REGRESSION"

	// forfeitedTierRank is reported for declarations that carry no tier at all
	// (mode="adopted", triage="foreign_quarantine"): worse than any real rung,
	// because no ladder position is claimed.
	forfeitedTierRank = 99
)

// TierRatchet is the on-disk record of the best tier a slice has reached.
// RecordedAt is the first time the tier was recorded and is preserved on every
// tighten; UpdatedAt moves with each successful tighten.
type TierRatchet struct {
	SchemaVersion int    `json:"schema_version"`
	Slice         string `json:"slice"`
	BestTier      string `json:"best_tier"`
	BestRank      int    `json:"best_rank"`
	RecordedAt    string `json:"recorded_at"`
	UpdatedAt     string `json:"updated_at"`
}

// TierRegressionError reports a declaration weaker than the recorded best tier
// (T-TIER-REGRESSION). DeclaredTier may be a non-tier state ("adopted",
// "foreign_quarantine") that forfeits the tier entirely.
type TierRegressionError struct {
	Slice        string
	RecordedTier string
	RecordedRank int
	DeclaredTier string
	DeclaredRank int
	Reason       string
}

func (e *TierRegressionError) Error() string {
	slice := e.Slice
	if slice == "" {
		slice = "<unknown>"
	}
	reason := e.Reason
	if reason == "" {
		reason = "the recorded best tier is shrink-only and may never get less strict"
	}
	return fmt.Sprintf("%s: slice %q recorded best tier %q (rank %d) but declares tier %q (rank %d): %s; restore the recorded tier or keep migrating toward it",
		TierRegressionRuleID, slice, e.RecordedTier, e.RecordedRank, e.DeclaredTier, e.DeclaredRank, reason)
}

// CompareTierStrictness orders compliance tiers by their canonical portability
// ladder rank from tiers.go (RankPortable 0 < RankC89LP64 1 < RankStrictC 2 <
// RankGNUC 3 < RankStrictCX 4 < RankGNUCX 5): it returns <0 when a is strictly
// more portable than b, 0 when they share the same rung (peers), and >0 when a
// is weaker than b. An unknown, empty, "adopted" or "foreign_quarantine" name
// is weaker than every real tier.
func CompareTierStrictness(a, b string) int {
	ar, aok := TierRank(a)
	br, bok := TierRank(b)
	switch {
	case aok && !bok:
		return -1
	case !aok && bok:
		return 1
	case !aok && !bok:
		return 0
	}
	switch {
	case ar < br:
		return -1
	case ar > br:
		return 1
	default:
		return 0
	}
}

// IsTierWeaker reports whether candidate is a tier regression against recorded:
// it is weaker when it sits on a higher (less portable) rung of the ladder, or
// when it is not a tier at all (empty, unknown, "adopted", "foreign_quarantine")
// while recorded is one. An unrecognised recorded tier can never be regressed.
func IsTierWeaker(candidate, recorded string) bool {
	if _, ok := TierRank(recorded); !ok {
		return false
	}
	return CompareTierStrictness(candidate, recorded) > 0
}

// TierRatchetExists reports whether .tartarus-tier.json exists inside dir as a
// regular file; symlinks and directories do not count.
func TierRatchetExists(dir string) bool {
	info, err := os.Lstat(filepath.Join(dir, TierRatchetFilename))
	return err == nil && info.Mode().IsRegular()
}

// LoadTierRatchet reads .tartarus-tier.json from dir. It returns (nil, nil)
// when the record has not been created yet. Symlinks, non-regular files,
// oversized files, malformed JSON, an unsupported schema, an off-ladder
// best_tier and a best_rank that disagrees with the ladder are all rejected.
func LoadTierRatchet(dir string) (*TierRatchet, error) {
	path := filepath.Join(dir, TierRatchetFilename)
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("invalid %s: must not be a symlink", TierRatchetFilename)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("invalid %s: must be a regular file", TierRatchetFilename)
	}
	if info.Size() > maxTierRatchetBytes {
		return nil, fmt.Errorf("invalid %s: file exceeds %d byte limit", TierRatchetFilename, maxTierRatchetBytes)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxTierRatchetBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxTierRatchetBytes {
		return nil, fmt.Errorf("invalid %s: file exceeds %d byte limit", TierRatchetFilename, maxTierRatchetBytes)
	}
	var tr TierRatchet
	if err := json.Unmarshal(data, &tr); err != nil {
		return nil, fmt.Errorf("parse %s: %w", TierRatchetFilename, err)
	}
	if tr.SchemaVersion != TierRatchetSchema {
		return nil, fmt.Errorf("unsupported tier ratchet schema_version %d (want %d)", tr.SchemaVersion, TierRatchetSchema)
	}
	if !ValidCompliance(tr.BestTier) {
		return nil, fmt.Errorf("invalid %s: best_tier %q is not one of the sixteen compliance tiers", TierRatchetFilename, tr.BestTier)
	}
	rank, _ := TierRank(tr.BestTier)
	if tr.BestRank != rank {
		return nil, fmt.Errorf("invalid %s: best_rank %d does not match ladder rank %d of best_tier %q (tampered record)", TierRatchetFilename, tr.BestRank, rank, tr.BestTier)
	}
	return &tr, nil
}

// tierRatchetSliceName prefers the manifest's name and falls back to the
// recorded one, so diagnostics always name a slice.
func tierRatchetSliceName(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// validateTierRatchet checks the invariants every write must satisfy.
func validateTierRatchet(tr *TierRatchet) (int, error) {
	if tr == nil {
		return 0, fmt.Errorf("invalid %s: nil tier ratchet", TierRatchetFilename)
	}
	if tr.SchemaVersion != TierRatchetSchema {
		return 0, fmt.Errorf("refusing to write %s with unsupported schema_version %d (want %d)",
			TierRatchetFilename, tr.SchemaVersion, TierRatchetSchema)
	}
	if !ValidCompliance(tr.BestTier) {
		return 0, fmt.Errorf("refusing to write %s with off-ladder best_tier %q", TierRatchetFilename, tr.BestTier)
	}
	rank, _ := TierRank(tr.BestTier)
	if tr.BestRank != rank {
		return 0, fmt.Errorf("refusing to write %s: best_rank %d does not match ladder rank %d of best_tier %q",
			TierRatchetFilename, tr.BestRank, rank, tr.BestTier)
	}
	return rank, nil
}

// WriteTierRatchet atomically persists .tartarus-tier.json inside dir. The
// write is shrink-only: an existing record may be tightened or repeated but
// never loosened, and a record for a different slice is never overwritten.
// A weaker record returns *TierRegressionError and leaves the file untouched.
func WriteTierRatchet(dir string, tr *TierRatchet) error {
	if _, err := validateTierRatchet(tr); err != nil {
		return err
	}

	dest := filepath.Join(dir, TierRatchetFilename)
	if info, lerr := os.Lstat(dest); lerr == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("invalid %s: refusing to replace a symlink", TierRatchetFilename)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("invalid %s: must be a regular file", TierRatchetFilename)
		}
	}

	if TierRatchetExists(dir) {
		cur, err := LoadTierRatchet(dir)
		if err != nil {
			return err
		}
		if cur != nil {
			if cur.Slice != "" && tr.Slice != "" && cur.Slice != tr.Slice {
				return fmt.Errorf("refusing to overwrite %s for slice %q with a record for slice %q: the tier ratchet is per slice",
					TierRatchetFilename, cur.Slice, tr.Slice)
			}
			if IsTierWeaker(tr.BestTier, cur.BestTier) {
				return &TierRegressionError{
					Slice:        tierRatchetSliceName(tr.Slice, cur.Slice),
					RecordedTier: cur.BestTier,
					RecordedRank: cur.BestRank,
					DeclaredTier: tr.BestTier,
					DeclaredRank: tr.BestRank,
					Reason:       "the tier ratchet is shrink-only: a recorded best tier may never be replaced by a weaker one",
				}
			}
		}
	}

	data, err := json.MarshalIndent(tr, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(dir, ".tartarus-tier-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Chmod(0o644); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, dest); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if d, derr := os.Open(dir); derr == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

// RecordTierRatchet records tier as the slice's best tier, tightening an
// existing record and never loosening it. It returns the stored record and
// whether anything changed: a repeat of the recorded tier is a no-op that
// leaves UpdatedAt alone. A weaker tier returns *TierRegressionError and
// writes nothing.
func RecordTierRatchet(dir, sliceName, tier string, now time.Time) (*TierRatchet, bool, error) {
	if !ValidCompliance(tier) {
		return nil, false, fmt.Errorf("invalid compliance tier %q: must be one of the sixteen tiers", tier)
	}
	stamp := now.UTC().Format(time.RFC3339)

	if !TierRatchetExists(dir) {
		next := &TierRatchet{
			SchemaVersion: TierRatchetSchema,
			Slice:         sliceName,
			BestTier:      tier,
			RecordedAt:    stamp,
			UpdatedAt:     stamp,
		}
		next.BestRank, _ = TierRank(tier)
		if err := WriteTierRatchet(dir, next); err != nil {
			return nil, false, err
		}
		return next, true, nil
	}

	cur, err := LoadTierRatchet(dir)
	if err != nil {
		return nil, false, err
	}
	if cur == nil {
		// The record vanished between the existence check and the load.
		next := &TierRatchet{
			SchemaVersion: TierRatchetSchema,
			Slice:         sliceName,
			BestTier:      tier,
			RecordedAt:    stamp,
			UpdatedAt:     stamp,
		}
		next.BestRank, _ = TierRank(tier)
		if err := WriteTierRatchet(dir, next); err != nil {
			return nil, false, err
		}
		return next, true, nil
	}
	if cur.Slice != "" && sliceName != "" && cur.Slice != sliceName {
		return nil, false, fmt.Errorf("tier ratchet in %s belongs to slice %q, not %q", dir, cur.Slice, sliceName)
	}
	if IsTierWeaker(tier, cur.BestTier) {
		rank, _ := TierRank(tier)
		return nil, false, &TierRegressionError{
			Slice:        tierRatchetSliceName(sliceName, cur.Slice),
			RecordedTier: cur.BestTier,
			RecordedRank: cur.BestRank,
			DeclaredTier: tier,
			DeclaredRank: rank,
			Reason:       "the tier ratchet is shrink-only: record a tier at least as strict as the recorded best tier",
		}
	}
	if tier == cur.BestTier {
		return cur, false, nil
	}

	next := *cur
	next.BestTier = tier
	next.BestRank, _ = TierRank(tier)
	next.UpdatedAt = stamp
	next.RecordedAt = cur.RecordedAt
	if next.RecordedAt == "" {
		next.RecordedAt = stamp
	}
	if err := WriteTierRatchet(dir, &next); err != nil {
		return nil, false, err
	}
	return &next, true, nil
}

// CheckTierRatchet enforces the recorded tier against a manifest: declaring a
// weaker tier than the recorded best tier fails with T-TIER-REGRESSION, and so
// does any state that forfeits the tier entirely (mode="adopted",
// triage="foreign_quarantine"). A symlinked .tartarus-tier.json is an error,
// never silently ignored; a missing record is fine (nothing has been recorded).
func CheckTierRatchet(dir string, m *Manifest) error {
	if info, err := os.Lstat(filepath.Join(dir, TierRatchetFilename)); err == nil && !info.Mode().IsRegular() {
		return fmt.Errorf("invalid %s in %s: must be a regular file, not a %s (refusing to follow it)",
			TierRatchetFilename, dir, modeKind(info.Mode()))
	}
	if !TierRatchetExists(dir) {
		return nil
	}
	tr, err := LoadTierRatchet(dir)
	if err != nil {
		return err
	}
	if tr == nil {
		return nil
	}

	var name string
	if m != nil {
		name = m.Name
	}
	if tr.Slice != "" && name != "" && tr.Slice != name {
		declared := m.EffectiveCompliance()
		dr, ok := TierRank(declared)
		if !ok {
			dr = forfeitedTierRank
		}
		return &TierRegressionError{
			Slice:        name,
			RecordedTier: tr.BestTier,
			RecordedRank: tr.BestRank,
			DeclaredTier: declared,
			DeclaredRank: dr,
			Reason:       fmt.Sprintf("tier ratchet in %s belongs to slice %q, not %q", dir, tr.Slice, name),
		}
	}
	if m == nil {
		return nil
	}
	slice := tierRatchetSliceName(name, tr.Slice)

	if m.IsAdopted() {
		return &TierRegressionError{
			Slice:        slice,
			RecordedTier: tr.BestTier,
			RecordedRank: tr.BestRank,
			DeclaredTier: modeAdopted,
			DeclaredRank: forfeitedTierRank,
			Reason:       "mode=adopted forfeits compliance tier",
		}
	}
	if m.Triage == triageQuarantine {
		return &TierRegressionError{
			Slice:        slice,
			RecordedTier: tr.BestTier,
			RecordedRank: tr.BestRank,
			DeclaredTier: triageQuarantine,
			DeclaredRank: forfeitedTierRank,
			Reason:       "triage=foreign_quarantine forfeits compliance tier",
		}
	}

	declared := m.EffectiveCompliance()
	if IsTierWeaker(declared, tr.BestTier) {
		rank, ok := TierRank(declared)
		if !ok {
			rank = forfeitedTierRank
		}
		return &TierRegressionError{
			Slice:        slice,
			RecordedTier: tr.BestTier,
			RecordedRank: tr.BestRank,
			DeclaredTier: declared,
			DeclaredRank: rank,
			Reason:       "the declared compliance tier is weaker than the recorded best tier",
		}
	}
	return nil
}

// modeKind names a non-regular file mode for the symlink/non-regular error.
func modeKind(mode os.FileMode) string {
	switch {
	case mode&os.ModeSymlink != 0:
		return "symlink"
	case mode.IsDir():
		return "directory"
	case mode&os.ModeNamedPipe != 0:
		return "named pipe"
	default:
		return "non-regular file"
	}
}
