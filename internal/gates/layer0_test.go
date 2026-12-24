package gates

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
)

func TestTestFileLooksNonVacuous(t *testing.T) {
	dir := t.TempDir()

	vacuous := filepath.Join(dir, "vac.c")
	_ = os.WriteFile(vacuous, []byte("/* t_assert(x) return 1; */\n// return 2;\nint main(void) { return 0; }\n"), 0644)
	ok, err := testFileLooksNonVacuous(vacuous)
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatalf("expected vacuous comment-only return-0 test to return false")
	}

	withReturn := filepath.Join(dir, "ret.c")
	_ = os.WriteFile(withReturn, []byte("int main(void) { if (1 == 2) { return 1; } return 0; }\n"), 0644)
	ok, err = testFileLooksNonVacuous(withReturn)
	if err != nil || !ok {
		t.Fatalf("expected non-zero return test to pass non-vacuous check (ok=%v err=%v)", ok, err)
	}

	withAssert := filepath.Join(dir, "asrt.c")
	_ = os.WriteFile(withAssert, []byte("int main(void) { t_assert(1 == 1); return 0; }\n"), 0644)
	ok, err = testFileLooksNonVacuous(withAssert)
	if err != nil || !ok {
		t.Fatalf("expected t_assert test to pass non-vacuous check (ok=%v err=%v)", ok, err)
	}
}

func TestVerifyLockIntegrityWithCore(t *testing.T) {
	sliceDir := t.TempDir()
	lockPath := filepath.Join(sliceDir, contract.LockFilename)
	if err := os.WriteFile(lockPath, []byte(`{"slice":"demo","lock_digest":"abcd","test_hashes":{"test_a.c":"0"},"dep_locks":{"a.h":"1","b.h":"2"}}`), 0644); err != nil {
		t.Fatal(err)
	}

	tmp := t.TempDir()
	fakeCore := filepath.Join(tmp, "tartarus-core")
	script := `#!/bin/sh
if [ "$1" = "lock-verify" ]; then
  if grep -q "tampered" "$2"; then
    printf '{"valid":false,"status":-5,"kind":"digest","test_count":1,"formal_count":0,"oracle_src_count":0,"oracle_diff_count":0,"dep_count":0,"computed_digest":"0000"}\n'
    exit 1
  fi
  printf '{"valid":true,"status":0,"kind":"ok","test_count":1,"formal_count":0,"oracle_src_count":0,"oracle_diff_count":0,"dep_count":2,"computed_digest":"abcd"}\n'
  exit 0
fi
exit 2
`
	if err := os.WriteFile(fakeCore, []byte(script), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TARTARUS_CORE_BIN", fakeCore)

	out, ran := VerifyLockIntegrityWithCore(context.Background(), sliceDir)
	if !ran || out.Gate.Status != "pass" || len(out.Diags) != 0 {
		t.Fatalf("expected core lock verify pass, got ran=%v out=%+v", ran, out)
	}

	if err := os.WriteFile(lockPath, []byte(`{"slice":"tampered"}`), 0644); err != nil {
		t.Fatal(err)
	}
	out2, ran2 := VerifyLockIntegrityWithCore(context.Background(), sliceDir)
	if !ran2 || out2.Gate.Status != "fail" || len(out2.Diags) != 1 || out2.Diags[0].RuleID != "T-L0-CORE-LOCK-VERIFY" {
		t.Fatalf("expected T-L0-CORE-LOCK-VERIFY failure, got ran=%v out=%+v", ran2, out2)
	}
}
