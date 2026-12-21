package audit

// Contract-lock report (CP 8.19, Q39): `tartarus audit <path> --locks` states,
// for every slice under path, whether its Layer 0 lock verifies (with the rule
// check would report when it does not), whether its dependencies' locks
// verify, and whether its review attestation (CP 2.17) is fresh. The summary
// carries the zero-deviation claim: Tier 0 has no deviation mechanism (the
// manifest loader refuses one), and suppression markers are counted.

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
)

// Attestation states of a slice's .tartarus-review.json.
const (
	AttestFresh   = "fresh"   // present, pinned by the lock, covers the current sources
	AttestStale   = "stale"   // edited after the lock, not yet locked, or covering changed sources
	AttestMissing = "missing" // the lock pins an attestation but the file is gone
	AttestAbsent  = "absent"  // the slice has none and the lock pins none
)

// Lock states of a slice.
const (
	LockValid   = "valid"
	LockDrift   = "drift"
	LockMissing = "missing"
)

// LockEntry is one slice's row of the lock report.
type LockEntry struct {
	Slice      string   `json:"slice"`
	Dir        string   `json:"dir"`
	Lock       string   `json:"lock"`
	LockValid  bool     `json:"lock_valid"`
	DriftRules []string `json:"drift_rules"`
	Detail     []string `json:"detail,omitempty"`
	// Attestation is fresh, stale, missing or absent; StaleDirectives names
	// the directives whose recorded evidence no longer covers the sources.
	Attestation     string   `json:"attestation"`
	StaleDirectives []string `json:"stale_directives,omitempty"`
	Suppressions    int      `json:"suppressions"`
}

// LocksSummary totals the report. Deviations is always 0: Tier 0 has no
// deviation mechanism, and a manifest that declares one is refused by the
// loader (its slice is listed with T-L0-DEVIATION-FORBIDDEN, never counted as
// an accepted deviation).
type LocksSummary struct {
	Slices       int            `json:"slices"`
	LockValid    int            `json:"lock_valid"`
	LockInvalid  int            `json:"lock_invalid"`
	Attestations map[string]int `json:"attestations"`
	Deviations   int            `json:"deviations"`
	Suppressions int            `json:"suppressions"`
}

// LocksReport is the --locks payload.
type LocksReport struct {
	Schema  int          `json:"schema"`
	Target  string       `json:"target"`
	Status  string       `json:"status"`
	Locks   []LockEntry  `json:"locks"`
	Summary LocksSummary `json:"summary"`
	// Limitations (CP 9.6) are the stated gaps every audit report prints.
	Limitations []string `json:"limitations"`
}

// LocksInputs are the report's inputs. CountSuppressions returns the Tier 0
// suppression markers of one slice (gates.CountSuppressions; injected so this
// package does not depend on the gate runner).
type LocksInputs struct {
	Target            string
	CountSuppressions func(dir string, m *contract.Manifest) int
}

// BuildLocks walks Target for slices (directories holding tartarus.json; the
// walk does not descend into a slice or a hidden directory) and reports each.
// A Target that is itself a slice reports that slice alone.
func BuildLocks(in LocksInputs) (*LocksReport, error) {
	dirs, err := sliceDirs(in.Target)
	if err != nil {
		return nil, err
	}
	r := &LocksReport{Schema: 1, Target: in.Target, Status: "pass", Locks: []LockEntry{},
		Summary: LocksSummary{Attestations: map[string]int{
			AttestFresh: 0, AttestStale: 0, AttestMissing: 0, AttestAbsent: 0}},
		Limitations: Limitations()}
	for _, dir := range dirs {
		e := lockEntry(dir, in.CountSuppressions)
		r.Locks = append(r.Locks, e)
		r.Summary.Slices++
		if e.LockValid {
			r.Summary.LockValid++
		} else {
			r.Summary.LockInvalid++
		}
		r.Summary.Attestations[e.Attestation]++
		r.Summary.Suppressions += e.Suppressions
		if !e.LockValid || e.Attestation == AttestStale || e.Attestation == AttestMissing || e.Suppressions > 0 {
			r.Status = "fail"
		}
	}
	if len(dirs) == 0 {
		r.Status = "fail"
	}
	return r, nil
}

// sliceDirs returns the slice directories under target, sorted.
func sliceDirs(target string) ([]string, error) {
	info, err := os.Stat(target)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", target)
	}
	var out []string
	err = filepath.WalkDir(target, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if !d.IsDir() {
			return nil
		}
		if p != target && strings.HasPrefix(d.Name(), ".") {
			return filepath.SkipDir
		}
		if _, err := os.Stat(filepath.Join(p, contract.ManifestFilename)); err == nil {
			out = append(out, p)
			return filepath.SkipDir
		}
		return nil
	})
	sort.Strings(out)
	return out, err
}

// lockEntry reports one slice.
func lockEntry(dir string, countSuppressions func(string, *contract.Manifest) int) LockEntry {
	e := LockEntry{Slice: filepath.Base(dir), Dir: filepath.ToSlash(dir), Lock: LockValid, LockValid: true,
		DriftRules: []string{}, Attestation: AttestAbsent}
	fail := func(lock, rule string, err error) {
		e.LockValid = false
		if e.Lock == LockValid {
			e.Lock = lock
		}
		if !contains(e.DriftRules, rule) {
			e.DriftRules = append(e.DriftRules, rule)
		}
		e.Detail = append(e.Detail, err.Error())
	}
	m, err := contract.LoadManifest(dir)
	if err != nil {
		rule := contract.ManifestRuleID(err)
		if rule == "" {
			rule = "T-L0-MANIFEST"
		}
		fail(LockDrift, rule, err)
		e.Attestation = attestationWithoutManifest(dir)
		return e
	}
	e.Slice = m.Name
	// The order check --phase verify uses: dependency and spill-dependency
	// locks first (resolveHostCheckMounts), then the slice's own lock
	// (VerifyLock). A later check still runs so the report lists every
	// problem; the first rule is the one check would stop on.
	depRules(dir, m, func(rule string, err error) { fail(LockDrift, rule, err) })
	lf, lerr := contract.LoadLock(dir)
	if lerr != nil && os.IsNotExist(lerr) {
		fail(LockMissing, "T-L0-CONTRACT-DRIFT", fmt.Errorf("missing %s: run 'tartarus check --phase contract' first", contract.LockFilename))
	} else if err := contract.VerifyLock(dir, m); err != nil {
		fail(LockDrift, lockRuleID(err), err)
	}
	if lerr != nil {
		lf = nil
	}
	e.Attestation, e.StaleDirectives = attestation(dir, m, lf)
	if countSuppressions != nil && m.EffectiveCompliance() == contract.CompliancePortable {
		e.Suppressions = countSuppressions(dir, m)
	}
	return e
}

// lockRuleID names a VerifyLock failure the way check's verifyLockDiagnostic
// does: a review attestation drift carries its own rule; anything else,
// including a corrupt lock and a dependency pin that no longer matches, is
// contract drift.
func lockRuleID(err error) string {
	var rde *contract.ReviewDriftError
	if errors.As(err, &rde) {
		if rde.RuleID != "" {
			return rde.RuleID
		}
		return contract.ReviewDriftRuleID
	}
	return "T-L0-CONTRACT-DRIFT"
}

// depRules reports the dependency failures check --phase verify reports
// before it looks at the lock (resolveHostDepMounts, resolveHostCheckMounts):
// tier contagion per edge, a cycle, an unresolvable dependency, a dependency
// whose own lock is missing or drifted, and the same for spill.deps.
func depRules(dir string, m *contract.Manifest, fail func(string, error)) {
	if len(m.Deps) > 0 {
		deps, err := contract.ResolveDeps(dir, m)
		var tc *contract.TierContagionError
		switch {
		case errors.As(err, &tc):
			for _, e := range tc.Edges {
				fail(e.RuleID(), errors.New(e.Message()))
			}
			return
		case err != nil && strings.Contains(err.Error(), "dependency cycle"):
			fail("T-L0-DEP-CYCLE", err)
			return
		case err != nil:
			fail("T-L0-DEPS", err)
			return
		}
		if err := contract.VerifyDepsLocked(deps); err != nil {
			rule := "T-L0-DEP-DRIFT"
			var dl *contract.DepLockError
			if errors.As(err, &dl) && dl.RuleID != "" {
				rule = dl.RuleID
			}
			fail(rule, err)
			return
		}
	}
	if m.Spill == nil || len(m.Spill.Deps) == 0 {
		return
	}
	spill, err := contract.ResolveSpillDeps(dir, m)
	if err == nil {
		err = contract.VerifyDepsLocked(spill)
	}
	if err != nil {
		fail("T-L0-DEPS", err)
	}
}

// attestation classifies the slice's review attestation against its lock (lf
// may be nil when the slice has no readable lock).
func attestation(dir string, m *contract.Manifest, lf *contract.Lockfile) (string, []string) {
	cur, err := contract.ReviewFileHash(dir)
	pinned := ""
	if lf != nil {
		pinned = lf.AttestationHash
	}
	switch {
	case err != nil:
		return AttestStale, nil
	case cur == "" && pinned == "":
		return AttestAbsent, nil
	case cur == "":
		return AttestMissing, nil
	case cur != pinned:
		return AttestStale, nil // edited after the lock, or never locked
	}
	rev, err := contract.LoadReview(dir)
	if err != nil || rev == nil {
		return AttestStale, nil
	}
	stale, err := rev.Stale(dir, m)
	if err != nil {
		return AttestStale, nil
	}
	if len(stale) > 0 {
		return AttestStale, stale
	}
	return AttestFresh, nil
}

// attestationWithoutManifest is the attestation state when the manifest does
// not load: absent or missing by the lock's pin, else present but uncheckable
// (stale).
func attestationWithoutManifest(dir string) string {
	cur, err := contract.ReviewFileHash(dir)
	if err != nil || cur != "" {
		return AttestStale
	}
	if lf, lerr := contract.LoadLock(dir); lerr == nil && lf.AttestationHash != "" {
		return AttestMissing
	}
	return AttestAbsent
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// ExitCode is 0 when every slice's lock and dependencies verify, no
// attestation is stale or missing, and no Tier 0 suppression marker exists.
func (r *LocksReport) ExitCode() int {
	if r.Status == "pass" {
		return 0
	}
	return 1
}

// WriteText prints the human table and the summary.
func (r *LocksReport) WriteText(w io.Writer) {
	fmt.Fprintf(w, "Contract-lock report: %s\n", r.Target)
	WriteLimitations(w, r.Limitations)
	fmt.Fprintln(w)
	width := len("SLICE")
	for _, e := range r.Locks {
		if len(e.Dir) > width {
			width = len(e.Dir)
		}
	}
	fmt.Fprintf(w, "%-*s  %-7s  %-11s  %s\n", width, "SLICE", "LOCK", "ATTESTATION", "DRIFT RULES")
	for _, e := range r.Locks {
		rules := "-"
		if len(e.DriftRules) > 0 {
			rules = strings.Join(e.DriftRules, ", ")
		}
		att := e.Attestation
		if len(e.StaleDirectives) > 0 {
			att += " (Dir " + strings.Join(e.StaleDirectives, ", Dir ") + ")"
		}
		fmt.Fprintf(w, "%-*s  %-7s  %-11s  %s\n", width, e.Dir, e.Lock, att, rules)
		for _, d := range e.Detail {
			fmt.Fprintf(w, "%-*s    %s\n", width, "", d)
		}
	}
	s := r.Summary
	fmt.Fprintf(w, "\n%d slice(s): %d lock valid, %d invalid; attestations fresh %d, stale %d, missing %d, absent %d\n",
		s.Slices, s.LockValid, s.LockInvalid, s.Attestations[AttestFresh], s.Attestations[AttestStale],
		s.Attestations[AttestMissing], s.Attestations[AttestAbsent])
	fmt.Fprintf(w, "deviations: %d (Tier 0 has no deviation mechanism); suppressions: %d\n", s.Deviations, s.Suppressions)
	fmt.Fprintf(w, "status: %s\n", r.Status)
}
