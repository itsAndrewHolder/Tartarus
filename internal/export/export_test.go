package export

import (
	"errors"
	"fmt"
	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestExportRuntimeAssetsParity(t *testing.T) {
	typesRaw, err := os.ReadFile(filepath.Join("..", "..", "include", "tartarus_types.h"))
	if err != nil {
		t.Fatal(err)
	}
	if string(typesRaw) != TartarusTypesH {
		t.Fatalf("TartarusTypesH in runtime_assets.go drifted from include/tartarus_types.h")
	}

	rtmathRaw, err := os.ReadFile(filepath.Join("..", "..", "core", "t_rtmath", "t_rtmath.c"))
	if err != nil {
		t.Fatal(err)
	}
	if string(rtmathRaw) != TRtMathC {
		t.Fatalf("TRtMathC in runtime_assets.go drifted from core/t_rtmath/t_rtmath.c")
	}
}

func TestExportAmalgamatedAndModularCoreSlices(t *testing.T) {
	slices := []string{"t_rtmath", "t_json", "t_sha256", "t_lock", "t_pcheck"}
	for _, s := range slices {
		sliceDir := filepath.Join("..", "..", "core", s)

		amalgOut := filepath.Join(t.TempDir(), s+"-amalg")
		resA, err := Export(Options{
			SliceDir: sliceDir,
			OutDir:   amalgOut,
			Version:  version.Number,
			Modular:  false,
			Verify:   true,
		})
		if err != nil {
			t.Fatalf("amalgamated export %s failed: %v", s, err)
		}
		if !resA.Verified || len(resA.Files) != 2 {
			t.Fatalf("unexpected amalgamated result for %s: %+v", s, resA)
		}
		hBytes, _ := os.ReadFile(filepath.Join(amalgOut, s+".h"))
		if !strings.Contains(string(hBytes), "@tartarus-export version="+version.Number+" slice="+s) {
			t.Fatalf("missing provenance banner in %s.h", s)
		}

		modOut := filepath.Join(t.TempDir(), s+"-mod")
		resM, err := Export(Options{
			SliceDir: sliceDir,
			OutDir:   modOut,
			Version:  version.Number,
			Modular:  true,
			Verify:   true,
		})
		if err != nil {
			t.Fatalf("modular export %s failed: %v", s, err)
		}
		if !resM.Verified || len(resM.Files) < 5 {
			t.Fatalf("unexpected modular result for %s: %+v", s, resM)
		}
	}
}

func TestExportMultiLibraryZeroSymbolCollisions(t *testing.T) {
	outDir := t.TempDir()
	for _, s := range []string{"t_json", "t_sha256", "t_lock"} {
		if _, err := Export(Options{
			SliceDir: filepath.Join("..", "..", "core", s),
			OutDir:   outDir,
			Version:  version.Number,
			Modular:  false,
			Verify:   true,
		}); err != nil {
			t.Fatalf("export %s: %v", s, err)
		}
	}

	appC := filepath.Join(outDir, "app.c")
	appSrc := `#include "t_json.h"
#include "t_sha256.h"
#include "t_lock.h"

int main(void)
{
    t_json_parser_t p;
    t_u8 digest[T_SHA256_DIGEST_SIZE];
    char hex[T_SHA256_HEX_SIZE];
    const char *ok_hex =
        "e3b0c44298fc1c149afbf4c8996fb924"
        "27ae41e4649b934ca495991b7852b855";

    t_json_init(&p);
    if (t_sha256_hash((const t_u8 *)"", (t_u32)0U, digest) != (t_i32)T_SHA256_OK) {
        return 1;
    }
    if (t_sha256_to_hex(digest, hex, (t_u32)T_SHA256_HEX_SIZE) != (t_i32)T_SHA256_OK) {
        return 2;
    }
    if (t_lock_is_hex64(ok_hex, (t_u32)64U) != T_TRUE) {
        return 3;
    }
    return 0;
}
`
	if err := os.WriteFile(appC, []byte(appSrc), 0644); err != nil {
		t.Fatal(err)
	}
	cc := findCompiler("gcc", "clang", "clang-20")
	if cc == "" {
		t.Skip("no host C compiler")
	}
	binPath := filepath.Join(outDir, "app_bin")
	cmd := exec.Command(cc, "-std=c89", "-pedantic-errors", "-Wall", "-Wextra", "-Werror", "-O2",
		"-I"+outDir, appC,
		filepath.Join(outDir, "t_json.c"),
		filepath.Join(outDir, "t_sha256.c"),
		filepath.Join(outDir, "t_lock.c"),
		"-o", binPath)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("multi-library C89 link failed: %v\n%s", err, string(out))
	}
	if out, err := exec.Command(binPath).CombinedOutput(); err != nil {
		t.Fatalf("multi-library binary failed: %v\n%s", err, string(out))
	}

	if cxx := findCompiler("g++", "clang++", "clang++-20"); cxx != "" {
		appCpp := filepath.Join(outDir, "app_cpp.cpp")
		_ = os.WriteFile(appCpp, []byte(`#include "t_json.h"
#include "t_sha256.h"
#include "t_lock.h"
int main() { return 0; }
`), 0644)
		cmdCpp := exec.Command(cxx, "-std=c++17", "-Wall", "-Wextra", "-Werror", "-I"+outDir, "-fsyntax-only", appCpp)
		if out, err := cmdCpp.CombinedOutput(); err != nil {
			t.Fatalf("multi-library C++17 header check failed: %v\n%s", err, string(out))
		}
	}
}

func TestExportRejectsUnlockedSlice(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "tartarus.json"), []byte(`{
  "schema_version": 1,
  "name": "unlocked_demo",
  "mode": "greenfield",
  "triage": "tartarus_core",
  "purpose": "test",
  "env": "freestanding",
  "concurrency": "pure",
  "memory": "no_alloc",
  "header": "u.h",
  "sources": ["u.c"],
  "tests": ["test_u.c"],
  "unverified_boundary": "none"
}`), 0644)
	_ = os.WriteFile(filepath.Join(dir, "u.h"), []byte("int u_ok(void);\n"), 0644)
	_ = os.WriteFile(filepath.Join(dir, "u.c"), []byte("int u_ok(void) { return 1; }\n"), 0644)
	_ = os.WriteFile(filepath.Join(dir, "test_u.c"), []byte("int main(void) { return 0; }\n"), 0644)

	_, err := Export(Options{SliceDir: dir, OutDir: t.TempDir(), Verify: false})
	if err == nil {
		t.Fatalf("expected error on unlocked slice")
	}
	ee, ok := err.(*ExportError)
	if !ok || ee.RuleID != "T-EXPORT-LOCK" {
		t.Fatalf("expected T-EXPORT-LOCK, got %v", err)
	}
}

// TestDepRuleErrorKeepsContagion (CP 3.10): a contagion edge found through
// lock verification or dependency resolution keeps its own rule id.
func TestDepRuleErrorKeepsContagion(t *testing.T) {
	tc := &contract.TierContagionError{Edges: []contract.ContagionEdge{{From: "a", To: "b"}}}
	var ee *ExportError
	if err := depRuleError("T-EXPORT-LOCK", fmt.Errorf("compute lock: %w", tc)); !errors.As(err, &ee) || ee.RuleID != "T-L0-TIER-CONTAGION" {
		t.Fatalf("got %v", err)
	}
	if err := depRuleError("T-EXPORT-DEPS", errors.New("x")); !errors.As(err, &ee) || ee.RuleID != "T-EXPORT-DEPS" {
		t.Fatalf("got %v", err)
	}
}
