package audit

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/misra"
)

// Exercise the two failure counters independently without changing the
// checkout or the embedded facts used by another test.
func TestMandatoryRepository(t *testing.T) {
	table, err := misra.Load()
	if err != nil {
		t.Fatal(err)
	}
	coverage, err := misra.LoadCoverage()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	dir := filepath.Join(root, "core")
	if err := os.Rename(copySlice(t, "core/t_diff"), dir); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(copySlice(t, "testdata/dialect_c23"), filepath.Join(root, "examples")); err != nil {
		t.Fatal(err)
	}
	check := func(missing, deviations int) {
		t.Helper()
		got, err := RepositoryGCS(root, table, coverage)
		want := MandatorySummary{Mandatory: 14, Slices: 2, Unenforced: missing, Deviations: deviations}
		if err != nil || got != want {
			t.Fatalf("repository GCS = %+v, %v; want %+v", got, err, want)
		}
	}
	check(0, 0)
	for i, r := range coverage.Rows {
		if r.ID == "Rule 19.1" {
			coverage.Rows[i].Status = misra.StatusUnenforced
			check(1, 0)
			coverage.Rows[i] = r
			break
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "deviations"), 0755); err != nil {
		t.Fatal(err)
	}
	check(0, 1)
}
