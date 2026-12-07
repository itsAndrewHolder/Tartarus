package gates

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// RunVerify batches Layers 1, 2 (DOS), 3 (SPARC), 4 (Linux + Windows LLP64),
// and 5 (CBMC) concurrently inside the sandboxed container, then diffs cross-arch traces.
func RunVerify(ctx context.Context, sliceDir string, m *contract.Manifest) diag.Report {
	rep := diag.Report{
		Status:      diag.StatusPass,
		Phase:       diag.PhaseVerify,
		Slice:       m.Name,
		Gates:       make([]diag.GateResult, 0, 20),
		Diagnostics: make([]diag.Diagnostic, 0),
	}

	var l1Gates, l4Gates, l5Gates []diag.GateResult
	var l1Diags, l4Diags, l5Diags []diag.Diagnostic
	var l2Out, l3Out, coreLockOut, execOracleOut gateOutput
	var coreLockRan, execOracleRan bool
	var l2Trace, l3Trace TraceResult
	var l4Traces []TraceResult
	sizes := &sizeRun{budget: m.SizeBudget}

	var wg sync.WaitGroup
	wg.Add(7)
	go func() {
		defer wg.Done()
		coreLockOut, coreLockRan = VerifyLockIntegrityWithCore(ctx, sliceDir)
	}()
	go func() {
		defer wg.Done()
		execOracleOut, execOracleRan = RunExecOracle(ctx, sliceDir, m)
	}()
	go func() {
		defer wg.Done()
		l1Gates, l1Diags = RunLayer1(ctx, sliceDir, m)
	}()
	compliance := m.EffectiveCompliance()
	go func() {
		defer wg.Done()
		if compliance != contract.CompliancePortable && Classify("L2-dos", compliance).Mode == ModeSkip {
			l2Out = gateOutput{Gate: diag.GateResult{Name: "L2-dos", Status: diag.StatusSkipped}}
			return
		}
		l2Out, l2Trace = runLayer2DOS(ctx, sliceDir, m, dosModeAuto, sizes)
	}()
	go func() {
		defer wg.Done()
		if compliance != contract.CompliancePortable && Classify("L3-sparc-leon3", compliance).Mode == ModeSkip && Classify("L3-sparc-user", compliance).Mode == ModeSkip {
			name := "L3-sparc-leon3"
			if m.Env == "hosted" {
				name = "L3-sparc-user"
			}
			l3Out = gateOutput{Gate: diag.GateResult{Name: name, Status: diag.StatusSkipped}}
			return
		}
		l3Out, l3Trace = RunLayer3SPARC(ctx, sliceDir, m, sizes)
	}()
	go func() {
		defer wg.Done()
		l4Gates, l4Diags, l4Traces = RunLayer4(ctx, sliceDir, m, sizes)
	}()
	go func() {
		defer wg.Done()
		l5Gates, l5Diags = RunLayer5(ctx, sliceDir, m)
	}()
	wg.Wait()

	var diffOut gateOutput
	if m.Triage == "foreign_quarantine" {
		diffOut = gateOutput{
			Gate: diag.GateResult{
				Name:    "L4-diff-exec",
				Status:  diag.StatusSkipped,
				Summary: "skipped (foreign_quarantine thin shell)",
			},
		}
	} else {
		allTraces := make([]TraceResult, 0, 3+len(l4Traces))
		allTraces = append(allTraces, l4Traces...)
		allTraces = append(allTraces, l2Trace, l3Trace)
		if lf, err := contract.LoadLock(sliceDir); err == nil && len(lf.OracleDiffLines) > 0 {
			allTraces = append(allTraces, TraceResult{
				Gate:      "L0-brownfield-oracle",
				Arch:      "legacy-oracle",
				Ran:       true,
				ExitCode:  0,
				DiffLines: lf.OracleDiffLines,
			})
		}
		diffOut = RunDiffExec(allTraces)
	}

	if coreLockRan {
		rep.Gates = append(rep.Gates, coreLockOut.Gate)
		rep.Diagnostics = append(rep.Diagnostics, coreLockOut.Diags...)
	}
	if execOracleRan {
		rep.Gates = append(rep.Gates, execOracleOut.Gate)
		rep.Diagnostics = append(rep.Diagnostics, execOracleOut.Diags...)
	}
	rep.Gates = append(rep.Gates, l1Gates...)
	rep.Gates = append(rep.Gates, l2Out.Gate, l3Out.Gate)
	if contract.IsCxxTier(compliance) {
		otherL3 := "L3-sparc-user"
		if l3Out.Gate.Name == "L3-sparc-user" {
			otherL3 = "L3-sparc-leon3"
		}
		rep.Gates = append(rep.Gates, diag.GateResult{
			Name:    otherL3,
			Status:  diag.StatusSkipped,
			Summary: Classify(otherL3, compliance).Reason,
		})
	}
	rep.Gates = append(rep.Gates, l4Gates...)
	sizeOut := sizes.result()
	rep.Gates = append(rep.Gates, sizeOut.Gate, diffOut.Gate)
	rep.Diagnostics = append(rep.Diagnostics, sizeOut.Diags...)
	rep.Gates = append(rep.Gates, l5Gates...)

	rep.Diagnostics = append(rep.Diagnostics, l1Diags...)
	rep.Diagnostics = append(rep.Diagnostics, l2Out.Diags...)
	rep.Diagnostics = append(rep.Diagnostics, l3Out.Diags...)
	rep.Diagnostics = append(rep.Diagnostics, l4Diags...)
	rep.Diagnostics = append(rep.Diagnostics, diffOut.Diags...)
	rep.Diagnostics = append(rep.Diagnostics, l5Diags...)

	if isGNUTier(compliance) {
		invOut, inv := runL1GNUInventory(sliceDir, m)
		rep.Gates = append(rep.Gates, invOut.Gate)
		rep.Diagnostics = append(rep.Diagnostics, invOut.Diags...)
		if len(inv) > 0 {
			rep.GNUInventory = inv
			kinds := make([]string, 0, len(inv))
			for _, e := range inv {
				kinds = append(kinds, e.Kind)
			}
			rep.Claim = "none (uses GNU extensions: " + strings.Join(kinds, ", ") + ")"
		} else {
			rep.Claim = "MISRA C:2025"
		}
	}

	// CP 3.2 step 5: the tier x gate matrix decides what runs. Portable slices
	// (the default) are untouched: nothing is skipped, no finding is softened.
	if compliance != contract.CompliancePortable {
		rep.Gates, rep.Diagnostics = applyTierMatrix(compliance, rep.Gates, rep.Diagnostics)
	}

	for _, g := range rep.Gates {
		if g.Status == diag.StatusFail {
			rep.Status = diag.StatusFail
			break
		}
	}
	if compliance == contract.CompliancePortable {
		if len(rep.Diagnostics) > 0 {
			rep.Status = diag.StatusFail
		}
	} else if hasErrorDiagnostic(rep.Diagnostics) {
		// Advisory findings were downgraded to warnings; only errors fail.
		rep.Status = diag.StatusFail
	}

	applyFloorAndClaim(&rep, m)
	annotateGeneratedDiagnostics(sliceDir, m, rep.Diagnostics)
	stampProvenanceFor(ctx, rep.Gates, sdkPresent(), contract.IsCxxTier(m.EffectiveCompliance()))

	rep.SortAndDedupe()
	return rep
}

// RunVerifyFast runs only Layer 1 static/AST/MISRA checks for rapid agent feedback
// before running the full 22-gate hardware/sanitizer/CBMC verification suite.
func RunVerifyFast(ctx context.Context, sliceDir string, m *contract.Manifest) diag.Report {
	rep := diag.Report{
		Status:      diag.StatusPass,
		Phase:       diag.PhaseVerify,
		Slice:       m.Name,
		Gates:       make([]diag.GateResult, 0, 6),
		Diagnostics: make([]diag.Diagnostic, 0),
	}

	l1Gates, l1Diags := RunLayer1(ctx, sliceDir, m)
	rep.Gates = append(rep.Gates, l1Gates...)
	rep.Gates = append(rep.Gates, diag.GateResult{
		Name:    "L0-fast-mode",
		Status:  diag.StatusPass,
		Summary: "fast L1 pre-flight only; run full --phase verify before sign-off",
	})
	rep.Diagnostics = append(rep.Diagnostics, l1Diags...)

	for _, g := range rep.Gates {
		if g.Status == diag.StatusFail {
			rep.Status = diag.StatusFail
			break
		}
	}
	if len(rep.Diagnostics) > 0 {
		rep.Status = diag.StatusFail
	}

	applyFloorAndClaim(&rep, m)
	annotateGeneratedDiagnostics(sliceDir, m, rep.Diagnostics)
	stampProvenanceFor(ctx, rep.Gates, sdkPresent(), contract.IsCxxTier(m.EffectiveCompliance()))

	rep.SortAndDedupe()
	return rep
}

// VerifyGateNames lists the gates `check --phase verify --only <gate>` can
// rerun (CP 1.7). L4-gcc-* and L4-clang-* compile gates are also accepted by
// prefix (see IsVerifyGate).
var VerifyGateNames = []string{
	"L0-core-lock-verify", "L0-exec-oracle",
	"L1-c23-forward", "L1-clang", "L1-clang-tidy", "L1-cppcheck-misra", "L1-gcc", "L1-no-suppress", "L1-quarantine-shell", "L1-stamp-justified", "L1-tartarus-lint",
	"L2-dos",
	"L3-sparc-leon3", "L3-sparc-user",
	"L4-setup", "L4-asan-ubsan", asmCheckGate, "L4-coverage", "L4-diff-exec", "L4-msan", "L4-musl", "L4-negprobe", "L4-size", "L4-tsan", "L4-tysan", "L4-win-llp64",
	"L5-cbmc",
}

// IsVerifyGate reports whether gate can be rerun alone with --only.
func IsVerifyGate(gate string) bool {
	for _, g := range VerifyGateNames {
		if g == gate {
			return true
		}
	}
	return strings.HasPrefix(gate, "L4-gcc-") || strings.HasPrefix(gate, "L4-clang-")
}

// RunVerifyOnly (CP 1.7) reruns one verify gate: it runs only the layer that
// produces the gate and keeps that gate, its layer's setup gate and their
// diagnostics. L4-diff-exec and L4-size consume artifacts from L2, L3 and
// L4, so they rerun full verify and filter. It never touches the lock, state or ratchet.
func RunVerifyOnly(ctx context.Context, sliceDir string, m *contract.Manifest, gate string) diag.Report {
	var gs []diag.GateResult
	var ds []diag.Diagnostic
	switch {
	case gate == "L0-core-lock-verify":
		if out, ran := VerifyLockIntegrityWithCore(ctx, sliceDir); ran {
			gs, ds = []diag.GateResult{out.Gate}, out.Diags
		}
	case gate == "L0-exec-oracle":
		if out, ran := RunExecOracle(ctx, sliceDir, m); ran {
			gs, ds = []diag.GateResult{out.Gate}, out.Diags
		}
	case gate == "L4-diff-exec" || gate == sizeGate:
		full := RunVerify(ctx, sliceDir, m)
		gs, ds = full.Gates, full.Diagnostics
	case strings.HasPrefix(gate, "L1-"):
		gs, ds = RunLayer1(ctx, sliceDir, m)
	case gate == "L2-dos":
		out, _ := RunLayer2DOS(ctx, sliceDir, m)
		gs, ds = []diag.GateResult{out.Gate}, out.Diags
	case strings.HasPrefix(gate, "L3-"):
		out, _ := RunLayer3SPARC(ctx, sliceDir, m, nil)
		gs, ds = []diag.GateResult{out.Gate}, out.Diags
	case strings.HasPrefix(gate, "L4-"):
		gs, ds, _ = RunLayer4(ctx, sliceDir, m, nil)
	case strings.HasPrefix(gate, "L5-"):
		gs, ds = RunLayer5(ctx, sliceDir, m)
	}
	// Only L4 has a setup gate today; it explains a failed toolchain step.
	setup := map[string]string{"L4": "L4-setup"}[gate[:strings.Index(gate, "-")]]
	keep := func(name string) bool { return name == gate || (setup != "" && name == setup) }

	rep := diag.Report{
		Status:      diag.StatusPass,
		Phase:       diag.PhaseVerify,
		Slice:       m.Name,
		Gates:       make([]diag.GateResult, 0, 2),
		Diagnostics: make([]diag.Diagnostic, 0),
	}
	for _, g := range gs {
		if keep(g.Name) {
			rep.Gates = append(rep.Gates, g)
			if g.Status == diag.StatusFail {
				rep.Status = diag.StatusFail
			}
		}
	}
	for _, d := range ds {
		if keep(d.Gate) {
			rep.Diagnostics = append(rep.Diagnostics, d)
		}
	}
	// A gate that does not apply to this slice (env, triage) is reported as
	// skipped, never as a silent pass.
	produced := false
	for _, g := range rep.Gates {
		if g.Name == gate {
			produced = true
		}
	}
	if !produced {
		rep.Gates = append(rep.Gates, diag.GateResult{
			Name: gate, Status: diag.StatusSkipped,
			Summary: "gate does not run for this slice (its env, triage or toolchain excludes it)",
		})
	}

	applyFloorAndClaim(&rep, m)
	annotateGeneratedDiagnostics(sliceDir, m, rep.Diagnostics)
	stampProvenanceFor(ctx, rep.Gates, sdkPresent(), contract.IsCxxTier(m.EffectiveCompliance()))

	if len(rep.Diagnostics) > 0 {
		rep.Status = diag.StatusFail
	}
	rep.SortAndDedupe()
	return rep
}

func applyFloorAndClaim(rep *diag.Report, m *contract.Manifest) {
	if m.Triage == "foreign_quarantine" {
		rep.Coverage = &diag.FloorCoverage{Claim: "none", FloorSize: 0}
		rep.Claim = "none"
		rep.ClaimReason = "foreign_quarantine slices lose their compliance tier and make no MISRA C:2025 claim"
		return
	}
	rep.Coverage = diag.BuildFloorCoverage(m.EffectiveCompliance(), rep.Diagnostics)
	if rep.Coverage != nil && rep.Coverage.Claim == "none" {
		rep.Claim = "none"
		rep.ClaimReason = claimReason(m.EffectiveCompliance())
	}
}

// sanitizeDiagField strips control characters (including ANSI ESC/newlines)
// and caps length before interpolating manifest strings into diagnostic text.
func sanitizeDiagField(s string, maxLen int) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			continue
		}
		b.WriteRune(r)
		if maxLen > 0 && b.Len() >= maxLen {
			break
		}
	}
	return strings.TrimSpace(b.String())
}

// annotateGeneratedDiagnostics notes the generator tool, version, and input
// files on any diagnostic pointing at a manifest generated[] output (CP 4.7, Q7).
func annotateGeneratedDiagnostics(sliceDir string, m *contract.Manifest, diags []diag.Diagnostic) {
	if m == nil || len(m.Generated) == 0 {
		return
	}
	for i := range diags {
		g, ok := m.GeneratedForFile(sliceDir, diags[i].File)
		if !ok {
			continue
		}
		tool := sanitizeDiagField(g.Tool, 64)
		ver := sanitizeDiagField(g.Version, 64)
		const maxAnnotatedInputs = 8
		cleanInputs := make([]string, 0, len(g.Inputs))
		for _, in := range g.Inputs {
			if len(cleanInputs) >= maxAnnotatedInputs {
				cleanInputs = append(cleanInputs, "...")
				break
			}
			cleanInputs = append(cleanInputs, sanitizeDiagField(in, 120))
		}
		inputs := strings.Join(cleanInputs, ", ")
		sourceRef := inputs
		if sourceRef == "" {
			rawCmd := strings.TrimSpace(g.Command)
			sourceRef = sanitizeDiagField(rawCmd, 120)
			if len(rawCmd) > 120 && len(sourceRef) >= 3 {
				sourceRef = sourceRef[:len(sourceRef)-3] + "..."
			}
		}
		var tag string
		if sourceRef != "" {
			tag = fmt.Sprintf("[generated by %s %s from %s]", tool, ver, sourceRef)
		} else {
			tag = fmt.Sprintf("[generated by %s %s]", tool, ver)
		}
		if !strings.Contains(diags[i].Message, tag) {
			if strings.TrimSpace(diags[i].Message) == "" {
				diags[i].Message = tag
			} else {
				diags[i].Message = diags[i].Message + " " + tag
			}
		}
		fileRef := sanitizeDiagField(diags[i].File, 120)
		fromClause := ""
		if sourceRef != "" {
			fromClause = " from " + sourceRef
		}
		var note string
		if contract.IsTartarusOwnedGenerator(g.Tool) || contract.IsTartarusOwnedGenerator(g.Command) {
			note = fmt.Sprintf("Generated by %s %s%s. Fix the generator input/template so %s passes the slice's declared tier (Q7: Tartarus-owned generated code may never be quarantined).",
				tool, ver, fromClause, fileRef)
		} else {
			note = fmt.Sprintf("Generated by %s %s%s. Fix the generator input/template so %s passes the slice's declared tier, or quarantine the whole slice (triage='foreign_quarantine'; the slice loses its compliance tier and tier contagion applies; no per-file exemption).",
				tool, ver, fromClause, fileRef)
		}
		if !strings.Contains(diags[i].Hint, note) {
			if strings.TrimSpace(diags[i].Hint) == "" {
				diags[i].Hint = note
			} else {
				diags[i].Hint = diags[i].Hint + " " + note
			}
		}
	}
}

func claimReason(tier string) string {
	switch {
	case contract.IsCxxTier(tier):
		return "MISRA C:2025 does not cover C++"
	case tier == contract.ComplianceC23Strict:
		return "C23 is outside MISRA C:2025 scope"
	default:
		return ""
	}
}
