package main

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/docker"
	"github.com/itsAndrewHolder/Tartarus/internal/gates"
	"github.com/itsAndrewHolder/Tartarus/internal/gates/standin"
)

// runAmendJSON runs cmdAmend with --json and returns its exit code and report.
func runAmendJSON(t *testing.T, dir string) (int, diag.Report) {
	t.Helper()
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout := os.Stdout
	os.Stdout = w
	code := cmdAmend([]string{dir, "--reason", "CP 8.21d amend guard test", "--json", "--image", "tartarus:test"})
	os.Stdout = stdout
	w.Close()
	raw, _ := io.ReadAll(r)
	r.Close()
	var rep diag.Report
	if err := json.Unmarshal(raw, &rep); err != nil {
		t.Fatalf("amend report: %v\n%s", err, raw)
	}
	return code, rep
}

func hasRule(rep diag.Report, rule string) bool {
	return slices.ContainsFunc(rep.Diagnostics, func(d diag.Diagnostic) bool { return d.RuleID == rule })
}

// TestAmendGuards (CP 8.21d): tartarus amend refuses (b) while a recorded
// review is stale against the manifest or sources (T-AMEND-REVIEW-STALE,
// checked first: re-recording it changes the bytes Layer 1 is keyed on) and
// (a) while the gate cache holds no clean layer1 invocation for the slice's
// current bytes (T-AMEND-L1-FIRST); it amends once both are fixed, and a
// later byte change needs a new Layer 1 pass. The layer1 entry is stored the
// way check --fast stores it (a verify-fast run), which proves the two share
// one key. There is no override flag.
func TestAmendGuards(t *testing.T) {
	dir := copyOsCheckSlice(t)
	t.Setenv("TARTARUS_CACHE_DIR", t.TempDir())
	// A fresh amendment budget: the copy carries core/t_os's own history, in
	// its state file and in its lock (CP 9.13a).
	freshBudget(t, dir, 0)
	m, err := contract.LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	if review, err := contract.LoadReview(dir); err != nil || review == nil || len(review.Directives) == 0 {
		t.Fatalf("core/t_os must carry a review record for this test: %v", err)
	}

	const imageID = "sha256:cp821d-amend-guard"
	sandboxCalls := 0
	origEnsure, origInspect, origSandbox, origFiles := ensureImage, inspectVerifyImageFn, amendSandboxFn, imageFiles
	t.Cleanup(func() {
		ensureImage, inspectVerifyImageFn, amendSandboxFn, imageFiles = origEnsure, origInspect, origSandbox, origFiles
	})
	files := testImageFiles(t)
	imageFiles = func(context.Context, string, int) *gates.ImageFiles { return files }
	ensureImage = func(context.Context, string, io.Writer) error { return nil }
	inspectVerifyImageFn = func(context.Context, string) (string, int, error) { return imageID, 2, nil }
	amendSandboxFn = func(_ context.Context, _ string, _ string, _ []docker.DepMount, args ...string) (diag.Report, error) {
		sandboxCalls++
		if len(args) == 0 || args[0] != "amend" {
			t.Errorf("sandbox args %v: want amend ...", args)
		}
		return diag.Report{Status: diag.StatusPass, Phase: diag.PhaseContract, Slice: m.Name}, nil
	}

	// storeLayer1 stores clean halves of Layer 1 (both unless named) for the
	// current bytes through a verify-fast run, as check --fast does. Layer 1 is
	// the real one, with stand-ins for its tools: a stored half needs every
	// gate, each with what it looked at (CP 9.13h; the last cases of (a)).
	forget := func(gs []diag.GateResult) []diag.GateResult { return gs }
	storeLayer1 := func(halves ...string) {
		t.Helper()
		if halves == nil {
			halves = []string{"layer1-tools", "layer1"}
		}
		deps, depFlags, depDiags := resolveHostCheckMounts(dir, m)
		if len(depDiags) > 0 {
			t.Fatalf("deps: %+v", depDiags)
		}
		stored := gates.VerifyInvocations{}
		t.Run("layer1", func(t *testing.T) {
			standin.Tools(t, func(string) string { return standin.Answering })
			ran := gates.RunVerifyFastWith(context.Background(), dir, m, gates.VerifyInvocations{}, "")
			for _, half := range halves {
				result, ok := ran.Invocations[half]
				if !ok {
					t.Fatalf("Layer 1 did not pass: %+v", ran.Report)
				}
				result.Confined, result.Gates = true, forget(result.Gates)
				stored[half] = result
			}
		})
		input := func() (gates.CacheInput, error) {
			dependencies := map[string]string{}
			for _, dep := range deps {
				tree, err := gates.CacheTreeDigest(dep.HostDir)
				if err != nil {
					return gates.CacheInput{}, err
				}
				dependencies[dep.Name] = tree
			}
			return checkCacheInput(dir, m, imageID, files, append([]string{"verify-fast"}, depFlags...), dependencies)
		}
		if _, err := input(); err != nil {
			t.Fatalf("cache input (is the gate code table fresh? make build): %v", err)
		}
		_, err := gates.RunVerifyCached(context.Background(), gates.DefaultGateCache(), input, "verify-fast",
			func(gates.VerifyInvocations) (gates.VerifyCacheResponse, error) {
				return gates.VerifyCacheResponse{
					Report:      diag.Report{Status: diag.StatusPass, Phase: diag.PhaseVerify, Slice: m.Name},
					Invocations: stored,
					Uncacheable: true,
				}, nil
			})
		if err != nil {
			t.Fatal(err)
		}
	}
	src := filepath.Join(dir, "t_os.c")
	appendComment := func(text string) {
		t.Helper()
		f, err := os.OpenFile(src, os.O_WRONLY|os.O_APPEND, 0)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.WriteString("/* " + text + " */\n"); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}

	// (a) No Layer 1 pass yet on these bytes, or a pass of one half only.
	for _, halves := range [][]string{nil, {"layer1"}, {"layer1-tools"}} {
		t.Setenv("TARTARUS_CACHE_DIR", t.TempDir())
		if halves != nil {
			storeLayer1(halves...)
		}
		if code, rep := runAmendJSON(t, dir); code == 0 || !hasRule(rep, "T-AMEND-L1-FIRST") {
			t.Fatalf("(a) with %v stored: want T-AMEND-L1-FIRST, got exit %d: %+v", halves, code, rep.Diagnostics)
		}
	}
	t.Setenv("TARTARUS_CACHE_DIR", t.TempDir())
	for what, lose := range map[string]func([]diag.GateResult) []diag.GateResult{
		"does not say what it looked at": func(gs []diag.GateResult) []diag.GateResult {
			gs = slices.Clone(gs)
			for i := range gs {
				gs[i].Account = nil
			}
			return gs
		},
		"lacks a gate": func(gs []diag.GateResult) []diag.GateResult { return gs[1:] },
	} {
		t.Setenv("TARTARUS_CACHE_DIR", t.TempDir())
		forget = lose
		storeLayer1()
		if code, rep := runAmendJSON(t, dir); code == 0 || !hasRule(rep, "T-AMEND-L1-FIRST") {
			t.Fatalf("(a) a stored pass that %s: want T-AMEND-L1-FIRST, got exit %d: %+v", what, code, rep.Diagnostics)
		}
	}
	forget = func(gs []diag.GateResult) []diag.GateResult { return gs }
	t.Setenv("TARTARUS_CACHE_DIR", t.TempDir())

	// (b) A source edit leaves the review stale; it is named first even
	// once Layer 1 has passed on the new bytes.
	appendComment("edited after the review")
	storeLayer1()
	code, rep := runAmendJSON(t, dir)
	if code == 0 || !hasRule(rep, "T-AMEND-REVIEW-STALE") || hasRule(rep, "T-AMEND-L1-FIRST") {
		t.Fatalf("(b) want T-AMEND-REVIEW-STALE only, got exit %d: %+v", code, rep.Diagnostics)
	}
	if sandboxCalls != 0 {
		t.Fatalf("a refused amendment ran the sandbox %d time(s)", sandboxCalls)
	}

	// Re-recording the review changes the bytes: Layer 1 must pass again.
	review, _ := contract.LoadReview(dir)
	for id, entry := range review.Directives {
		if err := contract.WriteReview(dir, m, id, entry.Evidence, entry.Reviewer, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if code, rep := runAmendJSON(t, dir); code == 0 || !hasRule(rep, "T-AMEND-L1-FIRST") {
		t.Fatalf("after re-recording the review, want T-AMEND-L1-FIRST, got exit %d: %+v", code, rep.Diagnostics)
	}

	// Both fixed, but another amendment finishes while this one runs (CP
	// 9.13a): refused, so two amendments never share one number.
	storeLayer1()
	plain := amendSandboxFn
	amendSandboxFn = func(ctx context.Context, image, d string, deps []docker.DepMount, args ...string) (diag.Report, error) {
		if err := contract.SaveState(dir, &contract.State{Amendments: []contract.Amendment{{Reason: "the other one"}}}); err != nil {
			t.Error(err)
		}
		return plain(ctx, image, d, deps, args...)
	}
	lockBefore, _ := os.ReadFile(filepath.Join(dir, contract.LockFilename))
	if code, rep := runAmendJSON(t, dir); code == 0 || !hasRule(rep, "T-L0-LOCK") {
		t.Fatalf("want a refused concurrent amendment, got exit %d: %+v", code, rep.Diagnostics)
	}
	if after, _ := os.ReadFile(filepath.Join(dir, contract.LockFilename)); string(after) != string(lockBefore) {
		t.Fatal("the refused concurrent amendment changed the lock")
	}
	amendSandboxFn, sandboxCalls = plain, 0
	freshBudget(t, dir, 0)

	// The amendment runs.
	code, rep = runAmendJSON(t, dir)
	if code != 0 || rep.Status != diag.StatusPass || rep.Amendments != 1 || sandboxCalls != 1 {
		t.Fatalf("want an amendment (exit 0, amendments 1, one sandbox run), got exit %d, amendments %d, sandbox %d: %+v",
			code, rep.Amendments, sandboxCalls, rep.Diagnostics)
	}

	// CP 9.13a: the amendment is counted in the lock, so it stays spent (and
	// the report warns) once the state file is gone.
	if lf, err := contract.LoadLock(dir); err != nil || lf.AmendmentsSpent == nil || *lf.AmendmentsSpent != 1 {
		t.Fatalf("the amended lock must record 1 spent amendment: %+v %v", lf, err)
	}
	if err := os.Remove(filepath.Join(dir, contract.StateFilename)); err != nil {
		t.Fatal(err)
	}

	// Exact bytes: any later edit needs a new pass (the review goes stale
	// with it and is named first).
	appendComment("edited after the amendment")
	if code, rep := runAmendJSON(t, dir); code == 0 || !hasRule(rep, "T-AMEND-REVIEW-STALE") || rep.Amendments != 1 || !hasRule(rep, "T-L0-STATE") {
		t.Fatalf("after a new edit and a lost state file, want a refusal that counts 1 amendment and warns, got exit %d, amendments %d: %+v", code, rep.Amendments, rep.Diagnostics)
	}

	// No bypass flag exists.
	if code := cmdAmend([]string{dir, "--reason", "x", "--force"}); code == 0 {
		t.Fatal("amend accepted --force")
	}
}

// TestFastSharesLayer1Key (CP 8.21d): check --fast is keyed with the verify
// mode, so its layer1 entry is the full verify's, while its report keeps its
// own entry; it goes through the cache (no bypass), and on a drifted contract
// it still runs Layer 1 and fails with the lock finding.
func TestFastSharesLayer1Key(t *testing.T) {
	dir := copyOsCheckSlice(t)
	m, err := contract.LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	files := testImageFiles(t)
	fast, err := checkCacheInput(dir, m, "sha256:x", files, []string{"verify-fast", "--dep=t_u64"}, map[string]string{"t_u64": "d"})
	if err != nil {
		t.Fatalf("cache input (make build first?): %v", err)
	}
	full, err := checkCacheInput(dir, m, "sha256:x", files, []string{"verify", "--dep=t_u64"}, map[string]string{"t_u64": "d"})
	if err != nil {
		t.Fatal(err)
	}
	for _, half := range []string{"layer1-tools", "layer1"} {
		if gates.Key(fast, half) != gates.Key(full, half) {
			t.Fatalf("verify-fast and verify must share the %s key", half)
		}
		byImage := full
		byImage.Files = nil
		if gates.Key(fast, half) == gates.Key(byImage, half) {
			t.Errorf("the content of the image's files is not in the %s key", half)
		}
	}
	if gates.Key(fast, "verify-fast") == gates.Key(full, "verify") {
		t.Fatal("the verify-fast report must keep its own key")
	}

	var gotArgs []string
	var gotBypass bool
	calls := 0
	origEnsure, origRun := ensureImage, runCheckGatesFn
	t.Cleanup(func() { ensureImage, runCheckGatesFn = origEnsure, origRun })
	ensureImage = func(context.Context, string, io.Writer) error { return nil }
	runCheckGatesFn = func(_ context.Context, _ string, _ string, m *contract.Manifest, _ []docker.DepMount, args []string, bypass bool) (diag.Report, error) {
		calls++
		gotArgs, gotBypass = args, bypass
		return diag.Report{Status: diag.StatusPass, Phase: diag.PhaseVerify, Slice: m.Name,
			Gates: []diag.GateResult{{Name: "L1-gcc", Status: diag.StatusPass}, {Name: "L0-fast-mode", Status: diag.StatusPass}}}, nil
	}
	run := func(args ...string) diag.Report {
		r, w, _ := os.Pipe()
		stdout := os.Stdout
		os.Stdout = w
		cmdCheck(append([]string{dir, "--json", "--image", "tartarus:test"}, args...))
		os.Stdout = stdout
		w.Close()
		raw, _ := io.ReadAll(r)
		var rep diag.Report
		_ = json.Unmarshal(raw, &rep)
		return rep
	}
	if rep := run("--fast"); rep.Status != diag.StatusPass || gotBypass || gotArgs[0] != "verify-fast" {
		t.Fatalf("--fast: status %s bypass %v args %v", rep.Status, gotBypass, gotArgs)
	}
	if run("--fast", "--no-cache"); !gotBypass {
		t.Fatal("--fast --no-cache must bypass the cache")
	}
	// Drift the contract (the header is locked): --fast still runs Layer 1.
	if err := os.WriteFile(filepath.Join(dir, m.Header), append(mustRead(t, filepath.Join(dir, m.Header)), "/* drift */\n"...), 0o644); err != nil {
		t.Fatal(err)
	}
	before := calls
	rep := run("--fast")
	if calls != before+1 || rep.Status != diag.StatusFail || len(rep.Gates) == 0 || rep.Gates[0].Name != "L0-contract-lock" {
		t.Fatalf("--fast on a drifted contract: calls %d->%d, report %+v", before, calls, rep)
	}
	before = calls
	if rep := run(); calls != before || rep.Status == diag.StatusPass {
		t.Fatalf("a full verify on a drifted contract must stop before the runner: calls %d->%d, status %s", before, calls, rep.Status)
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// testImageFiles is what a check knows of an image: the content of its files
// by part, as image-files prints it.
func testImageFiles(t *testing.T) *gates.ImageFiles {
	t.Helper()
	files, err := gates.WalkImage(context.Background(), t.TempDir(), nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	files.Config = strings.Repeat("c", 64)
	if !files.Valid() {
		t.Fatalf("not a usable record: %+v", files)
	}
	return files
}
