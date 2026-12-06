package contract

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// NegativeProbe (CP 3.7, D18) is a deliberately faulty program the named L4
// gate must reject with ExpectFaultClass. Probes run on every verify, outside
// the slice's own tests, and are locked like tests so a gate cannot go blind
// unnoticed.
type NegativeProbe struct {
	ID               string `json:"id"`
	File             string `json:"file"`
	Gate             string `json:"gate"`
	ExpectFaultClass string `json:"expect_fault_class"`
}

// NegativeProbeGates are the native L4 profiles a probe may name: the lanes
// that decode a fault class from a run (gates TestNegProbeGatesMatchProfiles
// keeps this list equal to layer4Profiles plus L4-tsan).
var NegativeProbeGates = []string{
	"L4-gcc-O0", "L4-gcc-O2", "L4-clang-O0", "L4-clang-O2",
	"L4-asan-ubsan", "L4-msan", "L4-tysan", "L4-musl", "L4-tsan",
}

var probeIDRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)

func validNegativeProbeGate(g string) bool {
	for _, k := range NegativeProbeGates {
		if g == k {
			return true
		}
	}
	return false
}

// validateNegativeProbes checks the negative_probes field (schema v2 only).
func (m *Manifest) validateNegativeProbes(sliceDir string) error {
	if len(m.NegativeProbes) == 0 {
		return nil
	}
	if m.Triage == "foreign_quarantine" {
		return fmt.Errorf("negative_probes are not supported for foreign_quarantine slices (their L4 lane does not run probes)")
	}
	allSrcs := m.AllSources()
	listed := make(map[string]bool, len(allSrcs)+len(m.Tests)+len(m.FormalHarnesses))
	for _, group := range [][]string{allSrcs, m.Tests, m.FormalHarnesses} {
		for _, f := range group {
			listed[cleanRel(f)] = true
		}
	}
	ids := make(map[string]bool, len(m.NegativeProbes))
	files := make(map[string]bool, len(m.NegativeProbes))
	for i, p := range m.NegativeProbes {
		if !probeIDRe.MatchString(p.ID) {
			return fmt.Errorf("negative_probes[%d]: id %q must match %s", i, p.ID, probeIDRe.String())
		}
		if ids[p.ID] {
			return fmt.Errorf("negative_probes: duplicate id %q", p.ID)
		}
		ids[p.ID] = true
		if err := validateRelPath(sliceDir, p.File); err != nil {
			return fmt.Errorf("negative_probe %q: %w", p.ID, err)
		}
		if !strings.HasSuffix(p.File, ".c") {
			return fmt.Errorf("negative_probe %q: file %q must have .c extension", p.ID, p.File)
		}
		if listed[cleanRel(p.File)] {
			return fmt.Errorf("negative_probe %q: file %q must not be listed in sources, tests or formal_harnesses (a probe never runs as a normal test)", p.ID, p.File)
		}
		if files[cleanRel(p.File)] {
			return fmt.Errorf("negative_probe %q: file %q is already used by another probe", p.ID, p.File)
		}
		files[cleanRel(p.File)] = true
		if !validNegativeProbeGate(p.Gate) {
			return fmt.Errorf("negative_probe %q: gate %q is not a native L4 gate (one of %s)", p.ID, p.Gate, strings.Join(NegativeProbeGates, ", "))
		}
		if p.Gate == "L4-tsan" && m.Concurrency != "concurrent" {
			return fmt.Errorf("negative_probe %q: gate L4-tsan runs only for concurrency \"concurrent\"", p.ID)
		}
		if !diag.ValidFaultClass(p.ExpectFaultClass) {
			return fmt.Errorf("negative_probe %q: expect_fault_class %q is not a fault class (one of %s)", p.ID, p.ExpectFaultClass, strings.Join(diag.FaultClasses, ", "))
		}
	}
	return nil
}

func cleanRel(p string) string {
	return filepath.ToSlash(filepath.Clean(strings.ReplaceAll(p, "\\", "/")))
}

// negativeProbeHashes pins each probe: its declaration (file, gate, class)
// and the probe file's bytes, keyed by id, so any edit names the probe.
func negativeProbeHashes(sliceDir string, m *Manifest) (map[string]string, error) {
	if len(m.NegativeProbes) == 0 {
		return nil, nil
	}
	out := make(map[string]string, len(m.NegativeProbes))
	for _, p := range m.NegativeProbes {
		fh, err := FileSHA256(sliceDir, p.File)
		if err != nil {
			return nil, fmt.Errorf("hash negative_probe %s: %w", p.File, err)
		}
		sum := sha256.Sum256([]byte(p.File + "\x00" + p.Gate + "\x00" + p.ExpectFaultClass + "\x00" + fh))
		out[p.ID] = hex.EncodeToString(sum[:])
	}
	return out, nil
}

// negativeProbeDrift names the first probe whose pin differs, or "" when the
// two maps agree.
func negativeProbeDrift(locked, cur map[string]string) error {
	for id := range locked {
		if _, ok := cur[id]; !ok {
			return fmt.Errorf("locked negative_probe %q removed after contract lock", id)
		}
	}
	for id, h := range cur {
		prev, ok := locked[id]
		if !ok {
			return fmt.Errorf("negative_probe %q added after contract lock: run 'tartarus amend <dir> --reason \"...\"' to lock it", id)
		}
		if prev != h {
			return fmt.Errorf("locked negative_probe %q modified after contract lock", id)
		}
	}
	return nil
}
