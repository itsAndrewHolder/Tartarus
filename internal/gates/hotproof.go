package gates

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/hotproof"
)

var cbmcCoverRe = regexp.MustCompile(`tartarus-site-([0-9a-f]{8}):\s+(SATISFIED|FAILED)\s*$`)

// apiSiteRow folds one site's properties over the API-boundary programs.
type apiSiteRow struct {
	instances int
	covered   bool
	// uncoveredVariant: some backend variant lists the site but never
	// reaches it, so that backend's path is unproven.
	uncoveredVariant bool
	fail             bool
	incomplete       bool
}

// hotAssertRecords builds the CP 6.8 proof record of every t_hot_assert site
// of the slice. origDir/origM are the unstaged inputs (they are what the key
// digests); stagedDir/staged carry the formal rewrite L5 just ran. gate is
// the hand-harness result. A site is proven only when the generated
// API-boundary harness, which calls every exported function that reaches the
// site with nondeterministic arguments, instantiates it and every instance
// holds, and the hand harnesses neither fail it nor fail the gate.
func hotAssertRecords(ctx context.Context, origDir string, origM *contract.Manifest, stagedDir string, staged *contract.Manifest,
	tmpDir string, variantArgs [][]string, gate diag.GateResult) []diag.ProvenAssert {
	var hot []string
	for id, site := range staged.AssertSites.Sites {
		if site.Kind == "hot" && slices.Contains(origM.AllSources(), strings.TrimPrefix(site.File, origM.Name+"/")) {
			hot = append(hot, id)
		}
	}
	if len(hot) == 0 {
		return nil
	}
	sort.Strings(hot)
	records := make([]diag.ProvenAssert, 0, len(hot))
	api, protos, err := hotproof.ForSlice(origDir, origM)
	var keyer hotproof.SliceKeyer
	if err == nil {
		keyer, err = hotproof.NewKeyer(origDir, origM, api)
	}
	if err != nil {
		for _, id := range hot {
			records = append(records, diag.ProvenAssert{Site: id, CondText: staged.AssertSites.Sites[id].CondText,
				Key: strings.Repeat("0", 64), Status: hotproof.StatusNotChecked, Reason: "key_unavailable: " + err.Error()})
		}
		return records
	}

	var exported []string
	callable := map[string]bool{}
	for _, p := range protos {
		exported = append(exported, p.Name)
		callable[p.Name] = p.Callable
	}
	var sources []string
	for _, f := range origM.AllSources() {
		raw, rerr := os.ReadFile(filepath.Join(origDir, filepath.Clean(f)))
		if rerr == nil {
			sources = append(sources, string(raw))
		}
	}
	graph := hotproof.CallGraph(sources)
	state := hotproof.MutableFileState(sources)

	rows, runErr := runAPIBoundary(ctx, stagedDir, staged, tmpDir, api, variantArgs)
	for _, id := range hot {
		site := staged.AssertSites.Sites[id]
		rec := diag.ProvenAssert{Site: id, CondText: site.CondText, Key: keyer.Key(id), Status: hotproof.StatusNotChecked}
		hand := gate.AssertProperties[id]
		reach := hotproof.Reaching(graph, exported, site.Function)
		var uncallable []string
		for _, e := range reach {
			if !callable[e] {
				uncallable = append(uncallable, e)
			}
		}
		row := rows[id]
		switch {
		case hand.Status == diag.StatusFail:
			rec.Status, rec.Reason = hotproof.StatusFailed, "hand_harness_counterexample"
		case len(reach) == 0:
			rec.Reason = "no_exported_caller"
		case state != "":
			rec.Reason = "mutable_file_state: " + state
		case len(uncallable) > 0:
			rec.Reason = "api_harness_cannot_call: " + strings.Join(uncallable, ", ")
		case runErr != "":
			rec.Reason = "api_boundary_run: " + runErr
		case row.instances == 0 || !row.covered || row.uncoveredVariant:
			rec.Reason = "not_instantiated"
		case row.fail:
			rec.Status, rec.Reason = hotproof.StatusFailed, "api_boundary_counterexample"
		case row.incomplete:
			rec.Reason = "api_boundary_incomplete"
		case gate.Status != diag.StatusPass:
			rec.Reason = "l5_not_passed"
		default:
			rec.Status = hotproof.StatusProven
		}
		records = append(records, rec)
	}
	return records
}

// runAPIBoundary runs the generated API-boundary harness once per backend
// variant and folds each site's property instances. A failure of a property
// that is not a site (an unwinding assertion, a pointer or overflow check)
// makes every site incomplete; a timeout or setup error is reported as the
// run error string.
func runAPIBoundary(ctx context.Context, stagedDir string, staged *contract.Manifest, tmpDir, api string, variantArgs [][]string) (map[string]apiSiteRow, string) {
	rows := map[string]apiSiteRow{}
	if len(asmSymbols(stagedDir, staged)) > 0 {
		return rows, "slice has isolated assembly"
	}
	dir := filepath.Join(tmpDir, "api-boundary")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return rows, err.Error()
	}
	path := filepath.Join(dir, hotproof.HarnessName)
	body := "#include \"" + filepath.ToSlash(cproverHeaderPath()) + "\"\n#line 1 \"" + hotproof.HarnessName + "\"\n" + api
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		return rows, err.Error()
	}
	nonSite := false
	// CP 7.17a: both prover runs are proofs like L5's own programs (stored
	// only on exit 0, replayed on an exact key).
	scope := proofScopeFrom(ctx).withWork(tmpDir)
	prove := func(step string, argv []string) cmdResult {
		cached, hit, run := scope.lookup(ctx, step, "cbmc", []string{"cbmc"}, tmpDir, argv, nil)
		if hit {
			return cached
		}
		res := runCmd(ctx, FormalTimeout, nil, tmpDir, "cbmc", argv...)
		run.audit(res)
		run.commit(res)
		return res
	}
	for _, vargs := range variantArgs {
		listed, reached := map[string]bool{}, map[string]bool{}
		siteFailed := false
		res := prove("api-boundary", append(slices.Clone(vargs), path))
		if res.TimedOut {
			return rows, fmt.Sprintf("timed out after %s", FormalTimeout)
		}
		combined := res.Stdout + "\n" + res.Stderr
		if res.ExitCode != 0 && res.ExitCode != 10 {
			return rows, fmt.Sprintf("cbmc exit %d", res.ExitCode)
		}
		for _, line := range strings.Split(combined, "\n") {
			if m := cbmcSitePropRe.FindStringSubmatch(line); m != nil {
				row := rows[m[1]]
				row.instances++
				listed[m[1]] = true
				switch m[2] {
				case "SUCCESS":
				case "FAILURE":
					row.fail = true
					siteFailed = true
				default:
					row.incomplete = true
				}
				rows[m[1]] = row
				continue
			}
			if cbmcPropFailRe.MatchString(line) && !strings.Contains(line, "tartarus-site-") {
				nonSite = true
			}
		}
		// Exit 10 is a violated property; if no site failed, it was another one.
		if res.ExitCode == 10 && !siteFailed {
			nonSite = true
		}
		// CBMC lists an assertion it never reaches as SUCCESS, so a site
		// counts as instantiated only when the coverage run reaches it.
		// (CBMC refuses --cover with --unwinding-assertions; the proof run
		// above already checked the unwinding assertions.)
		covArgs := slices.DeleteFunc(slices.Clone(vargs), func(a string) bool { return a == "--unwinding-assertions" })
		cov := prove("api-cover", append(covArgs, path, "--cover", "assertion"))
		if cov.TimedOut {
			return rows, fmt.Sprintf("coverage run timed out after %s", FormalTimeout)
		}
		if cov.ExitCode != 0 && cov.ExitCode != 10 {
			return rows, fmt.Sprintf("coverage run: cbmc exit %d", cov.ExitCode)
		}
		for _, line := range strings.Split(cov.Stdout+"\n"+cov.Stderr, "\n") {
			if m := cbmcCoverRe.FindStringSubmatch(line); m != nil && m[2] == "SATISFIED" {
				row := rows[m[1]]
				row.covered = true
				rows[m[1]] = row
				reached[m[1]] = true
			}
		}
		for id := range listed {
			if !reached[id] {
				row := rows[id]
				row.uncoveredVariant = true
				rows[id] = row
			}
		}
	}
	if nonSite {
		for id, row := range rows {
			row.incomplete = true
			rows[id] = row
		}
	}
	return rows, ""
}
