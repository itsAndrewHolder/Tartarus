package gates

import (
	"context"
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
	var l2Out, l3Out, coreLockOut gateOutput
	var coreLockRan bool
	var l2Trace, l3Trace TraceResult
	var l4Traces []TraceResult

	var wg sync.WaitGroup
	wg.Add(6)
	go func() {
		defer wg.Done()
		coreLockOut, coreLockRan = VerifyLockIntegrityWithCore(ctx, sliceDir)
	}()
	go func() {
		defer wg.Done()
		l1Gates, l1Diags = RunLayer1(ctx, sliceDir, m)
	}()
	go func() {
		defer wg.Done()
		l2Out, l2Trace = RunLayer2DOS(ctx, sliceDir, m)
	}()
	go func() {
		defer wg.Done()
		l3Out, l3Trace = RunLayer3SPARC(ctx, sliceDir, m)
	}()
	go func() {
		defer wg.Done()
		l4Gates, l4Diags, l4Traces = RunLayer4(ctx, sliceDir, m)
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
	rep.Gates = append(rep.Gates, l1Gates...)
	rep.Gates = append(rep.Gates, l2Out.Gate, l3Out.Gate)
	rep.Gates = append(rep.Gates, l4Gates...)
	rep.Gates = append(rep.Gates, diffOut.Gate)
	rep.Gates = append(rep.Gates, l5Gates...)

	rep.Diagnostics = append(rep.Diagnostics, l1Diags...)
	rep.Diagnostics = append(rep.Diagnostics, l2Out.Diags...)
	rep.Diagnostics = append(rep.Diagnostics, l3Out.Diags...)
	rep.Diagnostics = append(rep.Diagnostics, l4Diags...)
	rep.Diagnostics = append(rep.Diagnostics, diffOut.Diags...)
	rep.Diagnostics = append(rep.Diagnostics, l5Diags...)

	for _, g := range rep.Gates {
		if g.Status == diag.StatusFail {
			rep.Status = diag.StatusFail
			break
		}
	}
	if len(rep.Diagnostics) > 0 {
		rep.Status = diag.StatusFail
	}

	rep.SortAndDedupe()
	return rep
}

// RunVerifyFast runs only Layer 1 static/AST/MISRA checks for rapid agent feedback
// before running the full 18-gate hardware/sanitizer/CBMC verification suite.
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

	rep.SortAndDedupe()
	return rep
}
