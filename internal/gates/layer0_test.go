package gates

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTestFileLooksNonVacuous(t *testing.T) {
	dir := t.TempDir()

	vacuous := filepath.Join(dir, "vac.c")
	_ = os.WriteFile(vacuous, []byte("/* T_ASSERT(x) return 1; */\n// return 2;\nint main(void) { return 0; }\n"), 0644)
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
	_ = os.WriteFile(withAssert, []byte("int main(void) { T_ASSERT(1 == 1); return 0; }\n"), 0644)
	ok, err = testFileLooksNonVacuous(withAssert)
	if err != nil || !ok {
		t.Fatalf("expected T_ASSERT test to pass non-vacuous check (ok=%v err=%v)", ok, err)
	}
}
