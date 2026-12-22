package gen

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
)

// TestAmendmentCountCarriedByGen (CP 9.13a): regenerating a container re-locks
// the slice and keeps its spent amendments.
func TestAmendmentCountCarriedByGen(t *testing.T) {
	tmp := t.TempDir()
	copyDir(t, filepath.Join("..", "..", "testdata", "gen_container"), tmp)
	m, err := contract.LoadManifest(tmp)
	if err != nil {
		t.Fatal(err)
	}
	old, err := contract.ComputeLock(tmp, m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(tmp, contract.LockFilename)); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	old.SetAmendments(3)
	if err := contract.WriteLock(tmp, old); err != nil {
		t.Fatal(err)
	}
	res, err := GenerateContainer(DefaultRegistry, ContainerRequest{
		Kind: "stub", ElemType: "t_u32", Name: "gen_stub", ResidentCap: 8, Codec: "none", OutDir: tmp, Force: true,
	}, tmp)
	if err != nil || !res.LockUpdated {
		t.Fatalf("GenerateContainer: %+v %v", res, err)
	}
	lf, err := contract.LoadLock(tmp)
	if err != nil {
		t.Fatal(err)
	}
	if lf.LockDigest == old.LockDigest {
		t.Fatal("the new container did not re-lock the slice")
	}
	if lf.AmendmentsSpent == nil || *lf.AmendmentsSpent != 3 {
		t.Fatalf("amendments_spent = %v, want 3", lf.AmendmentsSpent)
	}
}
