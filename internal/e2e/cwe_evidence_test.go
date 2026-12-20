package e2e

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/cwe"
)

// TestCWEClaimFixturesPinned (CP 8.17) runs without Docker: every fixture a
// Tartarus CWE claim names must be pinned to fail with the claimed rule,
// either in the negativeFixtures table (TestNegativeFixturesE2E) or as a neg
// row of testdata/misra25/expect.json (TestMisra25). Those e2e tests then
// prove the failure on every verify run, so a CWE tag is never shown without
// a fixture that keeps demonstrating it.
func TestCWEClaimFixturesPinned(t *testing.T) {
	m, err := cwe.LoadMapping()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join("..", "..")
	negative := map[string]map[string]bool{}
	for _, f := range negativeFixtures {
		key := "testdata/negative/" + f.dir
		if negative[key] == nil {
			negative[key] = map[string]bool{}
		}
		negative[key][f.ruleID] = true
	}
	data, err := os.ReadFile(filepath.Join(root, "testdata", "misra25", "expect.json"))
	if err != nil {
		t.Fatal(err)
	}
	var rows []misra25ExpectRow
	if err := json.Unmarshal(data, &rows); err != nil {
		t.Fatal(err)
	}
	misraNeg := map[string]map[string]bool{}
	for _, r := range rows {
		if r.Kind != "neg" {
			continue
		}
		key := "testdata/misra25/" + r.Slug + "/" + r.fixtureDirName()
		if misraNeg[key] == nil {
			misraNeg[key] = map[string]bool{}
		}
		misraNeg[key][r.Rule] = true
	}
	for _, c := range m.Claims {
		for _, f := range c.Fixtures {
			if st, err := os.Stat(filepath.Join(root, f)); err != nil || !st.IsDir() {
				t.Errorf("%s %s: fixture %s is not a directory", c.Rule, c.CWE, f)
				continue
			}
			var pinned map[string]bool
			switch {
			case strings.HasPrefix(f, "testdata/negative/"):
				pinned = negative[f]
			case strings.HasPrefix(f, "testdata/misra25/"):
				pinned = misraNeg[f]
			default:
				t.Errorf("%s %s: fixture %s is outside testdata/negative and testdata/misra25", c.Rule, c.CWE, f)
				continue
			}
			if !pinned[c.Rule] {
				t.Errorf("%s %s: fixture %s is not pinned to fail with %s", c.Rule, c.CWE, f, c.Rule)
			}
		}
	}
}
