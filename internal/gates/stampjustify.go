package gates

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/stamp"
)

// StampJustifiedGate proves every non-portable stamp is earned (CP 3.9, D2
// lock 3).
const StampJustifiedGate = "L1-stamp-justified"

// scanEvidence runs t_cscan on one file (one call per non-portable file). A
// variable so unit tests can feed canned scanner output.
var scanEvidence = func(ctx context.Context, dir, path string) (stamp.Evidence, error) {
	var res cmdResult
	if os.Getenv("TARTARUS_CSCAN_BIN") == "" && hasCoreBin() {
		res = runCmd(ctx, 10*time.Second, nil, dir, coreBinPath(), "cscan", path)
	} else {
		res = runCmd(ctx, 10*time.Second, nil, dir, cscanBinPath(), path)
	}
	if res.ExitCode != 0 {
		return stamp.Evidence{}, fmt.Errorf("cscan failed: %s", strings.TrimSpace(res.Stderr))
	}
	var raw cscanRawResult
	if err := json.Unmarshal([]byte(strings.TrimSpace(res.Stdout)), &raw); err != nil {
		return stamp.Evidence{}, fmt.Errorf("parse cscan json: %v", err)
	}
	return stamp.Evidence{Class: raw.Tier, Flags: raw.FeatureFlags, ForeignIncludes: raw.ForeignIncludes}, nil
}

// runL1StampJustified checks the slice's own C files (header, sources,
// tests). Portable files are never scanned; with no non-portable stamp the
// gate is skipped with the reason.
func runL1StampJustified(ctx context.Context, sliceDir string, m *contract.Manifest, files []string) gateOutput {
	start := time.Now()
	g := diag.GateResult{Name: StampJustifiedGate, Status: diag.StatusPass}
	if m.SchemaVersion < contract.ManifestSchemaV2 {
		g.Status, g.Summary = diag.StatusSkipped, "schema_version 1 slice: no Stamp v2 to justify"
		return gateOutput{Gate: g}
	}
	var ds []diag.Diagnostic
	checked, unjustified, broken := 0, 0, 0
	seen := make(map[string]bool, len(files))
	for _, path := range files {
		if seen[path] {
			continue
		}
		seen[path] = true
		src, err := os.ReadFile(path)
		if err != nil {
			continue // a missing file is reported by the compile gates
		}
		first, _, _ := strings.Cut(string(src), "\n")
		st, ok := stamp.ParseLine(first)
		if !ok || st.Schema != 2 || !st.NonPortable {
			continue
		}
		checked++
		rel, rerr := filepath.Rel(sliceDir, path)
		if rerr != nil {
			rel = filepath.Base(path)
		}
		rel = filepath.ToSlash(rel)
		var ev stamp.Evidence
		if st.Profile == contract.ComplianceC89LP64 {
			// Only the two named markers count; no scanner call.
			ev = stamp.Evidence{U64Marker: stamp.HasU64Marker(src)}
		} else if ev, err = scanEvidence(ctx, sliceDir, path); err != nil {
			broken++
			ds = append(ds, diag.Diagnostic{
				Gate: StampJustifiedGate, Tool: "tartarus-cscan", RuleID: "T-LINT-ERROR",
				Severity: "error", File: rel, FaultClass: diag.FaultInfrastructure,
				Message: fmt.Sprintf("%s: t_cscan could not classify the file (%v); the stamp is unproven, not unjustified", rel, err),
			})
			continue
		}
		ev.C23Spelling = stamp.HasC23Spelling(src)
		if ok, found := stamp.Justify(st.Profile, ev); !ok {
			unjustified++
			ds = append(ds, diag.Diagnostic{
				Gate: StampJustifiedGate, Tool: "tartarus-cscan", RuleID: "T-STAMP-UNJUSTIFIED",
				Severity: "error", File: rel, Line: 1, Column: 1,
				Message: fmt.Sprintf("%s is stamped non_portable profile=%s, but %s: nothing here needs %s (minimum evidence: %s).",
					rel, st.Profile, found, st.Profile, stamp.MinimumEvidence(st.Profile)),
			})
		}
	}
	g.DurationMs = time.Since(start).Milliseconds()
	switch {
	case checked == 0:
		g.Status, g.Summary = diag.StatusSkipped, "no non-portable stamps: nothing to justify"
	case unjustified > 0:
		g.Status = diag.StatusFail
		g.Summary = fmt.Sprintf("%d of %d non-portable stamp(s) not justified", unjustified, checked)
		if broken > 0 {
			g.Summary += fmt.Sprintf("; %d file(s) could not be scanned", broken)
		}
	case broken > 0:
		g.Status = diag.StatusFail
		g.Summary = fmt.Sprintf("%d of %d non-portable file(s) could not be scanned", broken, checked)
	default:
		g.Summary = fmt.Sprintf("%d non-portable stamp(s) justified", checked)
	}
	return gateOutput{Gate: g, Diags: ds}
}
