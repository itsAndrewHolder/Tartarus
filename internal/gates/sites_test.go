package gates

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/sites"
)

func TestAssertSites(t *testing.T) {
	t.Run("no_checked_in_table", func(t *testing.T) {
		output, err := exec.Command("git", "ls-files", "--", ":(top,glob)**/assert_sites.json").CombinedOutput()
		if err != nil || len(output) != 0 {
			t.Fatalf("git ls-files: %v\n%s", err, output)
		}
	})
	t.Run("one_property_per_site", func(t *testing.T) {
		table := sites.NewTable("slice")
		for _, site := range []sites.Site{
			{ID: 1, CondText: "count != 0"},
			{ID: 2, CondText: "count < max"},
		} {
			if err := table.Add(site); err != nil {
				t.Fatal(err)
			}
		}
		lines := []string{
			"[first.assertion.1] line 8 tartarus-site-00000001: SUCCESS",
			"[second.assertion.2] line 8 tartarus-site-00000001: SUCCESS",
			"[second.assertion.3] line 9 tartarus-site-00000002: SUCCESS",
		}
		rows := cbmcSiteProperties(strings.Join(lines, "\n"), table, true)
		if len(rows) != 2 || rows["00000001"] != (diag.AssertProperty{CondText: "count != 0", Status: diag.StatusPass, Instances: 2}) {
			t.Fatalf("unexpected properties: %+v", rows)
		}
		lines[1] = strings.Replace(lines[1], "SUCCESS", "FAILURE", 1)
		rows = cbmcSiteProperties(strings.Join(lines, "\n"), table, false)
		if rows["00000001"].Status != diag.StatusFail || rows["00000002"].Status == diag.StatusPass {
			t.Fatalf("failing instance or global failure was ignored: %+v", rows)
		}
	})
}
