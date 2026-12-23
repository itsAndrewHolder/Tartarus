package export

import (
	"context"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/envcfg"
	"github.com/itsAndrewHolder/Tartarus/internal/hotproof"
	"github.com/itsAndrewHolder/Tartarus/internal/opencode"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

// CP 6.8 fixtures.
var (
	hotFixture  = filepath.Join("..", "..", "testdata", "hot_assert")
	hotRefuse   = filepath.Join("..", "..", "testdata", "hot_assert_refuse")
	hotProofsMu sync.Mutex
	hotProofs   = map[string][]diag.ProvenAssert{}
)

// freshProofs runs L5-cbmc in the sandbox on dir (once per directory per
// test binary) and returns its proof records.
func freshProofs(t *testing.T, image, dir string) []diag.ProvenAssert {
	t.Helper()
	form := opencode.NormalizeFormalAssertForm(opencode.FormalAssertForm(envcfg.L5AssertForm()))
	key := dir + "\x00" + string(form)
	hotProofsMu.Lock()
	defer hotProofsMu.Unlock()
	if recs, ok := hotProofs[key]; ok {
		return recs
	}
	if err := os.Chmod(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	recs, err := SandboxHotProofs(ctx, image, dir, nil, nil)
	if err != nil {
		t.Fatalf("fresh L5 run on %s: %v", dir, err)
	}
	hotProofs[key] = recs
	return recs
}

// exportHot exports dir with --release-hotpath; proofs supplies the records.
// The export must pass its check. broken makes it a test of the opposite: the
// slice breaks these rules itself, and its export must be refused with exactly
// them. The product has no exemption for either.
func exportHot(t *testing.T, image, dir string, proofs func() ([]diag.ProvenAssert, error), broken ...string) (string, Result) {
	t.Helper()
	out := t.TempDir()
	res, err := Export(Options{
		SliceDir:       dir,
		OutDir:         out,
		Version:        version.Number,
		Verify:         true,
		ReleaseHotpath: true,
		HotProofs:      proofs,
		HotpathOverlay: func(del []string) (opencode.Overlay, error) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
			defer cancel()
			return SandboxHotpathOverlay(ctx, image, dir, nil, nil, del)
		},
		InlineScan: exportTestInline(t, dir),
		Check:      sandboxCheck(t),
	})
	if len(broken) > 0 {
		got := map[string]bool{}
		for _, f := range res.Findings {
			got[f.RuleID] = true
		}
		if rules := slices.Sorted(maps.Keys(got)); err == nil || !slices.Equal(rules, broken) {
			t.Fatalf("export --release-hotpath %s: findings %v (%v), want %v", dir, rules, err, broken)
		}
		return out, res
	}
	if err != nil {
		t.Fatalf("export --release-hotpath %s: %s (%s)", dir, findingsText(err, res), res.VerifyLog)
	}
	if res.Status != diag.StatusPass || !res.Verified || !res.Checked {
		t.Fatalf("export status %q verified %v checked %v", res.Status, res.Verified, res.Checked)
	}
	return out, res
}

// exportChecked is the ordinary (checked) export of dir.
func exportChecked(t *testing.T, dir string) string {
	t.Helper()
	out := t.TempDir()
	if _, err := Export(Options{SliceDir: dir, OutDir: out, Version: version.Number, Verify: true,
		OpenCode: exportTestOverlay(t, dir), InlineScan: exportTestInline(t, dir)}); err != nil {
		t.Fatalf("checked export %s: %v", dir, err)
	}
	return out
}

func siteByCond(t *testing.T, recs []diag.ProvenAssert, cond string) diag.ProvenAssert {
	t.Helper()
	for _, r := range recs {
		if r.CondText == cond {
			return r
		}
	}
	t.Fatalf("no proof record for %q in %+v", cond, recs)
	return diag.ProvenAssert{}
}

func keptByID(res Result) map[string]KeptSite {
	m := map[string]KeptSite{}
	for _, k := range res.KeptSites {
		m[k.Site] = k
	}
	return m
}

func removedIDs(res Result) []string {
	var ids []string
	for _, r := range res.RemovedSites {
		ids = append(ids, r.Site)
	}
	return ids
}

func readOut(t *testing.T, out, name string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(out, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

// editedCopy copies the fixture (lock included) and applies one edit to
// hot_assert.c, which the lock does not pin.
func editedCopy(t *testing.T, old, repl string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "hot_assert")
	copyTree(t, hotFixture, dir)
	path := filepath.Join(dir, "hot_assert.c")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(raw), old) != 1 {
		t.Fatalf("edit anchor %q not unique", old)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(raw), old, repl, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(filepath.Dir(dir), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

const (
	condClamp = "r <= (t_u32)100U"
	condLimit = "a < (t_u32)1000U"
	condSum   = "n <= (t_u32)8U"
	condOdd   = "c != (t_u32)0U"
)

func TestReleaseHotpath(t *testing.T) {
	image := requireImage(t)
	fresh := func(dir string) func() ([]diag.ProvenAssert, error) {
		return func() ([]diag.ProvenAssert, error) { return freshProofs(t, image, dir), nil }
	}

	t.Run("proven_removed_unproven_kept", func(t *testing.T) {
		recs := freshProofs(t, image, hotFixture)
		clamp := siteByCond(t, recs, condClamp)
		if clamp.Status != hotproof.StatusProven {
			t.Fatalf("clamp site %+v, want proven", clamp)
		}
		out, res := exportHot(t, image, hotFixture, fresh(hotFixture))
		if got := removedIDs(res); !slices.Equal(got, []string{clamp.Site}) {
			t.Fatalf("removed %v, want [%s]", got, clamp.Site)
		}
		if res.RemovedSites[0].Key != clamp.Key {
			t.Fatalf("removed key %s, want %s", res.RemovedSites[0].Key, clamp.Key)
		}
		kept := keptByID(res)
		src := readOut(t, out, "hot_assert.c")
		for _, cond := range []string{condLimit, condSum, condOdd} {
			r := siteByCond(t, recs, cond)
			if k, ok := kept[r.Site]; !ok || k.Action != "kept" || k.Reason != KeptNotProven {
				t.Fatalf("site %s (%s) kept=%+v, want kept/not_proven", r.Site, cond, k)
			}
			if !strings.Contains(src, "if (!("+cond+")) {") {
				t.Fatalf("unproven site %q not open-coded verbatim in the export", cond)
			}
		}
		if r := siteByCond(t, recs, condLimit); r.Status != hotproof.StatusFailed {
			t.Fatalf("limit site %+v, want failed (API-boundary counterexample)", r)
		}
		// docs/zeus/preconditions.json is this command's output, never hand-edited.
		got := readOut(t, out, filepath.Join("evidence", PreconditionsFile))
		want, err := os.ReadFile(filepath.Join("..", "..", "docs", "zeus", "preconditions.json"))
		if err != nil || string(want) != got {
			t.Fatalf("docs/zeus/preconditions.json is stale; regenerate with: tartarus export testdata/hot_assert --release-hotpath --preconditions docs/zeus/preconditions.json (%v)\n%s", err, got)
		}
	})

	t.Run("no_proof_removes_nothing", func(t *testing.T) {
		out, res := exportHot(t, image, hotFixture, func() ([]diag.ProvenAssert, error) { return nil, nil })
		if len(res.RemovedSites) != 0 || len(res.KeptSites) != 4 {
			t.Fatalf("removed %v kept %d, want none removed and 4 kept", removedIDs(res), len(res.KeptSites))
		}
		for _, k := range res.KeptSites {
			if k.Reason != KeptNoProof {
				t.Fatalf("site %s reason %q, want %q", k.Site, k.Reason, KeptNoProof)
			}
		}
		if got, want := readOut(t, out, "hot_assert.c"), readOut(t, exportChecked(t, hotFixture), "hot_assert.c"); got != want {
			t.Fatalf("export without proofs differs from the checked export")
		}
	})

	t.Run("edited_condition_kept", func(t *testing.T) {
		earlier := freshProofs(t, image, hotFixture)
		dir := editedCopy(t, "t_hot_assert("+condClamp+");", "t_hot_assert(r < (t_u32)101U);")
		_, res := exportHot(t, image, dir, func() ([]diag.ProvenAssert, error) { return earlier, nil })
		if len(res.RemovedSites) != 0 {
			t.Fatalf("an earlier proof removed %v after the condition changed", removedIDs(res))
		}
		found := false
		for _, k := range res.KeptSites {
			if k.CondText == "r < (t_u32)101U" {
				found = k.Reason == KeptNoProof
			}
		}
		if !found {
			t.Fatalf("edited site not kept as no_proof: %+v", res.KeptSites)
		}
	})

	refused := func(t *testing.T, slice string, want map[string][]string, broken ...string) {
		t.Helper()
		dir := filepath.Join(hotRefuse, slice)
		recs := freshProofs(t, image, dir)
		for _, r := range recs {
			if r.Status != hotproof.StatusProven {
				t.Fatalf("%s: fixture site %+v not proven; the refusal rule is not exercised", slice, r)
			}
		}
		out, res := exportHot(t, image, dir, fresh(dir), broken...)
		if len(res.RemovedSites) != 0 {
			t.Fatalf("%s: removed %v over the unused-declaration rule", slice, removedIDs(res))
		}
		kept := keptByID(res)
		src := readOut(t, out, slice+".c")
		for cond, unused := range want {
			r := siteByCond(t, recs, cond)
			k := kept[r.Site]
			if k.Reason != "removal_would_leave_unused" || !slices.Equal(k.Unused, unused) {
				t.Fatalf("%s: site %s (%s) kept %+v, want removal_would_leave_unused %v", slice, r.Site, cond, k, unused)
			}
			if !strings.Contains(src, "if (!("+cond+")) {") {
				t.Fatalf("%s: refused site %q not kept in the export", slice, cond)
			}
		}
	}
	t.Run("removal_refused_unused_var", func(t *testing.T) {
		refused(t, "hr_var", map[string][]string{"(x & y) <= x": {"y"}, "m <= (t_u32)0xFFU": {"m"}})
		// Joint case: each site alone may go, but not both (n would be unused).
		dir := filepath.Join(hotRefuse, "hr_pair")
		_, res := exportHot(t, image, dir, fresh(dir))
		if len(res.RemovedSites) != 1 || len(res.KeptSites) != 1 {
			t.Fatalf("hr_pair: removed %v kept %+v, want exactly one of each", removedIDs(res), res.KeptSites)
		}
		if k := res.KeptSites[0]; k.Reason != "removal_would_leave_unused" || !slices.Equal(k.Unused, []string{"n"}) {
			t.Fatalf("hr_pair: kept %+v, want removal_would_leave_unused [n]", k)
		}
	})
	t.Run("removal_refused_unused_function", func(t *testing.T) {
		refused(t, "hr_fn", map[string][]string{"hr_fn_small(r)": {"hr_fn_small"}})
	})
	t.Run("removal_refused_unused_typedef_label", func(t *testing.T) {
		refused(t, "hr_tl", map[string][]string{
			"((hr_tl_word)x & (hr_tl_word)1U) <= (hr_tl_word)1U": {"hr_tl_word"},
			"r < (t_u32)8U": {"check"},
		}, "T-L1-GOTO-POLICY", "T-MISRA-15.1") // the label under test needs the goto
	})

	t.Run("uninstantiated_not_proven", func(t *testing.T) {
		r := siteByCond(t, freshProofs(t, image, hotFixture), condOdd)
		if r.Status != hotproof.StatusNotChecked || r.Reason != "not_instantiated" {
			t.Fatalf("unreached site %+v, want not_checked/not_instantiated (never vacuously proven)", r)
		}
		_, res := exportHot(t, image, hotFixture, fresh(hotFixture))
		if _, ok := keptByID(res)[r.Site]; !ok {
			t.Fatalf("unreached site %s not kept", r.Site)
		}
	})

	t.Run("hand_harness_only_not_proven", func(t *testing.T) {
		r := siteByCond(t, freshProofs(t, image, hotFixture), condSum)
		if r.Status != hotproof.StatusNotChecked || !strings.HasPrefix(r.Reason, "api_harness_cannot_call") {
			t.Fatalf("hand-harness-only site %+v, want not_checked/api_harness_cannot_call", r)
		}
		_, res := exportHot(t, image, hotFixture, fresh(hotFixture))
		if _, ok := keptByID(res)[r.Site]; !ok {
			t.Fatalf("hand-harness-only site %s not kept", r.Site)
		}
	})

	t.Run("removed_site_has_no_branch", func(t *testing.T) {
		clamp := siteByCond(t, freshProofs(t, image, hotFixture), condClamp)
		out, _ := exportHot(t, image, hotFixture, fresh(hotFixture))
		src := readOut(t, out, "hot_assert.c")
		for _, bad := range []string{condClamp, "0x" + clamp.Site + "UL", "t_hot_assert("} {
			if strings.Contains(src, bad) {
				t.Fatalf("export still holds %q for the removed site", bad)
			}
		}
	})

	t.Run("stale_proof_rejected", func(t *testing.T) {
		earlier := freshProofs(t, image, hotFixture)
		clamp := siteByCond(t, earlier, condClamp)
		dir := editedCopy(t, "    return a / (t_u32)2U;", "    return a >> 1U;")
		_, res := exportHot(t, image, dir, func() ([]diag.ProvenAssert, error) { return earlier, nil })
		if len(res.RemovedSites) != 0 {
			t.Fatalf("a proof of a different input removed %v", removedIDs(res))
		}
		if k := keptByID(res)[clamp.Site]; k.Reason != KeptStaleProof {
			t.Fatalf("clamp site kept %+v, want stale_proof", k)
		}
	})

	t.Run("parity_with_checked_build", func(t *testing.T) {
		release, _ := exportHot(t, image, hotFixture, fresh(hotFixture))
		checked := exportChecked(t, hotFixture)
		if a, b := run(t, checked), run(t, release); a == "" || a != b {
			t.Fatalf("release and checked builds differ on the vector set\nchecked:\n%.400s\nrelease:\n%.400s", a, b)
		}
	})

	// CP 7.19g (Rev 8.3 Q5): the hot-assert proof and --cover assertion run
	// must yield the exact same per-site verdicts under bare and halting.
	t.Run("both_assert_forms_agree", func(t *testing.T) {
		t.Setenv(envcfg.L5AssertFormEnv, string(opencode.FormalAssertHalting))
		haltingRecs := freshProofs(t, image, hotFixture)
		t.Setenv(envcfg.L5AssertFormEnv, string(opencode.FormalAssertBare))
		bareRecs := freshProofs(t, image, hotFixture)
		if len(bareRecs) != len(haltingRecs) {
			t.Fatalf("bare produced %d proof records, halting %d", len(bareRecs), len(haltingRecs))
		}
		for _, cond := range []string{condClamp, condLimit, condSum, condOdd} {
			h := siteByCond(t, haltingRecs, cond)
			b := siteByCond(t, bareRecs, cond)
			if b.Site != h.Site || b.Status != h.Status || b.Reason != h.Reason {
				t.Fatalf("site %q differs across forms: halting=%+v bare=%+v", cond, h, b)
			}
		}
	})
}

// parityDriver prints every fixture function over a vector set inside the
// hot preconditions, so the checked build never traps.
const parityDriver = `#include <stdio.h>
#include "hot_assert.h"
int main(void)
{
    static const t_u8 buf[8] = { 3, 1, 4, 1, 5, 9, 2, 6 };
    t_u32 i;
    for (i = 0; i < 400; i += 7) {
        printf("%lu %lu %lu\n", (unsigned long)hot_assert_clamp(i), (unsigned long)hot_assert_limit(i), (unsigned long)hot_assert_odd(i));
    }
    for (i = 0; i <= 8; ++i) {
        printf("%lu\n", (unsigned long)hot_assert_sum(buf, i));
    }
    return 0;
}
`

func run(t *testing.T, out string) string {
	t.Helper()
	writeFiles(t, out, map[string]string{"parity_main.c": parityDriver})
	bin := filepath.Join(out, "parity")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cc := exec.CommandContext(ctx, "gcc", "-std=c89", "-O2", "-I"+out, "-o", bin, filepath.Join(out, "parity_main.c"), filepath.Join(out, "hot_assert.c"))
	if msg, err := cc.CombinedOutput(); err != nil {
		t.Fatalf("parity build in %s: %v\n%s", out, err, msg)
	}
	got, err := exec.CommandContext(ctx, bin).Output()
	if err != nil {
		t.Fatalf("parity run in %s: %v", out, err)
	}
	return string(got)
}
