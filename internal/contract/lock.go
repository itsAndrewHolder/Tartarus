package contract

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"time"
)

const (
	LockFilename       = ".tartarus-lock.json"
	StateFilename      = ".tartarus-state.json"
	CurrentRulebookRev = 3
)

// Lockfile pins SHA-256 digests for the Layer 0 contract (manifest + header + tests + oracle).
type Lockfile struct {
	SchemaVersion   int               `json:"schema_version"`
	TartarusVersion string            `json:"tartarus_version,omitempty"`
	RulebookRev     int               `json:"rulebook_rev,omitempty"`
	Slice           string            `json:"slice"`
	LockedAt        string            `json:"locked_at"`
	ManifestHash    string            `json:"manifest_hash"`
	HeaderFile      string            `json:"header_file"`
	HeaderHash      string            `json:"header_hash"`
	TestHashes      map[string]string `json:"test_hashes"`
	FormalHashes    map[string]string `json:"formal_hashes,omitempty"`
	// CP 9.5: sequential C reference models for isolated assembly slices,
	// linked by L5-cbmc on lanes that select assembly. Beside LockDigest so
	// core/t_lock keeps its digest recipe and older locks stay unchanged.
	FormalModelHashes map[string]string `json:"formal_model_hashes,omitempty"`
	// VerifyLock checks benchmark files directly, as with negative probes.
	// Keeping the map beside LockDigest preserves core/t_lock compatibility.
	BenchOracleHashes map[string]string `json:"bench_oracle_hashes,omitempty"`
	BenchHashes       map[string]string `json:"bench_hashes,omitempty"`
	// CP 3.7: per-probe pins (declaration + file bytes), keyed by probe id.
	// Like attestation_hash they sit beside the digest, never inside it: the
	// C verifier (core/t_lock) keeps its digest recipe, the probe list is
	// already inside manifest_hash, and VerifyLock compares these pins
	// directly. Empty for a slice without probes, so older locks are unchanged.
	NegativeProbeHashes map[string]string `json:"negative_probe_hashes,omitempty"`
	OracleSourceHashes  map[string]string `json:"oracle_source_hashes,omitempty"`
	OracleDiffLines     []string          `json:"oracle_diff_lines,omitempty"`
	DepLocks            map[string]string `json:"dep_locks,omitempty"`
	// AttestationHash pins .tartarus-review.json (CP 2.17). Omitted for slices
	// without an attestation, so pre-2.17 locks keep their JSON and digest.
	AttestationHash string `json:"attestation_hash,omitempty"`
	// CleanRoomSpecHash pins clean_room.spec (CP 4.0a, Rev 8.2 Q3). Sits beside
	// the digest like attestation_hash and negative_probe_hashes so v1 locks
	// and non-clean-room locks stay byte-identical.
	CleanRoomSpecHash string `json:"clean_room_spec_hash,omitempty"`
	// CP 4.7: SHA-256 digests of every generated[] input and output file. Sits
	// beside the digest so slices without generated[] keep byte-identical locks
	// and core/t_lock keeps its digest recipe.
	GeneratedInputHashes  map[string]string `json:"generated_input_hashes,omitempty"`
	GeneratedOutputHashes map[string]string `json:"generated_output_hashes,omitempty"`
	// CP 7.19: the spill block's files, pinned beside the digest (the locked
	// C verifier recomputes the digest and must not learn new inputs).
	SpillHashes map[string]string `json:"spill_hashes,omitempty"`
	// CP 4.11: SHA-256 of every exec_oracle corpus file, keyed by slice-relative
	// path. Sits beside the digest like generated_*_hashes so slices without
	// exec_oracle keep byte-identical locks and core/t_lock keeps its digest recipe.
	ExecOracleCorpusHashes map[string]string `json:"exec_oracle_corpus_hashes,omitempty"`
	// CP 7.13: SHA-256 of every tree_sources file (arch/...), keyed by its
	// path. Beside the digest like generated_*_hashes, so slices without
	// tree_sources keep byte-identical locks and core/t_lock keeps its recipe.
	TreeSourceHashes map[string]string `json:"tree_source_hashes,omitempty"`
	// Compliance pins the declared compliance tier (CP 3.1). Empty for v1
	// manifests and omitted from JSON, so v1 locks keep the exact bytes and
	// digest they already have; it sits beside the digest, never inside it.
	Compliance string `json:"compliance,omitempty"`
	// Memory pins the declared storage policy (CP 7.1: no_alloc, static or
	// paged), like Compliance: v2 manifests only, beside the digest, so v1
	// locks and core/t_lock's digest recipe are unchanged. A lock written
	// before CP 7.1 has no pin; manifest_hash still covers the field.
	Memory string `json:"memory,omitempty"`
	// DepRefresh records a free dependency re-pin (CP 8.13, RepinDeps): the
	// digest it replaced and the pins it moved. Beside the digest, never
	// inside it; tracked in git, so scripts/strictness-check.sh lists every
	// free re-pin in each checkpoint report. A later amendment drops it.
	DepRefresh *DepRefresh `json:"dep_refresh,omitempty"`
	// AmendmentsSpent is how many budgeted amendments the slice has used
	// (CP 9.13a). The state file that logs them is git-ignored, so deleting it
	// used to reset the count; this copy is tracked in git, beside the digest
	// and never inside it. A lock from before CP 9.13a has none and verifies
	// as before. Read it through CountAmendments.
	AmendmentsSpent *int   `json:"amendments_spent,omitempty"`
	LockDigest      string `json:"lock_digest"`
}

// DepRefresh is the lock's record of a free dependency re-pin.
type DepRefresh struct {
	PrevLockDigest string   `json:"prev_lock_digest"`
	Moved          []string `json:"moved"`
}

// Amendment records an explicit logged Layer 0 contract update.
type Amendment struct {
	Timestamp  string `json:"timestamp"`
	Reason     string `json:"reason"`
	PrevDigest string `json:"prev_digest"`
	NewDigest  string `json:"new_digest"`
	// Mechanical marks a re-pin by `tartarus upgrade` (CP 3.12, D15): logged
	// like any amendment, but never counted against max_amendments.
	Mechanical bool `json:"mechanical,omitempty"`
	// DepRefresh marks a mechanical re-pin by `tartarus repin --deps` (CP
	// 8.13): only dependency pins moved, each along the dependency's logged
	// amendment chain; the slice's own contract is byte-identical.
	DepRefresh bool `json:"dep_refresh,omitempty"`
}

// State tracks verification retries, contract amendments, and monotonic ratchet floor.
//
// CP 1.3 (agent thrash signal) adds the fingerprint history of the last failed
// verify attempt so the circuit breaker can explain *which* findings keep
// repeating. Every field is optional: an older .tartarus-state.json without them
// loads unchanged (missing = empty slice / 0 / nil), and the state file is never
// part of the contract lock (ComputeLock hashes only manifest, header, tests,
// formal harnesses, legacy-oracle inputs and dep locks).
type State struct {
	Attempts     int         `json:"attempts"`
	Amendments   []Amendment `json:"amendments"`
	RatchetFloor *int        `json:"ratchet_floor,omitempty"`

	// LastFingerprints is the sorted, de-duplicated fingerprint set of the most
	// recent failed verify attempt.
	LastFingerprints []string `json:"last_fingerprints,omitempty"`
	// LastFailedAttempt is the attempt number the fingerprints above belong to,
	// i.e. the attempt a surviving finding "repeated since".
	LastFailedAttempt int `json:"last_failed_attempt,omitempty"`
	// RepeatStreak counts consecutive failed attempts whose findings overlapped
	// the previous attempt's set (0 = nothing repeated last time).
	RepeatStreak int `json:"repeat_streak,omitempty"`
	// LastRepeated is how many findings of LastFailedAttempt were unchanged
	// since the attempt before it. Render-only: it lets the breaker message say
	// "X of Y findings repeated" without re-running any gate.
	LastRepeated int `json:"last_repeated,omitempty"`
	// LastFingerprintRules maps each fingerprint of LastFailedAttempt to its
	// rule id, so the breaker message can name the repeat as
	// "<fingerprint> (<RULE_ID>)". Render-only, like LastRepeated.
	LastFingerprintRules map[string]string `json:"last_fingerprint_rules,omitempty"`
}

// BudgetedAmendments counts the amendments that spend the max_amendments
// budget: every one except mechanical re-pins.
func (s *State) BudgetedAmendments() int {
	n := 0
	for _, a := range s.Amendments {
		if !a.Mechanical {
			n++
		}
	}
	return n
}

// AmendmentCount is a slice's spent amendments as its lock and its state file
// each record them (CP 9.13a).
type AmendmentCount struct {
	Spent   int // the larger of the two: what max_amendments is checked against
	InLock  int
	InState int
}

// CountAmendments is the one source of a slice's spent amendments: the
// committed lock's amendments_spent or the state file's budgeted count,
// whichever is larger. lf is nil for a slice without a lock.
func CountAmendments(lf *Lockfile, st *State) AmendmentCount {
	c := AmendmentCount{InState: st.BudgetedAmendments()}
	if lf != nil && lf.AmendmentsSpent != nil {
		c.InLock = *lf.AmendmentsSpent
	}
	c.Spent = max(c.InLock, c.InState)
	return c
}

// Warning names both numbers when the state file is missing or behind the
// lock, and is empty otherwise.
func (c AmendmentCount) Warning() string {
	if c.InState >= c.InLock {
		return ""
	}
	return fmt.Sprintf("%s records %d budgeted amendment(s) but the committed %s records %d: the state file is missing or behind, and %d counts against max_amendments",
		StateFilename, c.InState, LockFilename, c.InLock, c.Spent)
}

// CarryAmendments copies old's amendment count unchanged: every lock writer
// except amend calls it, because only an amendment spends the budget.
func (lf *Lockfile) CarryAmendments(old *Lockfile) {
	lf.AmendmentsSpent = nil
	if old != nil && old.AmendmentsSpent != nil {
		lf.SetAmendments(*old.AmendmentsSpent)
	}
}

// SetAmendments records n spent amendments in the lock.
func (lf *Lockfile) SetAmendments(n int) { lf.AmendmentsSpent = &n }

// ClearRepeats forgets the recorded fingerprint history (CP 1.3). Called on a
// clean verify pass and on a fresh contract lock: a clean slate ends the streak.
func (s *State) ClearRepeats() {
	s.LastFingerprints = nil
	s.LastFailedAttempt = 0
	s.RepeatStreak = 0
	s.LastRepeated = 0
	s.LastFingerprintRules = nil
}

// RepeatSinceAttempt is the 1-based attempt number since which the surviving
// findings have not changed: the first attempt of the current repeat streak.
// It returns 0 when no failed attempt has been recorded.
func (s *State) RepeatSinceAttempt() int {
	if s.LastFailedAttempt <= 0 {
		return 0
	}
	since := s.LastFailedAttempt - s.RepeatStreak
	if since < 1 {
		since = 1
	}
	return since
}

// ComputeLock builds a Lockfile from the current manifest, header, and test files.
func ComputeLock(sliceDir string, m *Manifest) (*Lockfile, error) {
	return ComputeLockWithOracle(sliceDir, m, nil)
}

// ComputeLockWithOracle builds a Lockfile including brownfield legacy oracle hashes and T_DIFF trace.
func ComputeLockWithOracle(sliceDir string, m *Manifest, oracleDiffLines []string) (*Lockfile, error) {
	return computeLock(sliceDir, m, oracleDiffLines, nil)
}

func computeLock(sliceDir string, m *Manifest, oracleDiffLines []string, depLocks map[string]string) (*Lockfile, error) {
	mHash, err := m.CanonicalHash()
	if err != nil {
		return nil, err
	}
	hHash, err := FileSHA256(sliceDir, m.Header)
	if err != nil {
		return nil, fmt.Errorf("hash header %s: %w", m.Header, err)
	}
	testHashes := make(map[string]string, len(m.Tests))
	for _, tf := range m.Tests {
		th, err := FileSHA256(sliceDir, tf)
		if err != nil {
			return nil, fmt.Errorf("hash test %s: %w", tf, err)
		}
		testHashes[tf] = th
	}
	var benchOracleHashes map[string]string
	if o := m.BenchOracle; o != nil {
		files := o.Sources
		if len(o.Command) > 0 {
			files = o.Command[:1]
		}
		benchOracleHashes = make(map[string]string, len(files))
		for _, file := range files {
			hash, err := FileSHA256(sliceDir, file)
			if err != nil {
				return nil, fmt.Errorf("hash bench oracle %s: %w", file, err)
			}
			benchOracleHashes[relKey(file)] = hash
		}
	}

	var benchHashes map[string]string
	if len(m.Benches) > 0 {
		benchHashes = make(map[string]string, len(m.Benches))
		for _, file := range m.Benches {
			hash, err := FileSHA256(sliceDir, file)
			if err != nil {
				return nil, fmt.Errorf("hash bench %s: %w", file, err)
			}
			benchHashes[relKey(file)] = hash
		}
	}

	var formalHashes map[string]string
	if len(m.FormalHarnesses) > 0 {
		formalHashes = make(map[string]string, len(m.FormalHarnesses))
		for _, fh := range m.FormalHarnesses {
			fhash, err := FileSHA256(sliceDir, fh)
			if err != nil {
				return nil, fmt.Errorf("hash formal_harness %s: %w", fh, err)
			}
			formalHashes[fh] = fhash
		}
	}
	var formalModelHashes map[string]string
	if len(m.FormalModels) > 0 {
		formalModelHashes = make(map[string]string, len(m.FormalModels))
		for _, fm := range m.FormalModels {
			fhash, err := FileSHA256(sliceDir, fm)
			if err != nil {
				return nil, fmt.Errorf("hash formal_model %s: %w", fm, err)
			}
			formalModelHashes[fm] = fhash
		}
	}
	probeHashes, err := negativeProbeHashes(sliceDir, m)
	if err != nil {
		return nil, err
	}
	spillPins, err := spillHashes(sliceDir, m)
	if err != nil {
		return nil, err
	}
	var oracleSourceHashes map[string]string
	if m.LegacyOracle != nil && len(m.LegacyOracle.Sources) > 0 {
		oracleSourceHashes = make(map[string]string, len(m.LegacyOracle.Sources))
		for _, osf := range m.LegacyOracle.Sources {
			oh, err := FileSHA256(sliceDir, osf)
			if err != nil {
				return nil, fmt.Errorf("hash legacy_oracle source %s: %w", osf, err)
			}
			oracleSourceHashes[osf] = oh
		}
	}

	if depLocks == nil && len(m.Deps) > 0 {
		deps, err := ResolveDeps(sliceDir, m)
		if err != nil {
			return nil, err
		}
		if err := VerifyDepsLocked(deps); err != nil {
			return nil, err
		}
		depLocks = make(map[string]string, len(deps))
		for _, d := range deps {
			depLocks[d.Name] = d.Lock.LockDigest
		}
	}

	keys := make([]string, 0, len(testHashes))
	for k := range testHashes {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	h := sha256.New()
	h.Write([]byte(mHash))
	h.Write([]byte{'|'})
	h.Write([]byte(hHash))
	for _, k := range keys {
		h.Write([]byte{'|'})
		h.Write([]byte(k))
		h.Write([]byte{'='})
		h.Write([]byte(testHashes[k]))
	}
	if len(formalHashes) > 0 {
		fkeys := make([]string, 0, len(formalHashes))
		for k := range formalHashes {
			fkeys = append(fkeys, k)
		}
		sort.Strings(fkeys)
		for _, k := range fkeys {
			h.Write([]byte("|formal:"))
			h.Write([]byte(k))
			h.Write([]byte{'='})
			h.Write([]byte(formalHashes[k]))
		}
	}
	if len(oracleSourceHashes) > 0 {
		okeys := make([]string, 0, len(oracleSourceHashes))
		for k := range oracleSourceHashes {
			okeys = append(okeys, k)
		}
		sort.Strings(okeys)
		for _, k := range okeys {
			h.Write([]byte("|oracle_src:"))
			h.Write([]byte(k))
			h.Write([]byte{'='})
			h.Write([]byte(oracleSourceHashes[k]))
		}
	}
	for _, dl := range oracleDiffLines {
		h.Write([]byte("|oracle_diff:"))
		h.Write([]byte(dl))
	}
	if len(depLocks) > 0 {
		dkeys := make([]string, 0, len(depLocks))
		for k := range depLocks {
			dkeys = append(dkeys, k)
		}
		sort.Strings(dkeys)
		for _, k := range dkeys {
			h.Write([]byte("|dep:"))
			h.Write([]byte(k))
			h.Write([]byte{'='})
			h.Write([]byte(depLocks[k]))
		}
	}

	var normDiff []string
	if len(oracleDiffLines) > 0 {
		normDiff = append([]string{}, oracleDiffLines...)
	}

	// CP 2.17: pin the review attestation bytes when the slice has one. The
	// hash is stored beside the digest, never inside it, so a lock taken with
	// no attestation keeps the exact digest older locks already have.
	attestHash, err := ReviewFileHash(sliceDir)
	if err != nil {
		return nil, fmt.Errorf("hash %s: %w", ReviewFile, err)
	}

	// CP 4.0a (Rev 8.2 Q3): pin clean_room.spec beside the digest when declared.
	cleanRoomSpecHash := ""
	if m.CleanRoom != nil {
		cleanRoomSpecHash, err = FileSHA256(sliceDir, m.CleanRoom.Spec)
		if err != nil {
			return nil, fmt.Errorf("hash clean_room spec %s: %w", m.CleanRoom.Spec, err)
		}
	}

	// CP 4.7: pin every generated[] input and output file beside the digest.
	var genInHashes, genOutHashes map[string]string
	if len(m.Generated) > 0 {
		genOutHashes = make(map[string]string)
		for _, g := range m.Generated {
			for _, in := range g.Inputs {
				if genInHashes == nil {
					genInHashes = make(map[string]string)
				}
				key := relKey(in)
				ih, err := FileSHA256(sliceDir, in)
				if err != nil {
					return nil, fmt.Errorf("hash generated input %s: %w", in, err)
				}
				genInHashes[key] = ih
			}
			for _, out := range g.Outputs {
				key := relKey(out)
				oh, err := FileSHA256(sliceDir, out)
				if err != nil {
					return nil, fmt.Errorf("hash generated output %s: %w", out, err)
				}
				genOutHashes[key] = oh
			}
		}
	}

	// CP 4.11: pin every exec_oracle corpus file beside the digest (never inside it).
	execCorpusHashes, err := execOracleCorpusHashes(sliceDir, m)
	if err != nil {
		return nil, err
	}

	// CP 7.13: pin every tree_sources file beside the digest (never inside it).
	treeHashes, err := treeSourceHashes(m)
	if err != nil {
		return nil, err
	}

	// CP 3.1: only v2 manifests declare a tier, so a v1 lock stays byte-identical.
	compliance, memory := "", ""
	if m.SchemaVersion >= ManifestSchemaV2 {
		if m.Triage == "foreign_quarantine" {
			compliance = "quarantine"
		} else {
			compliance = m.EffectiveCompliance()
		}
		memory = m.Memory
	}

	return &Lockfile{
		SchemaVersion:          1,
		TartarusVersion:        m.TartarusVersion,
		RulebookRev:            CurrentRulebookRev,
		Slice:                  m.Name,
		LockedAt:               time.Now().UTC().Format(time.RFC3339),
		ManifestHash:           mHash,
		HeaderFile:             m.Header,
		HeaderHash:             hHash,
		TestHashes:             testHashes,
		FormalHashes:           formalHashes,
		FormalModelHashes:      formalModelHashes,
		BenchHashes:            benchHashes,
		BenchOracleHashes:      benchOracleHashes,
		NegativeProbeHashes:    probeHashes,
		OracleSourceHashes:     oracleSourceHashes,
		OracleDiffLines:        normDiff,
		DepLocks:               depLocks,
		AttestationHash:        attestHash,
		CleanRoomSpecHash:      cleanRoomSpecHash,
		GeneratedInputHashes:   genInHashes,
		GeneratedOutputHashes:  genOutHashes,
		SpillHashes:            spillPins,
		ExecOracleCorpusHashes: execCorpusHashes,
		TreeSourceHashes:       treeHashes,
		Compliance:             compliance,
		Memory:                 memory,
		LockDigest:             hex.EncodeToString(h.Sum(nil)),
	}, nil
}

// WriteLock writes .tartarus-lock.json inside sliceDir. It refuses to lower or
// drop the amendment count of the lock it replaces (CP 9.13a), so a writer
// that forgets CarryAmendments fails instead of resetting the budget; a lock
// that does not parse is not replaced either, since its count is unknown. The
// file is replaced in one step, so a failed write leaves the old lock whole.
func WriteLock(sliceDir string, lf *Lockfile) error {
	if lf.AmendmentsSpent != nil && *lf.AmendmentsSpent < 0 {
		return fmt.Errorf("refusing to write %s: amendments_spent is negative (%d)", LockFilename, *lf.AmendmentsSpent)
	}
	old, err := LoadLock(sliceDir)
	if err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("refusing to replace an unreadable lock (restore it from version control): %w", err)
	}
	if err == nil && old.AmendmentsSpent != nil {
		if lf.AmendmentsSpent == nil {
			return fmt.Errorf("refusing to write %s: it would drop amendments_spent (%d)", LockFilename, *old.AmendmentsSpent)
		}
		if *lf.AmendmentsSpent < *old.AmendmentsSpent {
			return fmt.Errorf("refusing to write %s: it would lower amendments_spent from %d to %d", LockFilename, *old.AmendmentsSpent, *lf.AmendmentsSpent)
		}
	}
	data, err := json.MarshalIndent(lf, "", "  ")
	if err != nil {
		return err
	}
	return replaceLockFile(sliceDir, append(data, '\n'))
}

func replaceLockFile(sliceDir string, data []byte) error {
	tmp, err := os.CreateTemp(sliceDir, LockFilename+".tmp-*")
	if err != nil {
		return err
	}
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Chmod(0o644)
	}
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), filepath.Join(sliceDir, LockFilename))
	}
	if err != nil {
		_ = os.Remove(tmp.Name())
	}
	return err
}

// LoadLock reads .tartarus-lock.json inside sliceDir.
func LoadLock(sliceDir string) (*Lockfile, error) {
	data, err := os.ReadFile(filepath.Join(sliceDir, LockFilename))
	if err != nil {
		return nil, err
	}
	var lf Lockfile
	if err := json.Unmarshal(data, &lf); err != nil {
		return nil, fmt.Errorf("parse %s: %w", LockFilename, err)
	}
	if lf.AmendmentsSpent != nil && *lf.AmendmentsSpent < 0 {
		return nil, fmt.Errorf("parse %s: amendments_spent is negative (%d)", LockFilename, *lf.AmendmentsSpent)
	}
	return &lf, nil
}

// VerifyLock checks that the current manifest, header, tests, and oracle inputs match the locked hashes.
func VerifyLock(sliceDir string, m *Manifest) error {
	return verifyLock(sliceDir, m, nil)
}

func verifyLock(sliceDir string, m *Manifest, depLocks map[string]string) error {
	lf, err := LoadLock(sliceDir)
	if err != nil {
		if os.IsNotExist(err) {
			return fmt.Errorf("missing %s: run 'tartarus check --phase contract' first", LockFilename)
		}
		return err
	}
	cur, err := computeLock(sliceDir, m, lf.OracleDiffLines, depLocks)
	if err != nil {
		return err
	}
	// CP 3.1: the compliance tier is inside manifest_hash via CanonicalHash, but
	// it is checked first and by name so a tier change reads
	// "compliance <old> -> <new>" instead of a bare manifest drift.
	if lf.Compliance != cur.Compliance {
		prev := lf.Compliance
		if prev == "" {
			prev = CompliancePortable
		}
		return fmt.Errorf("tartarus.json changed since contract lock: compliance %s -> %s", prev, cur.Compliance)
	}
	// CP 7.1: the storage policy, by name, for the same reason. A lock from
	// before the pin existed has none and falls through to manifest_hash.
	if lf.Memory != "" && lf.Memory != cur.Memory {
		return fmt.Errorf("tartarus.json changed since contract lock: memory %s -> %s", lf.Memory, cur.Memory)
	}
	// CP 3.7: probes are checked before the manifest hash (which also covers
	// the probe list) so the error names the probe.
	if err := negativeProbeDrift(lf.NegativeProbeHashes, cur.NegativeProbeHashes); err != nil {
		return err
	}
	// CP 4.0a: check clean_room.spec pin before manifest hash so drift names the spec.
	if lf.CleanRoomSpecHash != cur.CleanRoomSpecHash {
		if m.CleanRoom == nil {
			return fmt.Errorf("locked clean_room spec removed after contract lock")
		}
		return fmt.Errorf("locked clean_room spec %s modified after contract lock", m.CleanRoom.Spec)
	}
	// CP 4.7: check generated[] inputs and outputs before manifest hash so drift names the file.
	if err := generatedHashDrift("generated input", lf.GeneratedInputHashes, cur.GeneratedInputHashes); err != nil {
		return err
	}
	if err := generatedHashDrift("generated output", lf.GeneratedOutputHashes, cur.GeneratedOutputHashes); err != nil {
		return err
	}
	// CP 4.11: check exec_oracle removal and corpus files before manifest hash so drift names the cause.
	if m.ExecOracle == nil && len(lf.ExecOracleCorpusHashes) > 0 {
		return fmt.Errorf("locked exec_oracle removed after contract lock")
	}
	if err := generatedHashDrift("exec_oracle corpus file", lf.ExecOracleCorpusHashes, cur.ExecOracleCorpusHashes); err != nil {
		return err
	}
	// CP 7.13: tree sources before the manifest hash, so drift names the file.
	if err := generatedHashDrift("tree source", lf.TreeSourceHashes, cur.TreeSourceHashes); err != nil {
		return err
	}
	if err := generatedHashDrift("bench file", lf.BenchHashes, cur.BenchHashes); err != nil {
		return err
	}
	if err := generatedHashDrift("spill file", lf.SpillHashes, cur.SpillHashes); err != nil {
		return err
	}
	if err := generatedHashDrift("bench oracle file", lf.BenchOracleHashes, cur.BenchOracleHashes); err != nil {
		return err
	}
	if err := generatedHashDrift("formal_model file", lf.FormalModelHashes, cur.FormalModelHashes); err != nil {
		return err
	}
	if lf.ManifestHash != cur.ManifestHash {
		return fmt.Errorf("tartarus.json changed since contract lock")
	}
	if lf.HeaderFile != cur.HeaderFile || lf.HeaderHash != cur.HeaderHash {
		return fmt.Errorf("locked header %s modified after contract lock", m.Header)
	}
	if len(lf.TestHashes) != len(cur.TestHashes) {
		return fmt.Errorf("locked test file list changed after contract lock")
	}
	for tf, hash := range cur.TestHashes {
		if prev, ok := lf.TestHashes[tf]; !ok || prev != hash {
			return fmt.Errorf("locked test %s modified after contract lock", tf)
		}
	}

	if len(lf.FormalHashes) != len(cur.FormalHashes) {
		return fmt.Errorf("locked formal_harnesses list changed after contract lock")
	}
	for fh, hash := range cur.FormalHashes {
		if prev, ok := lf.FormalHashes[fh]; !ok || prev != hash {
			return fmt.Errorf("locked formal_harness %s modified after contract lock", fh)
		}
	}
	if len(lf.OracleSourceHashes) != len(cur.OracleSourceHashes) {
		return fmt.Errorf("locked legacy_oracle sources list changed after contract lock")
	}
	for osf, hash := range cur.OracleSourceHashes {
		if prev, ok := lf.OracleSourceHashes[osf]; !ok || prev != hash {
			return fmt.Errorf("locked legacy_oracle source %s modified after contract lock", osf)
		}
	}
	if len(lf.DepLocks) != len(cur.DepLocks) {
		return &DepLockError{
			DepName: m.Name,
			RuleID:  "T-L0-DEP-DRIFT",
			Err:     fmt.Errorf("locked dependency list changed after contract lock"),
		}
	}
	for dn, hash := range cur.DepLocks {
		if prev, ok := lf.DepLocks[dn]; !ok || prev != hash {
			return &DepLockError{
				DepName: dn,
				RuleID:  "T-L0-DEP-DRIFT",
				Err:     fmt.Errorf("dependency %q lock digest changed since parent contract lock", dn),
			}
		}
	}
	// CP 2.17: the review attestation is locked like any other contract file.
	// Both sides are "" for a slice without one, so older locks verify unchanged.
	curAttest, err := ReviewFileHash(sliceDir)
	if err != nil {
		return fmt.Errorf("hash %s: %w", ReviewFile, err)
	}
	if lf.AttestationHash != curAttest {
		return &ReviewDriftError{
			RuleID: ReviewDriftRuleID,
			Err:    fmt.Errorf("locked review attestation %s changed after contract lock: run 'tartarus amend <dir> --reason \"...\"' to re-pin it", ReviewFile),
		}
	}
	if lf.LockDigest != cur.LockDigest {
		return fmt.Errorf("contract lock digest mismatch")
	}
	return nil
}

// LoadState loads .tartarus-state.json or initializes an empty State.
// A file written by an older Tartarus (without the CP 1.3 fingerprint fields)
// decodes into zero values, so old state files keep working.
func LoadState(sliceDir string) (*State, error) {
	path := filepath.Join(sliceDir, StateFilename)
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return &State{}, nil
		}
		return nil, err
	}
	var st State
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, fmt.Errorf("parse %s: %w", StateFilename, err)
	}
	return &st, nil
}

// SaveState persists .tartarus-state.json inside sliceDir.
func SaveState(sliceDir string, st *State) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	return os.WriteFile(filepath.Join(sliceDir, StateFilename), data, 0644)
}

func generatedHashDrift(kind string, locked, current map[string]string) error {
	if len(locked) == 0 && len(current) == 0 {
		return nil
	}
	var curKeys []string
	for k := range current {
		curKeys = append(curKeys, k)
	}
	sort.Strings(curKeys)
	for _, k := range curKeys {
		prev, ok := locked[k]
		if !ok {
			return fmt.Errorf("locked %s %s added after contract lock", kind, k)
		}
		if prev != current[k] {
			return fmt.Errorf("locked %s %s modified after contract lock", kind, k)
		}
	}
	var lockedKeys []string
	for k := range locked {
		lockedKeys = append(lockedKeys, k)
	}
	sort.Strings(lockedKeys)
	for _, k := range lockedKeys {
		if _, ok := current[k]; !ok {
			return fmt.Errorf("locked %s %s removed after contract lock", kind, k)
		}
	}
	return nil
}
