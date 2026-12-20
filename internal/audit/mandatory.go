package audit

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/misra"
)

// MandatorySummary is a repository inventory, not a per-slice verify report.
// Count C90 owners once across the project and deviations per manifest.
type MandatorySummary struct {
	Mandatory  int `json:"mandatory"`
	Unenforced int `json:"unenforced_mandatory"`
	Deviations int `json:"deviations"`
	Slices     int `json:"slices"`
}

var projectTrees = []string{"core", "examples"}

// IsProjectRoot distinguishes a project inventory from a missing slice.
func IsProjectRoot(dir string) bool {
	for _, tree := range projectTrees {
		info, err := os.Stat(filepath.Join(dir, tree))
		if err != nil || !info.IsDir() {
			return false
		}
	}
	return true
}

// RepositoryGCS uses the same product trees as gen --all. Negative fixtures
// are evidence for owners, not shipped slices.
func RepositoryGCS(root string, table *misra.Table, coverage *misra.Coverage) (MandatorySummary, error) {
	var s MandatorySummary
	for _, tree := range projectTrees {
		dirs, err := sliceDirs(filepath.Join(root, tree))
		if err != nil {
			return s, err
		}
		for _, dir := range dirs {
			_, err := contract.LoadManifest(dir)
			if err != nil {
				if contract.ManifestRuleID(err) != "T-L0-DEVIATION-FORBIDDEN" {
					return s, fmt.Errorf("%s: %w", dir, err)
				}
				s.Deviations++
			}
			s.Slices++
		}
	}
	if s.Slices == 0 {
		return s, fmt.Errorf("no project slices in %s", root)
	}
	for _, g := range table.Guidelines {
		if !g.AppliesTo.C90 || g.Category != misra.CatMandatory {
			continue
		}
		s.Mandatory++
		row, ok := coverage.Row(g.ID)
		if !ok || !row.HasMandatoryOwner() {
			s.Unenforced++
			continue
		}
		for _, owner := range row.EnforcingRuleIDs {
			if _, ok := diag.LookupRule(owner); !ok {
				s.Unenforced++
				break
			}
		}
	}
	return s, nil
}
