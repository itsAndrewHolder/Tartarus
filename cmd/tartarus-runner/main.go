package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/exportcheck"
	"github.com/itsAndrewHolder/Tartarus/internal/gates"
	"github.com/itsAndrewHolder/Tartarus/internal/l5timing"
	"github.com/itsAndrewHolder/Tartarus/internal/opencode"
)

type stringListFlag []string

func (s *stringListFlag) String() string {
	return strings.Join(*s, ",")
}

func (s *stringListFlag) Set(v string) error {
	if strings.TrimSpace(v) != "" {
		*s = append(*s, strings.TrimSpace(v))
	}
	return nil
}

func emitReport(rep diag.Report) int {
	l5timing.FlushToStderr(l5timing.Path())
	diag.Stamp(&rep)
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(rep); err != nil {
		fmt.Fprintf(os.Stderr, "encode report: %v\n", err)
		return 2
	}
	if rep.Status != diag.StatusPass {
		return 1
	}
	return 0
}

//tartarus:closure shared
func emitVerifyCacheResponse(response gates.VerifyCacheResponse) int {
	l5timing.FlushToStderr(l5timing.Path())
	response.Report.StampShape()
	if err := json.NewEncoder(os.Stdout).Encode(response); err != nil {
		fmt.Fprintf(os.Stderr, "encode cache response: %v\n", err)
		return 2
	}
	if response.Status != diag.StatusPass {
		return 1
	}
	return 0
}

// loadGateSlice loads the slice and its mounted dependencies as every gate
// sees them and applies the tier firewall; a non-nil report is the failure
// to emit (a shared closure root of every gate, CP 7.19e).
//
//tartarus:closure shared
func loadGateSlice(sub, sliceDir, depsDir string, depNames, spillDepNames []string) (*contract.Manifest, *diag.Report) {
	m, err := contract.LoadManifestInSandbox(sliceDir)
	if err != nil {
		ruleID := contract.ManifestRuleID(err)
		file := ""
		if ruleID == contract.FeatureMacroRuleID {
			file = contract.ManifestFilename
		}
		rep := diag.Report{
			Status: diag.StatusFail,
			Phase:  sub,
			Diagnostics: []diag.Diagnostic{{
				Gate:     "L0-manifest",
				Tool:     "tartarus-runner",
				RuleID:   ruleID,
				Severity: "error",
				File:     file,
				Message:  err.Error(),
			}},
		}
		return nil, &rep
	}

	spillSet := make(map[string]bool, len(spillDepNames))
	for _, dn := range spillDepNames {
		spillSet[dn] = true
	}
	for _, dn := range append(append([]string(nil), depNames...), spillDepNames...) {
		depPath := filepath.Join(depsDir, dn)
		dm, derr := contract.LoadManifestInSandbox(depPath)
		if derr != nil || dm.Name != dn {
			msg := fmt.Sprintf("load mounted dep %q from %s: %v", dn, depPath, derr)
			if derr == nil {
				msg = fmt.Sprintf("mounted dep name mismatch: expected %q, got %q", dn, dm.Name)
			}
			rep := diag.Report{
				Status: diag.StatusFail,
				Phase:  sub,
				Slice:  m.Name,
				Diagnostics: []diag.Diagnostic{{
					Gate:     "L0-deps",
					Tool:     "tartarus-runner",
					RuleID:   "T-L0-DEPS",
					Severity: "error",
					Message:  msg,
				}},
			}
			return nil, &rep
		}
		rd := contract.ResolvedDep{
			Name:     dn,
			Dir:      depPath,
			Manifest: dm,
		}
		if spillSet[dn] {
			m.SpillDeps = append(m.SpillDeps, rd)
		} else {
			m.ResolvedDeps = append(m.ResolvedDeps, rd)
		}
	}
	// Tier firewall (CP 3.10) for a runner started directly: the mounts
	// are the flattened transitive closure, and the root may be no less
	// portable than any of them (with every edge monotone this is the
	// same verdict as the host's per-edge check).
	var tierDiags []diag.Diagnostic
	for _, rd := range append(append([]contract.ResolvedDep(nil), m.ResolvedDeps...), m.SpillDeps...) {
		for _, e := range contract.CheckDepEdge(m, rd.Manifest) {
			tierDiags = append(tierDiags, diag.Diagnostic{
				Gate: "L0-deps", Tool: "tartarus-runner", RuleID: e.RuleID(),
				Severity: "error", File: contract.ManifestFilename, Message: e.Message(), Hint: e.Hint(),
			})
		}
	}
	if len(tierDiags) > 0 {
		return nil, &diag.Report{Status: diag.StatusFail, Phase: sub, Slice: m.Name, Diagnostics: tierDiags}
	}
	return m, nil
}

// main is the runner: the whole runner's code keys every gate name the
// registry does not hold (CP 7.19e).
//
//tartarus:closure runner
func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: tartarus-runner <doctor|contract|amend|verify|verify-fast|verify-only|bench|triage> [--slice-dir=/workspace/src]")
		os.Exit(2)
	}

	ctx := context.Background()
	sub := os.Args[1]

	switch sub {
	case "doctor":
		rep := gates.RunDoctor(ctx)
		os.Exit(emitReport(rep))

	case "impl-profile":
		// CP 2.10: the Dir 1.1 implementation-defined profile, as JSON.
		prof := gates.RunImplProfile(ctx)
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(prof); err != nil {
			fmt.Fprintf(os.Stderr, "encode impl profile: %v\n", err)
			os.Exit(1)
		}
		os.Exit(0)

	case "image-files":
		// CP 9.13e: the content of this image by part, as JSON; with --list
		// one line per file (tests).
		fs := flag.NewFlagSet("image-files", flag.ExitOnError)
		listFiles := fs.Bool("list", false, "print every file with its part and digest (tests)")
		_ = fs.Parse(os.Args[2:])
		mounts, err := gates.MountPoints()
		if err != nil {
			fmt.Fprintf(os.Stderr, "image-files: %v\n", err)
			os.Exit(1)
		}
		enc := json.NewEncoder(os.Stdout)
		var list func(gates.ImageFileEntry)
		if *listFiles {
			list = func(e gates.ImageFileEntry) { _ = enc.Encode(e) }
		}
		files, err := gates.WalkImage(ctx, "/", mounts, list)
		if err == nil && !*listFiles {
			err = enc.Encode(files)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "image-files: %v\n", err)
			os.Exit(1)
		}
		os.Exit(0)

	case "triage":
		fs := flag.NewFlagSet("triage", flag.ExitOnError)
		rootDir := fs.String("root", "/workspace/src", "root directory to scan")
		_ = fs.Parse(os.Args[2:])
		tr := gates.RunTriage(ctx, *rootDir)
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(tr); err != nil {
			fmt.Fprintf(os.Stderr, "encode triage report: %v\n", err)
			os.Exit(2)
		}
		if tr.Status != diag.StatusPass {
			os.Exit(1)
		}
		os.Exit(0)

	case "adopt":
		fs := flag.NewFlagSet("adopt", flag.ExitOnError)
		projectDir := fs.String("project-dir", "/workspace/src", "adopted project directory inside container")
		hostDir := fs.String("host-dir", "", "optional host project path for rebasing absolute compdb paths")
		fuzzHarness := fs.String("fuzz", "", "optional relative fuzz harness path inside project")
		_ = fs.Parse(os.Args[2:])
		ar := gates.RunAdopt(ctx, *projectDir, gates.AdoptOptions{
			HostDir:     *hostDir,
			FuzzHarness: *fuzzHarness,
		})
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(ar); err != nil {
			fmt.Fprintf(os.Stderr, "encode adopt report: %v\n", err)
			os.Exit(2)
		}
		if ar.Status != diag.StatusPass {
			os.Exit(1)
		}
		os.Exit(0)

	case "adopt-cpp17-hpp":
		fs := flag.NewFlagSet("adopt-cpp17-hpp", flag.ExitOnError)
		dir := fs.String("dir", "/workspace/src", "exported bundle directory inside container")
		hpp := fs.String("hpp", "", "exported <slice>.hpp filename to compile as C++17")
		_ = fs.Parse(os.Args[2:])
		g, ds := gates.RunCpp17ConsumerCheck(ctx, *dir, *hpp)
		status := diag.StatusPass
		if g.Status != diag.StatusPass {
			status = diag.StatusFail
		}
		rep := diag.Report{
			Status:      status,
			Phase:       diag.PhaseAdopt,
			Gates:       []diag.GateResult{g},
			Diagnostics: ds,
		}
		os.Exit(emitReport(rep))

	case "migrate-extract":
		fs := flag.NewFlagSet("migrate-extract", flag.ExitOnError)
		sliceDir := fs.String("slice-dir", "/workspace/src", "slice directory inside container")
		toTier := fs.String("to", contract.CompliancePortable, "target compliance tier")
		_ = fs.Parse(os.Args[2:])
		if !contract.ValidCompliance(*toTier) {
			fmt.Fprintf(os.Stderr, "migrate-extract: invalid --to tier %q\n", *toTier)
			os.Exit(2)
		}
		m, err := contract.LoadManifest(*sliceDir)
		if err != nil {
			ruleID := contract.ManifestRuleID(err)
			file := ""
			if ruleID == contract.FeatureMacroRuleID {
				file = contract.ManifestFilename
			}
			rep := gates.MigrateReport{
				ReportSchema: diag.ReportSchemaVersion,
				Status:       diag.StatusFail,
				Phase:        "migrate",
				ToTier:       *toTier,
				Extract:      true,
				DryRun:       true,
				Edits:        []gates.MigrateEdit{},
				Diagnostics: []diag.Diagnostic{{
					Gate: "L0-manifest", Tool: "tartarus-runner", RuleID: ruleID,
					Severity: "error", File: file, Message: err.Error(),
				}},
			}
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			_ = enc.Encode(rep)
			os.Exit(1)
		}
		rep := gates.RunMigrateExtract(ctx, *sliceDir, m, gates.MigrateOptions{
			ToTier:  *toTier,
			DryRun:  true,
			Extract: true,
		})
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(rep); err != nil {
			fmt.Fprintf(os.Stderr, "encode migrate report: %v\n", err)
			os.Exit(2)
		}
		if rep.Status != diag.StatusPass {
			os.Exit(1)
		}
		os.Exit(0)

	case "build":
		os.Exit(runBuildCommand(ctx, os.Args[2:]))

	case "export-check":
		fs := flag.NewFlagSet(sub, flag.ExitOnError)
		dir := fs.String("dir", exportcheck.MountDir, "staged export inside container")
		_ = fs.Parse(os.Args[2:])
		os.Exit(emitReport(gates.RunExportCheck(ctx, *dir, func(sliceDir, depsDir string, deps []string) (*contract.Manifest, *diag.Report) {
			return loadGateSlice(sub, sliceDir, depsDir, deps, nil)
		})))

	case "bench", "contract", "amend", "verify", "verify-fast", "verify-only", "opencode", "inline-scan":
		fs := flag.NewFlagSet(sub, flag.ExitOnError)
		sliceDir := fs.String("slice-dir", "/workspace/src", "slice directory inside container")
		depsDir := fs.String("deps-dir", "/deps", "mounted dependencies base directory inside container")
		var depNames, spillDepNames stringListFlag
		fs.Var(&depNames, "dep", "mounted dependency slice name (repeatable)")
		fs.Var(&spillDepNames, "spill-dep", "mounted slice only the L4-spill program links (repeatable, CP 7.19)")
		lintBench := fs.Bool("lint-only", false, "bench: lint the shared Tier 0 harness without timing")
		benchAA := fs.Bool("aa", false, "bench: measure 20 paired runs of the same binary")
		assertFixes := fs.Bool("assert-fixes", false, "collect assertion migration type information")
		onlyGate := fs.String("gate", "", "verify-only: the one gate to rerun (CP 1.7)")
		deleteSites := fs.String("delete-sites", "", "opencode: comma-separated t_hot_assert site ids to delete (CP 6.8 --release-hotpath)")
		var cacheInput, noFormal bool
		var laneProfile, invocation string
		if sub == "verify" || sub == "verify-fast" {
			// CP 8.21d: verify-fast replays and returns the layer1 invocation.
			fs.BoolVar(&cacheInput, "cache-input", false, "read cached verify invocations from stdin")
		}
		if sub == "verify" {
			fs.BoolVar(&noFormal, "no-formal", false, "defer L5-cbmc (check --no-formal, CP 7.12a)")
			fs.StringVar(&invocation, "invocation", "", "run one invocation of the gate registry (tests only, CP 9.13e)")
		}
		if sub == "verify" || sub == "verify-only" {
			fs.StringVar(&laneProfile, "lane-profile", "", "os_decl facts of a test-only lane profile (check --lane-profile, CP 7.13)")
		}
		_ = fs.Parse(os.Args[2:])
		verifyOpts := gates.VerifyOptions{NoFormal: noFormal}
		if laneProfile != "" {
			facts, err := gates.DecodeLaneProfile(laneProfile)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			restore, err := gates.SetLaneProfile(facts)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			defer restore()
			verifyOpts.LaneProfile = facts
		}

		m, failed := loadGateSlice(sub, *sliceDir, *depsDir, depNames, spillDepNames)
		if failed != nil {
			os.Exit(emitReport(*failed))
		}

		if invocation != "" {
			v, err := gates.RunInvocation(ctx, *sliceDir, m, invocation)
			if err == nil {
				err = json.NewEncoder(os.Stdout).Encode(v)
			}
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			return
		}

		if sub == "opencode" {
			var overlay opencode.Overlay
			var err error
			if *deleteSites != "" {
				overlay, err = gates.HotpathOverlay(ctx, *sliceDir, m, strings.Split(*deleteSites, ","))
			} else {
				overlay, err = gates.AssertionOverlay(ctx, *sliceDir, m)
			}
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			if err := json.NewEncoder(os.Stdout).Encode(overlay); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			return
		}

		if sub == "inline-scan" {
			funcs, err := gates.InlineScan(ctx, *sliceDir, m)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			if err := json.NewEncoder(os.Stdout).Encode(funcs); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			return
		}

		if sub == "bench" {
			var bench gates.BenchReport
			if *lintBench {
				bench = gates.LintBenchHarness(ctx)
			} else {
				var err error
				bench, err = gates.RunBench(ctx, *sliceDir, m, *benchAA)
				if err != nil {
					bench = gates.BenchReport{Status: diag.StatusFail, Error: err.Error()}
				}
			}
			if err := json.NewEncoder(os.Stdout).Encode(bench); err != nil {
				fmt.Fprintf(os.Stderr, "encode bench report: %v\n", err)
				os.Exit(2)
			}
			if bench.Status != diag.StatusPass {
				os.Exit(1)
			}
			return
		}

		if cacheInput {
			const maxCacheInput = 32 << 20
			raw, err := io.ReadAll(io.LimitReader(os.Stdin, maxCacheInput+1))
			var input gates.VerifyCacheInput
			if err == nil && len(raw) <= maxCacheInput {
				input, err = gates.DecodeVerifyCacheInput(raw)
			}
			if err != nil || len(raw) > maxCacheInput {
				fmt.Fprintln(os.Stderr, "ignoring invalid verify cache input")
				var response gates.VerifyCacheResponse
				if sub == "verify-fast" {
					response = gates.VerifyCacheResponse{Report: gates.RunVerifyFast(ctx, *sliceDir, m, *assertFixes)}
				} else {
					response = gates.RunVerifyInvocationsWith(ctx, *sliceDir, m, nil, verifyOpts)
				}
				response.Uncacheable = true
				os.Exit(emitVerifyCacheResponse(response))
			}
			if sub == "verify-fast" {
				// The host never sends cache input with --assert-fixes (its
				// layer1 is not the full verify's); refuse the mix rather than
				// drop the flag.
				if *assertFixes {
					fmt.Fprintln(os.Stderr, "verify-fast: --cache-input and --assert-fixes do not combine")
					os.Exit(2)
				}
				os.Exit(emitVerifyCacheResponse(gates.RunVerifyFastWith(ctx, *sliceDir, m, input.Invocations, input.LintTool)))
			}
			verifyOpts.LintTool = input.LintTool
			// CP 7.17a: --no-formal never stores or reuses a proof (L5 is deferred).
			if !noFormal {
				verifyOpts.Proofs = gates.NewProofSessionAudit(input.Proofs, input.Audit)
				verifyOpts.Proofs.StreamTo(os.Stderr, input.Seal)
			}
			// CP 8.21e: program runs keyed by what runs (a lane-profile run
			// is a test build: it is never cached, so it reuses nothing).
			if laneProfile == "" {
				verifyOpts.Execs = gates.NewExecSession(input.Execs, input.Audit)
			}
			os.Exit(emitVerifyCacheResponse(gates.RunVerifyInvocationsWith(ctx, *sliceDir, m, input.Invocations, verifyOpts)))
		}

		var rep diag.Report
		switch sub {
		case "contract":
			rep = gates.RunContract(ctx, *sliceDir, m)
		case "amend":
			rep = gates.RunAmend(ctx, *sliceDir, m)
		case "verify-fast":
			rep = gates.RunVerifyFast(ctx, *sliceDir, m, *assertFixes)
		case "verify-only":
			if !gates.IsVerifyGate(*onlyGate) {
				fmt.Fprintf(os.Stderr, "unknown gate %q; valid: %s\n", *onlyGate, strings.Join(gates.VerifyGateNames, ", "))
				os.Exit(2)
			}
			rep = gates.RunVerifyOnly(ctx, *sliceDir, m, *onlyGate)
			if laneProfile != "" {
				rep.LaneProfile = laneProfile
			}
		default:
			rep = gates.RunVerifyInvocationsWith(ctx, *sliceDir, m, nil, verifyOpts).Report
		}
		os.Exit(emitReport(rep))

	default:
		fmt.Fprintf(os.Stderr, "unknown runner subcommand %q\n", sub)
		os.Exit(2)
	}
}

func runBuildCommand(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("build", flag.ContinueOnError)
	sliceDir := fs.String("slice-dir", "/workspace/src", "slice directory inside container")
	depsDir := fs.String("deps-dir", "/deps", "mounted dependencies base directory inside container")
	var depNames stringListFlag
	fs.Var(&depNames, "dep", "mounted dependency slice name (repeatable)")
	target := fs.String("target", gates.BuildTargetNative, "build target: native, dos, or sparc")
	ver := fs.String("version", "", "Tartarus CLI version for BUILD.json breadcrumb")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	tgt := strings.ToLower(strings.TrimSpace(*target))
	if !gates.ValidBuildTarget(tgt) {
		fmt.Fprintf(os.Stderr, "invalid --target %q (expected one of: %s)\n", *target, strings.Join(gates.BuildTargets, ", "))
		return 2
	}

	emitBuild := func(payload gates.BuildSandboxPayload) int {
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(payload); err != nil {
			fmt.Fprintf(os.Stderr, "encode build payload: %v\n", err)
			return 2
		}
		if payload.Report.Status != diag.StatusPass {
			return 1
		}
		return 0
	}

	m, err := contract.LoadManifestInSandbox(*sliceDir)
	if err != nil {
		payload := gates.BuildSandboxPayload{
			Report: gates.BuildReport{
				ReportSchema: diag.ReportSchemaVersion,
				Status:       diag.StatusFail,
				Phase:        gates.BuildPhase,
				Target:       tgt,
				Summary:      err.Error(),
				Artifacts:    []string{},
				Diagnostics: []diag.Diagnostic{{
					Gate:     "L0-manifest",
					Tool:     "tartarus-runner",
					RuleID:   "T-BUILD-MANIFEST",
					Severity: "error",
					File:     contract.ManifestFilename,
					Message:  err.Error(),
				}},
			},
		}
		return emitBuild(payload)
	}

	for _, dn := range depNames {
		depPath := filepath.Join(*depsDir, dn)
		dm, derr := contract.LoadManifestInSandbox(depPath)
		if derr != nil || dm.Name != dn {
			msg := fmt.Sprintf("load mounted dep %q from %s: %v", dn, depPath, derr)
			if derr == nil {
				msg = fmt.Sprintf("mounted dep name mismatch: expected %q, got %q", dn, dm.Name)
			}
			payload := gates.BuildSandboxPayload{
				Report: gates.BuildReport{
					ReportSchema: diag.ReportSchemaVersion,
					Status:       diag.StatusFail,
					Phase:        gates.BuildPhase,
					Slice:        m.Name,
					Tier:         m.EffectiveCompliance(),
					Target:       tgt,
					Summary:      msg,
					Artifacts:    []string{},
					Diagnostics: []diag.Diagnostic{{
						Gate:     "L0-deps",
						Tool:     "tartarus-runner",
						RuleID:   "T-L0-DEPS",
						Severity: "error",
						Message:  msg,
					}},
				},
			}
			return emitBuild(payload)
		}
		m.ResolvedDeps = append(m.ResolvedDeps, contract.ResolvedDep{
			Name:     dn,
			Dir:      depPath,
			Manifest: dm,
		})
	}

	var tierDiags []diag.Diagnostic
	for _, rd := range m.ResolvedDeps {
		for _, e := range contract.CheckDepEdge(m, rd.Manifest) {
			tierDiags = append(tierDiags, diag.Diagnostic{
				Gate: "L0-deps", Tool: "tartarus-runner", RuleID: e.RuleID(),
				Severity: "error", File: contract.ManifestFilename, Message: e.Message(), Hint: e.Hint(),
			})
		}
	}
	if len(tierDiags) > 0 {
		payload := gates.BuildSandboxPayload{
			Report: gates.BuildReport{
				ReportSchema: diag.ReportSchemaVersion,
				Status:       diag.StatusFail,
				Phase:        gates.BuildPhase,
				Slice:        m.Name,
				Tier:         m.EffectiveCompliance(),
				Target:       tgt,
				Summary:      tierDiags[0].Message,
				Artifacts:    []string{},
				Diagnostics:  tierDiags,
			},
		}
		return emitBuild(payload)
	}

	tmpOut, err := os.MkdirTemp("", "tartarus-build-*")
	if err != nil {
		payload := gates.BuildSandboxPayload{
			Report: gates.BuildReport{
				ReportSchema: diag.ReportSchemaVersion,
				Status:       diag.StatusFail,
				Phase:        gates.BuildPhase,
				Slice:        m.Name,
				Tier:         m.EffectiveCompliance(),
				Target:       tgt,
				Summary:      fmt.Sprintf("create sandbox build dir: %v", err),
				Artifacts:    []string{},
				Diagnostics: []diag.Diagnostic{{
					Gate:     "build-" + tgt,
					Tool:     "tartarus-runner",
					RuleID:   "T-BUILD-IO",
					Severity: "error",
					Message:  err.Error(),
				}},
			},
		}
		return emitBuild(payload)
	}
	defer func() { _ = os.RemoveAll(tmpOut) }()

	rep := gates.RunBuild(ctx, m, gates.BuildOptions{
		SliceDir: *sliceDir,
		Target:   tgt,
		OutDir:   tmpOut,
		Version:  *ver,
	})
	// Clear sandbox-internal paths so host output never prints /tmp/tartarus-build-*.
	rep.OutDir = ""
	rep.Breadcrumb = ""

	payload := gates.BuildSandboxPayload{
		Report:     rep,
		Breadcrumb: rep.Provenance,
	}
	if rep.Status == diag.StatusPass {
		blobs, cerr := gates.CollectBuildArtifacts(tmpOut)
		if cerr != nil {
			payload.Report.Status = diag.StatusFail
			payload.Report.Summary = fmt.Sprintf("collect build artifacts: %v", cerr)
			payload.Report.Diagnostics = append(payload.Report.Diagnostics, diag.Diagnostic{
				Gate:     "build-" + tgt,
				Tool:     "tartarus-runner",
				RuleID:   "T-BUILD-IO",
				Severity: "error",
				Message:  cerr.Error(),
			})
			payload.Breadcrumb = nil
		} else {
			payload.Artifacts = blobs
		}
	}
	return emitBuild(payload)
}
