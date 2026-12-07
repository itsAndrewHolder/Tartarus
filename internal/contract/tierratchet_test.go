package contract

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

// cp412Manifest builds a manifest for the tier-ratchet tests. Only the fields
// CheckTierRatchet consults are meaningful; the rest keeps the value shaped
// like a real schema v2 manifest, stamped with the current version (never a
// literal, which internal/version's guard test forbids).
func cp412Manifest(name, compliance, triage, mode string) *Manifest {
	return &Manifest{
		SchemaVersion:   ManifestSchemaV2,
		TartarusVersion: version.Number,
		Name:            name,
		Mode:            mode,
		Triage:          triage,
		Compliance:      compliance,
		Purpose:         "Tier ratchet test slice (CP 4.12)",
		Env:             "hosted",
		Concurrency:     "pure",
		Memory:          "no_alloc",
	}
}

// cp412RawTier renders a .tartarus-tier.json body, so tests can tamper with
// individual fields and bypass the writer's invariants.
func cp412RawTier(schema int, slice, tier string, rank int) string {
	const stamp = "2026-12-05T09:00:00Z"
	return fmt.Sprintf(
		"{\"schema_version\":%d,\"slice\":%q,\"best_tier\":%q,\"best_rank\":%d,\"recorded_at\":%q,\"updated_at\":%q}\n",
		schema, slice, tier, rank, stamp, stamp)
}

func cp412Write(t *testing.T, dir, name, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
}

func cp412Read(t *testing.T, dir, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return string(data)
}

func cp412MustRecord(t *testing.T, dir, slice, tier string, at time.Time) *TierRatchet {
	t.Helper()
	tr, changed, err := RecordTierRatchet(dir, slice, tier, at)
	if err != nil {
		t.Fatalf("RecordTierRatchet(%s, %s, %s): %v", dir, slice, tier, err)
	}
	if !changed {
		t.Fatalf("RecordTierRatchet(%s) reported no change on a fresh/tightening record", tier)
	}
	return tr
}

// TestTierRatchetStrictnessTotalOrder pins that the sixteen tiers form a total
// order by strictness: sub-ranks inside each rung, ranks across rungs.
func TestTierRatchetStrictnessTotalOrder(t *testing.T) {
	// Strictest (most portable) first.
	chain := []string{
		CompliancePortable,
		ComplianceC89LP64,
		ComplianceC99Strict, ComplianceC11Strict, ComplianceC17Strict, ComplianceC23Strict,
		ComplianceGNU99Linux, ComplianceGNU11Kernel, ComplianceGNU11Linux, ComplianceGNU17Linux,
		ComplianceCxx17Strict, ComplianceCxx20Strict, ComplianceCxx23Strict,
		ComplianceGnuxx17Linux, ComplianceGnuxx20Linux, ComplianceGnuxx23Linux,
	}
	if len(chain) != len(ComplianceNames) {
		t.Fatalf("strictness chain has %d tiers, want %d", len(chain), len(ComplianceNames))
	}
	seen := make(map[string]bool, len(chain))
	for _, tier := range chain {
		if !ValidCompliance(tier) {
			t.Fatalf("%q is not one of the sixteen compliance tiers", tier)
		}
		if seen[tier] {
			t.Fatalf("%q appears twice in the strictness chain", tier)
		}
		seen[tier] = true
	}

	for i := range chain {
		ri, _ := TierRank(chain[i])
		for j := range chain {
			rj, _ := TierRank(chain[j])
			want := 0
			switch {
			case ri < rj:
				want = -1
			case ri > rj:
				want = 1
			}
			if got := CompareTierStrictness(chain[i], chain[j]); got != want {
				t.Fatalf("CompareTierStrictness(%s, %s) = %d, want %d", chain[i], chain[j], got, want)
			}
			if got, weak := CompareTierStrictness(chain[i], chain[j]), IsTierWeaker(chain[i], chain[j]); weak != (got > 0) {
				t.Fatalf("IsTierWeaker(%s, %s) = %v, want %v", chain[i], chain[j], weak, got > 0)
			}
		}
	}

	// Same-rung peers compare equal (0) and never trigger a tier regression.
	peerPairs := [][2]string{
		{ComplianceC99Strict, ComplianceC11Strict},
		{ComplianceC99Strict, ComplianceC17Strict},
		{ComplianceC99Strict, ComplianceC23Strict},
		{ComplianceC11Strict, ComplianceC23Strict},
		{ComplianceGNU99Linux, ComplianceGNU11Kernel},
		{ComplianceGNU11Kernel, ComplianceGNU11Linux},
		{ComplianceGNU11Linux, ComplianceGNU17Linux},
		{ComplianceCxx17Strict, ComplianceCxx20Strict},
		{ComplianceCxx20Strict, ComplianceCxx23Strict},
		{ComplianceGnuxx17Linux, ComplianceGnuxx20Linux},
		{ComplianceGnuxx20Linux, ComplianceGnuxx23Linux},
	}
	for _, p := range peerPairs {
		if c := CompareTierStrictness(p[0], p[1]); c != 0 {
			t.Errorf("CompareTierStrictness(%s, %s) = %d, want 0 (same rung peers)", p[0], p[1], c)
		}
		if IsTierWeaker(p[0], p[1]) || IsTierWeaker(p[1], p[0]) {
			t.Errorf("same-rung peers %s and %s must not regress each other", p[0], p[1])
		}
		r0, _ := TierRank(p[0])
		r1, _ := TierRank(p[1])
		if r0 != r1 {
			t.Errorf("%s and %s are meant to share a rung, got %d and %d", p[0], p[1], r0, r1)
		}
	}

	// Rung boundaries: rank decides before any sub-rank does.
	if c := CompareTierStrictness(ComplianceC23Strict, ComplianceGNU99Linux); c >= 0 {
		t.Errorf("c23_strict must be stricter than gnu99_linux (rank 2 < 3), got %d", c)
	}
	if c := CompareTierStrictness(ComplianceGNU17Linux, ComplianceCxx17Strict); c >= 0 {
		t.Errorf("gnu17_linux must be stricter than cxx17_strict (rank 3 < 4), got %d", c)
	}

	// No tier at all (empty, unknown, adopted, quarantine) is weaker than every
	// real tier, and a real tier never weakens an unknown record.
	for _, bad := range []string{"", "c90", modeAdopted, triageQuarantine} {
		if !IsTierWeaker(bad, CompliancePortable) {
			t.Errorf("IsTierWeaker(%q, portable) = false, want true", bad)
		}
		if IsTierWeaker(CompliancePortable, bad) {
			t.Errorf("IsTierWeaker(portable, %q) = true, want false", bad)
		}
		if c := CompareTierStrictness(bad, ComplianceGnuxx23Linux); c <= 0 {
			t.Errorf("CompareTierStrictness(%q, gnu++23_linux) = %d, want > 0", bad, c)
		}
		if IsTierWeaker(ComplianceC99Strict, bad) {
			t.Errorf("an unrecognised recorded tier %q must never be regressed", bad)
		}
	}
	// Equality is exact, not merely "not weaker".
	if c := CompareTierStrictness(ComplianceC17Strict, ComplianceC17Strict); c != 0 {
		t.Errorf("CompareTierStrictness(c17_strict, c17_strict) = %d, want 0", c)
	}
}

// TestRecordTierRatchetInitialIdempotentAndTighten covers the record lifecycle:
// first record, idempotent repeat (changed=false), and tightening.
func TestRecordTierRatchetInitialIdempotentAndTighten(t *testing.T) {
	dir := t.TempDir()
	t0 := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	t1 := t0.Add(2 * time.Hour)

	if TierRatchetExists(dir) {
		t.Fatal(".tartarus-tier.json must not exist yet")
	}
	// No record: any declaration is accepted and no file appears.
	if err := CheckTierRatchet(dir, cp412Manifest("demo", ComplianceC17Strict, "tartarus_core", ModeGreenfield)); err != nil {
		t.Fatalf("a missing tier ratchet must accept any declaration: %v", err)
	}
	if TierRatchetExists(dir) {
		t.Fatal("CheckTierRatchet must not create .tartarus-tier.json")
	}

	first := cp412MustRecord(t, dir, "demo", ComplianceC17Strict, t0)
	stamp0 := t0.Format(time.RFC3339)
	if first.SchemaVersion != TierRatchetSchema || first.Slice != "demo" ||
		first.BestTier != ComplianceC17Strict || first.BestRank != RankStrictC {
		t.Fatalf("unexpected first record: %+v", first)
	}
	if first.RecordedAt != stamp0 || first.UpdatedAt != stamp0 {
		t.Fatalf("first record stamps = %q/%q, want %q", first.RecordedAt, first.UpdatedAt, stamp0)
	}
	if !TierRatchetExists(dir) {
		t.Fatal("TierRatchetExists = false after a successful record")
	}
	disk, err := LoadTierRatchet(dir)
	if err != nil || disk == nil {
		t.Fatalf("LoadTierRatchet after record: %+v, %v", disk, err)
	}
	if *disk != *first {
		t.Fatalf("on-disk record %+v != returned record %+v", *disk, *first)
	}

	// Idempotent: the same tier changes nothing, not even UpdatedAt.
	same, changed, err := RecordTierRatchet(dir, "demo", ComplianceC17Strict, t1)
	if err != nil {
		t.Fatalf("idempotent record: %v", err)
	}
	if changed {
		t.Fatal("recording the already-recorded tier must report changed=false")
	}
	if same.UpdatedAt != stamp0 || same.RecordedAt != stamp0 || same.BestTier != ComplianceC17Strict {
		t.Fatalf("idempotent record mutated the ratchet: %+v", *same)
	}

	// Tightening: c17_strict -> c99_strict -> c89_lp64 -> portable.
	tighten := []struct {
		tier string
		rank int
	}{
		{ComplianceC99Strict, RankStrictC},
		{ComplianceC89LP64, RankC89LP64},
		{CompliancePortable, RankPortable},
	}
	prev := same
	for i, step := range tighten {
		now := t0.Add(time.Duration(i+3) * time.Hour)
		next, changed, err := RecordTierRatchet(dir, "demo", step.tier, now)
		if err != nil {
			t.Fatalf("tighten to %s: %v", step.tier, err)
		}
		if !changed {
			t.Fatalf("tightening to %s must report changed=true", step.tier)
		}
		if next.BestTier != step.tier || next.BestRank != step.rank {
			t.Fatalf("tighten to %s recorded %s/%d", step.tier, next.BestTier, next.BestRank)
		}
		if next.RecordedAt != stamp0 {
			t.Fatalf("tightening must preserve recorded_at, got %q want %q", next.RecordedAt, stamp0)
		}
		if next.UpdatedAt != now.Format(time.RFC3339) {
			t.Fatalf("tightening must stamp updated_at, got %q want %q", next.UpdatedAt, now.Format(time.RFC3339))
		}
		if prev.BestTier == next.BestTier && i > 0 {
			t.Fatalf("tighten to %s did not move the best tier", step.tier)
		}
		prev = next
	}

	// portable is the floor: repeating it is a permanent no-op.
	floor, changed, err := RecordTierRatchet(dir, "demo", CompliancePortable, t0.Add(48*time.Hour))
	if err != nil || changed {
		t.Fatalf("repeating portable: changed=%v err=%v, want false/nil", changed, err)
	}
	if floor.UpdatedAt != prev.UpdatedAt {
		t.Fatalf("repeating the floor tier moved updated_at: %q -> %q", prev.UpdatedAt, floor.UpdatedAt)
	}

	// Every tier is rejected as a record when it is not one of the sixteen.
	for _, bad := range []string{"", "c90", modeAdopted, triageQuarantine} {
		if _, _, err := RecordTierRatchet(t.TempDir(), "demo", bad, t0); err == nil {
			t.Errorf("RecordTierRatchet(%q) must be rejected", bad)
		}
	}
}

// TestRecordTierRatchetRefusesDowngrade proves the shrink-only rule: a weaker
// tier returns *TierRegressionError and never touches the file on disk.
func TestRecordTierRatchetRefusesDowngrade(t *testing.T) {
	now := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	cases := []struct {
		recorded, attempted    string
		recordedRank, wantRank int
	}{
		{CompliancePortable, ComplianceC99Strict, RankPortable, RankStrictC},
		{ComplianceC89LP64, ComplianceC99Strict, RankC89LP64, RankStrictC},
		{ComplianceC17Strict, ComplianceGNU11Linux, RankStrictC, RankGNUC},
		{ComplianceCxx17Strict, ComplianceGnuxx17Linux, RankStrictCX, RankGNUCX},
	}
	for _, c := range cases {
		t.Run(c.recorded+"_to_"+c.attempted, func(t *testing.T) {
			dir := t.TempDir()
			cp412MustRecord(t, dir, "demo", c.recorded, now)
			before, err := LoadTierRatchet(dir)
			if err != nil || before == nil {
				t.Fatalf("LoadTierRatchet: %+v, %v", before, err)
			}
			rawBefore := cp412Read(t, dir, TierRatchetFilename)

			next, changed, err := RecordTierRatchet(dir, "demo", c.attempted, now.Add(time.Hour))
			if err == nil {
				t.Fatalf("downgrade %s -> %s must be refused", c.recorded, c.attempted)
			}
			if changed || next != nil {
				t.Fatalf("refused downgrade must return (nil, false, err), got (%v, %v)", next, changed)
			}
			var reg *TierRegressionError
			if !errors.As(err, &reg) {
				t.Fatalf("downgrade error must be *TierRegressionError, got %T: %v", err, err)
			}
			if reg.RecordedTier != c.recorded || reg.RecordedRank != c.recordedRank {
				t.Errorf("recorded = %s/%d, want %s/%d", reg.RecordedTier, reg.RecordedRank, c.recorded, c.recordedRank)
			}
			if reg.DeclaredTier != c.attempted || reg.DeclaredRank != c.wantRank {
				t.Errorf("declared = %s/%d, want %s/%d", reg.DeclaredTier, reg.DeclaredRank, c.attempted, c.wantRank)
			}
			if reg.Slice != "demo" {
				t.Errorf("regression names slice %q, want demo", reg.Slice)
			}
			msg := err.Error()
			for _, want := range []string{TierRegressionRuleID, "demo", c.recorded, c.attempted} {
				if !strings.Contains(msg, want) {
					t.Errorf("error %q must name %q", msg, want)
				}
			}
			if after := cp412Read(t, dir, TierRatchetFilename); after != rawBefore {
				t.Fatalf("a refused downgrade must not rewrite the ratchet:\nbefore=%s\nafter =%s", rawBefore, after)
			}

			// The writer itself refuses a weaker record too (shrink-only guard).
			rank, _ := TierRank(c.attempted)
			weak := &TierRatchet{
				SchemaVersion: TierRatchetSchema,
				Slice:         "demo",
				BestTier:      c.attempted,
				BestRank:      rank,
				RecordedAt:    before.RecordedAt,
				UpdatedAt:     now.Format(time.RFC3339),
			}
			var wreg *TierRegressionError
			if werr := WriteTierRatchet(dir, weak); !errors.As(werr, &wreg) {
				t.Fatalf("WriteTierRatchet must refuse a weaker record with *TierRegressionError, got %T: %v", werr, werr)
			}
			if after := cp412Read(t, dir, TierRatchetFilename); after != rawBefore {
				t.Fatal("a refused WriteTierRatchet must not rewrite the ratchet")
			}
		})
	}
}

// TestWriteTierRatchetValidationAndAtomic covers input validation, the atomic
// temp-file write and the absence of leftover temp files.
func TestWriteTierRatchetValidationAndAtomic(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)

	bad := []struct {
		name string
		tr   *TierRatchet
	}{
		{"nil", nil},
		{"wrong_schema", &TierRatchet{SchemaVersion: 2, Slice: "demo", BestTier: ComplianceC99Strict, BestRank: RankStrictC}},
		{"off_ladder_tier", &TierRatchet{SchemaVersion: TierRatchetSchema, Slice: "demo", BestTier: "c90", BestRank: 0}},
		{"rank_mismatch", &TierRatchet{SchemaVersion: TierRatchetSchema, Slice: "demo", BestTier: ComplianceC99Strict, BestRank: 0}},
	}
	for _, b := range bad {
		if err := WriteTierRatchet(dir, b.tr); err == nil {
			t.Errorf("%s: WriteTierRatchet must reject %+v", b.name, b.tr)
		}
	}
	if TierRatchetExists(dir) {
		t.Fatal("rejected writes must not create .tartarus-tier.json")
	}

	stamp := now.Format(time.RFC3339)
	good := &TierRatchet{
		SchemaVersion: TierRatchetSchema,
		Slice:         "demo",
		BestTier:      ComplianceC11Strict,
		BestRank:      RankStrictC,
		RecordedAt:    stamp,
		UpdatedAt:     stamp,
	}
	if err := WriteTierRatchet(dir, good); err != nil {
		t.Fatalf("WriteTierRatchet: %v", err)
	}
	body := cp412Read(t, dir, TierRatchetFilename)
	if !strings.HasSuffix(body, "\n") {
		t.Error("tier ratchet must end with a trailing newline")
	}
	if !strings.Contains(body, "\n  \"best_tier\"") {
		t.Errorf("tier ratchet must be indented JSON, got:\n%s", body)
	}
	var round TierRatchet
	if err := json.Unmarshal([]byte(body), &round); err != nil {
		t.Fatalf("written ratchet is not valid JSON: %v", err)
	}
	if round != *good {
		t.Fatalf("round-trip = %+v, want %+v", round, *good)
	}
	leftovers, err := filepath.Glob(filepath.Join(dir, ".tartarus-tier-*.tmp"))
	if err != nil {
		t.Fatalf("glob temp files: %v", err)
	}
	if len(leftovers) != 0 {
		t.Fatalf("atomic write left temp files behind: %v", leftovers)
	}

	// A missing directory cannot be written into.
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	if err := WriteTierRatchet(missing, good); err == nil {
		t.Error("WriteTierRatchet into a missing directory must fail")
	}
}

// TestCheckTierRatchetWeakerManifest covers the manifest-facing check.
func TestCheckTierRatchetWeakerManifest(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	cp412MustRecord(t, dir, "demo", ComplianceC17Strict, now)

	ok := []string{ComplianceC23Strict, ComplianceC17Strict, ComplianceC11Strict, ComplianceC99Strict, ComplianceC89LP64, CompliancePortable, ""}
	for _, tier := range ok {
		if err := CheckTierRatchet(dir, cp412Manifest("demo", tier, "tartarus_core", ModeGreenfield)); err != nil {
			t.Errorf("declaring %q (>= recorded c17_strict) must pass, got %v", tier, err)
		}
	}

	for _, tier := range []string{ComplianceGNU99Linux, ComplianceGNU11Linux, ComplianceCxx17Strict, ComplianceGnuxx23Linux} {
		err := CheckTierRatchet(dir, cp412Manifest("demo", tier, "tartarus_core", ModeGreenfield))
		if err == nil {
			t.Fatalf("declaring %q weaker than c17_strict must fail with %s", tier, TierRegressionRuleID)
		}
		var reg *TierRegressionError
		if !errors.As(err, &reg) {
			t.Fatalf("%q: error must be *TierRegressionError, got %T: %v", tier, err, err)
		}
		if reg.RecordedTier != ComplianceC17Strict || reg.RecordedRank != RankStrictC {
			t.Errorf("%q: recorded = %s/%d, want c17_strict/%d", tier, reg.RecordedTier, reg.RecordedRank, RankStrictC)
		}
		if reg.DeclaredTier != tier {
			t.Errorf("%q: declared tier = %q", tier, reg.DeclaredTier)
		}
		if !strings.Contains(err.Error(), TierRegressionRuleID) {
			t.Errorf("%q: error %q must name %s", tier, err.Error(), TierRegressionRuleID)
		}
	}

	// With portable recorded, only portable (or omission) is acceptable.
	floorDir := t.TempDir()
	cp412MustRecord(t, floorDir, "demo", CompliancePortable, now)
	if err := CheckTierRatchet(floorDir, cp412Manifest("demo", "", "tartarus_core", ModeGreenfield)); err != nil {
		t.Errorf("omitted compliance means portable and must pass: %v", err)
	}
	if err := CheckTierRatchet(floorDir, cp412Manifest("demo", ComplianceC89LP64, "tartarus_core", ModeGreenfield)); err == nil {
		t.Errorf("c89_lp64 is weaker than the recorded portable tier and must fail")
	}
}

// TestCheckTierRatchetForfeitsTier covers the two states that cannot carry a
// tier at all: mode="adopted" and triage="foreign_quarantine".
func TestCheckTierRatchetForfeitsTier(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	cp412MustRecord(t, dir, "demo", ComplianceC11Strict, now)

	cases := []struct {
		name       string
		m          *Manifest
		declared   string
		wantReason string
	}{
		{
			name:       "adopted",
			m:          cp412Manifest("demo", "", "", ModeAdopted),
			declared:   modeAdopted,
			wantReason: "mode=adopted forfeits compliance tier",
		},
		{
			name:       "quarantine",
			m:          cp412Manifest("demo", "", triageQuarantine, ModeGreenfield),
			declared:   triageQuarantine,
			wantReason: "triage=foreign_quarantine forfeits compliance tier",
		},
	}
	for _, c := range cases {
		err := CheckTierRatchet(dir, c.m)
		if err == nil {
			t.Fatalf("%s: must fail with %s", c.name, TierRegressionRuleID)
		}
		var reg *TierRegressionError
		if !errors.As(err, &reg) {
			t.Fatalf("%s: error must be *TierRegressionError, got %T: %v", c.name, err, err)
		}
		if reg.DeclaredTier != c.declared {
			t.Errorf("%s: declared tier = %q, want %q", c.name, reg.DeclaredTier, c.declared)
		}
		if reg.DeclaredRank != 99 {
			t.Errorf("%s: declared rank = %d, want 99 (the tier is forfeited)", c.name, reg.DeclaredRank)
		}
		if reg.Reason != c.wantReason {
			t.Errorf("%s: reason = %q, want %q", c.name, reg.Reason, c.wantReason)
		}
		if reg.RecordedTier != ComplianceC11Strict || reg.RecordedRank != RankStrictC {
			t.Errorf("%s: recorded = %s/%d", c.name, reg.RecordedTier, reg.RecordedRank)
		}
		if !strings.Contains(err.Error(), TierRegressionRuleID) || !strings.Contains(err.Error(), "demo") {
			t.Errorf("%s: error %q must name the rule and the slice", c.name, err.Error())
		}
	}

	// An adopted manifest is fine when nothing has been recorded.
	if err := CheckTierRatchet(t.TempDir(), cp412Manifest("demo", "", "", ModeAdopted)); err != nil {
		t.Errorf("adopted mode with no recorded tier must pass: %v", err)
	}
}

// TestCheckTierRatchetCxxPortableDependency pins the U12 rule: a C++ slice that
// gains a portable dependency is not a T-TIER-REGRESSION, in either the ratchet
// or the firewall.
func TestCheckTierRatchetCxxPortableDependency(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	cp412MustRecord(t, dir, "cxxshim", ComplianceCxx17Strict, now)

	cxx := cp412Manifest("cxxshim", ComplianceCxx17Strict, "tartarus_core", ModeGreenfield)
	portableDep := cp412Manifest("cxxshim_portable", CompliancePortable, "tartarus_core", ModeGreenfield)

	// Keeping the recorded tier after extracting a portable sibling is fine.
	if err := CheckTierRatchet(dir, cxx); err != nil {
		t.Fatalf("a C++ slice keeping its recorded tier must not regress with %s: %v", TierRegressionRuleID, err)
	}
	// The new portable edge is legal: the dependency is more portable.
	if edges := CheckDepEdge(cxx, portableDep); len(edges) != 0 {
		t.Fatalf("cxx17_strict -> portable must be a legal edge, got %v", edges)
	}
	if edges := CheckDepEdge(portableDep, cxx); len(edges) == 0 {
		t.Fatal("portable -> cxx17_strict must still breach the dependency firewall")
	}
	// Deps do not move the recorded tier either: it is still cxx17_strict.
	tr, err := LoadTierRatchet(dir)
	if err != nil || tr == nil {
		t.Fatalf("LoadTierRatchet: %+v, %v", tr, err)
	}
	if tr.BestTier != ComplianceCxx17Strict || tr.BestRank != RankStrictCX {
		t.Fatalf("recorded tier moved to %s/%d", tr.BestTier, tr.BestRank)
	}
	// Declaring the GNU C++ rung instead is a genuine regression.
	err = CheckTierRatchet(dir, cp412Manifest("cxxshim", ComplianceGnuxx17Linux, "tartarus_core", ModeGreenfield))
	var reg *TierRegressionError
	if !errors.As(err, &reg) {
		t.Fatalf("gnu++17_linux after cxx17_strict must be *TierRegressionError, got %T: %v", err, err)
	}
	// Tightening to portable is allowed, and portable stays stricter than C++.
	if _, _, err := RecordTierRatchet(dir, "cxxshim", CompliancePortable, now.Add(time.Hour)); err != nil {
		t.Fatalf("cxx17_strict -> portable must be allowed: %v", err)
	}
	if !IsTierWeaker(ComplianceCxx17Strict, CompliancePortable) {
		t.Error("cxx17_strict must be weaker than portable")
	}
}

// TestLoadTierRatchetRejectsTampering covers every hardening path of the loader
// and of CheckTierRatchet's symlink refusal.
func TestLoadTierRatchetRejectsTampering(t *testing.T) {
	t.Run("missing", func(t *testing.T) {
		dir := t.TempDir()
		tr, err := LoadTierRatchet(dir)
		if tr != nil || err != nil {
			t.Fatalf("missing ratchet must load as (nil, nil), got %+v, %v", tr, err)
		}
		if TierRatchetExists(dir) {
			t.Error("TierRatchetExists = true for an empty directory")
		}
		if err := CheckTierRatchet(dir, cp412Manifest("demo", CompliancePortable, "tartarus_core", ModeGreenfield)); err != nil {
			t.Errorf("missing ratchet must not fail a check: %v", err)
		}
	})

	t.Run("tampered_rank", func(t *testing.T) {
		dir := t.TempDir()
		cp412Write(t, dir, TierRatchetFilename, cp412RawTier(TierRatchetSchema, "demo", ComplianceC99Strict, RankPortable))
		tr, err := LoadTierRatchet(dir)
		if err == nil || !strings.Contains(err.Error(), "best_rank") {
			t.Fatalf("tampered best_rank must be rejected naming best_rank, got %+v, %v", tr, err)
		}
		if tr != nil {
			t.Errorf("rejected ratchet must be nil, got %+v", tr)
		}
		if err := CheckTierRatchet(dir, cp412Manifest("demo", ComplianceC99Strict, "tartarus_core", ModeGreenfield)); err == nil {
			t.Error("CheckTierRatchet must propagate the tampered-rank error")
		}
	})

	t.Run("invalid_json", func(t *testing.T) {
		dir := t.TempDir()
		cp412Write(t, dir, TierRatchetFilename, "{\"schema_version\": 1,\n")
		if _, err := LoadTierRatchet(dir); err == nil || !strings.Contains(err.Error(), "parse") {
			t.Fatalf("invalid JSON must be rejected, got %v", err)
		}
	})

	t.Run("wrong_schema", func(t *testing.T) {
		dir := t.TempDir()
		cp412Write(t, dir, TierRatchetFilename, cp412RawTier(2, "demo", ComplianceC99Strict, RankStrictC))
		if _, err := LoadTierRatchet(dir); err == nil || !strings.Contains(err.Error(), "schema_version") {
			t.Fatalf("wrong schema_version must be rejected, got %v", err)
		}
	})

	t.Run("off_ladder_tier", func(t *testing.T) {
		dir := t.TempDir()
		cp412Write(t, dir, TierRatchetFilename, cp412RawTier(TierRatchetSchema, "demo", "c90", 0))
		if _, err := LoadTierRatchet(dir); err == nil || !strings.Contains(err.Error(), "best_tier") {
			t.Fatalf("off-ladder best_tier must be rejected, got %v", err)
		}
	})

	t.Run("oversize", func(t *testing.T) {
		dir := t.TempDir()
		cp412Write(t, dir, TierRatchetFilename, strings.Repeat(" ", maxTierRatchetBytes+1))
		if _, err := LoadTierRatchet(dir); err == nil || !strings.Contains(err.Error(), "exceeds") {
			t.Fatalf("oversize ratchet must be rejected, got %v", err)
		}
	})

	t.Run("symlink", func(t *testing.T) {
		dir := t.TempDir()
		elsewhere := filepath.Join(t.TempDir(), "elsewhere.json")
		cp412Write(t, filepath.Dir(elsewhere), filepath.Base(elsewhere), cp412RawTier(TierRatchetSchema, "demo", ComplianceC99Strict, RankStrictC))
		if err := os.Symlink(elsewhere, filepath.Join(dir, TierRatchetFilename)); err != nil {
			t.Fatalf("symlink: %v", err)
		}
		if TierRatchetExists(dir) {
			t.Error("TierRatchetExists must be false for a symlink")
		}
		if _, err := LoadTierRatchet(dir); err == nil || !strings.Contains(err.Error(), "symlink") {
			t.Fatalf("a symlinked ratchet must be rejected, got %v", err)
		}
		m := cp412Manifest("demo", CompliancePortable, "tartarus_core", ModeGreenfield)
		if err := CheckTierRatchet(dir, m); err == nil || !strings.Contains(err.Error(), "symlink") {
			t.Fatalf("CheckTierRatchet must never silently ignore a symlinked ratchet, got %v", err)
		}
		good := &TierRatchet{
			SchemaVersion: TierRatchetSchema, Slice: "demo", BestTier: CompliancePortable,
			BestRank: RankPortable, RecordedAt: "2026-12-05T09:00:00Z", UpdatedAt: "2026-12-05T09:00:00Z",
		}
		if err := WriteTierRatchet(dir, good); err == nil || !strings.Contains(err.Error(), "symlink") {
			t.Fatalf("WriteTierRatchet must refuse to replace a symlink, got %v", err)
		}
	})

	t.Run("directory", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.Mkdir(filepath.Join(dir, TierRatchetFilename), 0o755); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if TierRatchetExists(dir) {
			t.Error("TierRatchetExists must be false for a directory")
		}
		if _, err := LoadTierRatchet(dir); err == nil || !strings.Contains(err.Error(), "regular file") {
			t.Fatalf("a directory in place of the ratchet must be rejected, got %v", err)
		}
		if err := CheckTierRatchet(dir, cp412Manifest("demo", CompliancePortable, "tartarus_core", ModeGreenfield)); err == nil {
			t.Error("CheckTierRatchet must reject a directory named .tartarus-tier.json")
		}
	})
}

// TestCheckTierRatchetSliceMismatch keeps one record from licensing another
// slice's tier.
func TestCheckTierRatchetSliceMismatch(t *testing.T) {
	dir := t.TempDir()
	now := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	cp412MustRecord(t, dir, "alpha", ComplianceC99Strict, now)
	rawBefore := cp412Read(t, dir, TierRatchetFilename)

	err := CheckTierRatchet(dir, cp412Manifest("beta", ComplianceC99Strict, "tartarus_core", ModeGreenfield))
	var reg *TierRegressionError
	if !errors.As(err, &reg) || !strings.Contains(err.Error(), "alpha") || !strings.Contains(err.Error(), "beta") {
		t.Fatalf("slice mismatch must return *TierRegressionError naming both slices, got %T: %v", err, err)
	}
	if ManifestRuleID(err) != TierRegressionRuleID {
		t.Fatalf("ManifestRuleID(slice mismatch) = %q, want %q", ManifestRuleID(err), TierRegressionRuleID)
	}

	_, _, err = RecordTierRatchet(dir, "beta", CompliancePortable, now)
	if err == nil || !strings.Contains(err.Error(), "belongs to slice") {
		t.Fatalf("recording another slice must fail, got %v", err)
	}
	if cp412Read(t, dir, TierRatchetFilename) != rawBefore {
		t.Fatal("a rejected record must not rewrite the ratchet")
	}

	other := &TierRatchet{
		SchemaVersion: TierRatchetSchema, Slice: "beta", BestTier: CompliancePortable,
		BestRank: RankPortable, RecordedAt: "2026-12-05T09:00:00Z", UpdatedAt: "2026-12-05T09:00:00Z",
	}
	if err := WriteTierRatchet(dir, other); err == nil || !strings.Contains(err.Error(), "per slice") {
		t.Fatalf("WriteTierRatchet must refuse another slice's record, got %v", err)
	}

	// An unnamed recorded slice is adopted by the first manifest that checks it.
	anonDir := t.TempDir()
	cp412MustRecord(t, anonDir, "", ComplianceC99Strict, now)
	if err := CheckTierRatchet(anonDir, cp412Manifest("gamma", ComplianceC99Strict, "tartarus_core", ModeGreenfield)); err != nil {
		t.Fatalf("an unnamed record must not mismatch: %v", err)
	}
}

// TestLoadManifestEnforcesTierRatchet verifies the end-to-end integration path
// from LoadManifest through ManifestRuleID on testdata/migrate_c99_weaker.
func TestLoadManifestEnforcesTierRatchet(t *testing.T) {
	weakerDir := filepath.Join("..", "..", "testdata", "migrate_c99_weaker")
	_, err := LoadManifest(weakerDir)
	if err == nil {
		t.Fatalf("LoadManifest(%s) succeeded, want %s", weakerDir, TierRegressionRuleID)
	}
	var reg *TierRegressionError
	if !errors.As(err, &reg) {
		t.Fatalf("LoadManifest error = %T (%v), want *TierRegressionError", err, err)
	}
	if got := ManifestRuleID(err); got != TierRegressionRuleID {
		t.Fatalf("ManifestRuleID = %q, want %q", got, TierRegressionRuleID)
	}
}
