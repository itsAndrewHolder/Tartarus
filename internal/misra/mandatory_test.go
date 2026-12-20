package misra_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/audit"
	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/misra"
)

func TestMandatoryCoverage(t *testing.T) {
	table, err := misra.Load()
	if err != nil {
		t.Fatal(err)
	}
	coverage, err := misra.LoadCoverage()
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Fields("9.1 12.5 17.3 17.4 19.1 21.13 21.17 21.18 21.19 21.20 22.2 22.4 22.5 22.6")
	var got []string
	for _, g := range table.Guidelines {
		if g.AppliesTo.C90 && g.Category == misra.CatMandatory {
			got = append(got, strings.TrimPrefix(g.ID, "Rule "))
		}
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Fatalf("Mandatory C90 ids %v, want %v", got, want)
	}
	root := filepath.Join("..", "..")
	read := func(name string, v any) {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(root, "testdata", name, "expect.json"))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, v); err != nil {
			t.Fatal(err)
		}
	}
	var native []misra25ExpectRow
	read("misra25", &native)
	fixtures := map[string]string{}
	for _, r := range native {
		if r.Kind == "neg" {
			fixtures[filepath.ToSlash(filepath.Join("testdata", "misra25", r.Slug, r.fixtureDirName()))] = r.Rule
		}
	}
	var compiler struct {
		Items []struct{ Guideline, Dir, Gate, Rule string }
	}
	read("compiler_evidence", &compiler)
	for _, r := range compiler.Items {
		owner := map[string]string{"L1-gcc": "T-GCC", "L1-clang": "T-CLANG"}[r.Gate]
		if row, ok := coverage.Row(r.Guideline); ok && owner != "" && (r.Rule == owner || strings.HasPrefix(r.Rule, owner+"-")) && row.Fixture == "testdata/compiler_evidence/"+r.Dir {
			fixtures[row.Fixture] = owner + "-*"
		}
	}
	for _, num := range want {
		t.Run(num, func(t *testing.T) {
			id := "Rule " + num
			r, ok := coverage.Row(id)
			if !ok || !r.HasMandatoryOwner() {
				t.Fatalf("missing owner or evidence for %s: %+v", id, r)
			}
			for _, owner := range r.EnforcingRuleIDs {
				if _, ok := diag.LookupRule(owner); !ok {
					t.Errorf("unknown owner %q", owner)
				}
			}
			if _, err := os.Stat(filepath.Join(root, r.Fixture, "tartarus.json")); err != nil {
				t.Fatal(err)
			}
			if rule := fixtures[r.Fixture]; rule == "" || !slices.Contains(r.EnforcingRuleIDs, rule) {
				t.Errorf("%s: expected negative finding %q outside owners %v", r.Fixture, rule, r.EnforcingRuleIDs)
			}
			for _, tier := range strings.Fields("portable c89_lp64 c99_strict c11_strict c17_strict gnu99_linux gnu11_linux gnu17_linux gnu11_kernel") {
				floor, claim := diag.FloorFor(tier)
				if claim == "none" || !slices.Contains(floor, diag.GuidelineID(id)) {
					t.Errorf("%s missing %s", tier, id)
				}
			}
		})
	}
	t.Run("c23", func(t *testing.T) {
		dir := filepath.Join(root, "testdata", "dialect_c23")
		m, err := contract.LoadManifest(dir)
		if err != nil {
			t.Fatal(err)
		}
		if m.EffectiveCompliance() != contract.ComplianceC23Strict {
			t.Fatal("fixture lost its C23 dialect")
		}
		g := audit.Build(audit.Inputs{Slice: dir, Compliance: m.EffectiveCompliance(), Table: table, Coverage: coverage})
		b, err := json.Marshal(g)
		if err != nil {
			t.Fatal(err)
		}
		if g.Claim != "none" || len(g.Rows) != 0 || strings.Contains(string(b), `"misra_floor"`) || strings.Contains(string(b), `"dialect_waivers"`) {
			t.Fatalf("C23 GCS: %s", b)
		}
		for k, v := range g.Summary {
			if v != 0 {
				t.Errorf("C23 %s = %d", k, v)
			}
		}
		floor, claim := diag.FloorFor("c23_strict")
		if len(floor) != 0 || claim != "none" {
			t.Fatalf("C23 floor %v claim %s", floor, claim)
		}
		for _, w := range diag.DialectWaivers {
			if strings.HasPrefix(w.Dialect, "c23") {
				t.Errorf("C23 waiver %+v", w)
			}
		}
	})
}
