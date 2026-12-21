package export

import (
	"context"
	"errors"
	"fmt"
	"github.com/itsAndrewHolder/Tartarus/internal/gen"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/devmap"
	"github.com/itsAndrewHolder/Tartarus/internal/docker"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
	"github.com/itsAndrewHolder/Tartarus/internal/opencode"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

func TestExportRuntimeAssetsParity(t *testing.T) {
	for name, want := range map[string]string{
		"tartarus_arch.h":          TartarusArchH,
		"tartarus_sync.h":          TartarusSyncH,
		"tartarus_sync_pthreads.c": TartarusSyncPthreadsC,
		"tartarus_sync_single.c":   TartarusSyncSingleC,
	} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "include", name))
		if err != nil {
			t.Fatal(err)
		}
		if string(raw) != want {
			t.Fatalf("the %s asset in runtime_assets.go drifted from include/%s", name, name)
		}
	}
	// The host export ships the generated host-lane types header (CP 5.12).
	typesRaw, err := os.ReadFile(filepath.Join("..", "..", "include", "tartarus_types.h"))
	if err != nil {
		t.Fatal(err)
	}
	// CP 8.13: include/ holds the host fallback copy (no t_u64n, for -m32
	// builds); the export itself ships the full host-lane header.
	host, _ := lanes.Get(lanes.HostLane)
	if typesH, err := gen.LaneTypesHostHeader(host); err != nil || string(typesRaw) != typesH {
		t.Fatalf("include/tartarus_types.h is not the host lane's generated fallback header (%v)", err)
	}

	u64optRaw, err := os.ReadFile(filepath.Join("..", "..", "include", "tartarus_u64opt.h"))
	if err != nil {
		t.Fatal(err)
	}
	if string(u64optRaw) != TartarusU64OptH {
		t.Fatalf("TartarusU64OptH in runtime_assets.go drifted from include/tartarus_u64opt.h")
	}

	for name, want := range map[string]string{"tartarus.h": TartarusH, "tartarus_wire.h": TartarusWireH} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "include", name))
		if err != nil {
			t.Fatal(err)
		}
		// The shipped copy includes the exported types header with quotes.
		if strings.Replace(string(raw), "#include <tartarus_types.h>", "#include \"tartarus_types.h\"", 1) != want {
			t.Fatalf("the %s asset in runtime_assets.go drifted from include/%s", name, name)
		}
	}

	rtmathRaw, err := os.ReadFile(filepath.Join("..", "..", "core", "t_rtmath", "t_rtmath.c"))
	if err != nil {
		t.Fatal(err)
	}
	if string(rtmathRaw) != TRtMathC {
		t.Fatalf("TRtMathC in runtime_assets.go drifted from core/t_rtmath/t_rtmath.c")
	}
	rtmathF64Raw, err := os.ReadFile(filepath.Join("..", "..", "core", "t_rtmath", "t_rtmath_f64.c"))
	if err != nil {
		t.Fatal(err)
	}
	if string(rtmathF64Raw) != TRtMathF64C {
		t.Fatalf("TRtMathF64C in runtime_assets.go drifted from core/t_rtmath/t_rtmath_f64.c")
	}
}

// exportTestOverlay runs the same sandbox open-coding command as the CLI.
func exportTestOverlay(t *testing.T, slice string) func() (opencode.Overlay, error) {
	t.Helper()
	image := os.Getenv("TARTARUS_IMAGE")
	if image == "" {
		t.Skip("set TARTARUS_IMAGE to run the export integration test")
	}
	return func() (opencode.Overlay, error) {
		var overlay opencode.Overlay
		m, err := contract.LoadManifest(slice)
		if err != nil {
			return overlay, err
		}
		deps, err := contract.ResolveDeps(slice, m)
		if err != nil {
			return overlay, err
		}
		mounts := make([]docker.DepMount, 0, len(deps))
		var depFlags []string
		for _, dep := range deps {
			mounts = append(mounts, docker.DepMount{Name: dep.Name, HostDir: dep.Dir})
			depFlags = append(depFlags, "--dep", dep.Name)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
		defer cancel()
		return SandboxAssertionOverlay(ctx, image, slice, mounts, depFlags)
	}
}

// exportTestInline runs the same sandbox @tartarus-inline AST scan as the CLI.
func exportTestInline(t *testing.T, slice string) func() ([]InlineFunc, error) {
	t.Helper()
	image := os.Getenv("TARTARUS_IMAGE")
	if image == "" {
		t.Skip("set TARTARUS_IMAGE to run the export integration test")
	}
	return func() ([]InlineFunc, error) {
		m, err := contract.LoadManifest(slice)
		if err != nil {
			return nil, err
		}
		deps, err := contract.ResolveDeps(slice, m)
		if err != nil {
			return nil, err
		}
		mounts := make([]docker.DepMount, 0, len(deps))
		var depFlags []string
		for _, dep := range deps {
			mounts = append(mounts, docker.DepMount{Name: dep.Name, HostDir: dep.Dir})
			depFlags = append(depFlags, "--dep", dep.Name)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
		defer cancel()
		return SandboxInlineScan(ctx, image, slice, mounts, depFlags)
	}
}

func TestExportAmalgamatedAndModularCoreSlices(t *testing.T) {
	slices := []string{"t_rtmath", "t_json", "t_sha256", "t_lock", "t_pcheck"}
	for _, s := range slices {
		sliceDir := filepath.Join("..", "..", "core", s)

		amalgOut := filepath.Join(t.TempDir(), s+"-amalg")
		resA, err := Export(Options{
			SliceDir:   sliceDir,
			OutDir:     amalgOut,
			Version:    version.Number,
			Modular:    false,
			Verify:     true,
			OpenCode:   exportTestOverlay(t, sliceDir),
			InlineScan: exportTestInline(t, sliceDir),
		})
		if err != nil {
			t.Fatalf("amalgamated export %s failed: %v", s, err)
		}
		if !resA.Verified || len(resA.Files) != 3 {
			t.Fatalf("unexpected amalgamated result for %s: %+v", s, resA)
		}
		hBytes, _ := os.ReadFile(filepath.Join(amalgOut, s+".h"))
		if !strings.Contains(string(hBytes), "@tartarus-export version="+version.Number+" slice="+s) {
			t.Fatalf("missing provenance banner in %s.h", s)
		}

		modOut := filepath.Join(t.TempDir(), s+"-mod")
		resM, err := Export(Options{
			SliceDir:   sliceDir,
			OutDir:     modOut,
			Version:    version.Number,
			Modular:    true,
			Verify:     true,
			OpenCode:   exportTestOverlay(t, sliceDir),
			InlineScan: exportTestInline(t, sliceDir),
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
		sliceDir := filepath.Join("..", "..", "core", s)
		if _, err := Export(Options{
			SliceDir:   sliceDir,
			OutDir:     outDir,
			Version:    version.Number,
			Modular:    false,
			Verify:     true,
			OpenCode:   exportTestOverlay(t, sliceDir),
			InlineScan: exportTestInline(t, sliceDir),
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

    if (t_json_init(&p) != T_JSON_OK) {
        return 4;
    }
    if (t_sha256_hash((const t_u8 *)"", (t_u32)0U, digest) != T_SHA256_OK) {
        return 1;
    }
    if (t_sha256_to_hex(digest, hex, (t_u32)T_SHA256_HEX_SIZE, NULL) != T_SHA256_OK) {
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

func lockedCopy(t *testing.T, src string) string {
	t.Helper()
	dir := t.TempDir()
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.IsDir() || strings.HasPrefix(e.Name(), ".tartarus-") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(src, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, e.Name()), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m, err := contract.LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	lf, err := contract.ComputeLock(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	if err := contract.WriteLock(dir, lf); err != nil {
		t.Fatal(err)
	}
	return dir
}

// exportBannerGolden is the banner the nonportable_c99 fixture must carry.
const exportBannerGolden = `/* NON-PORTABLE EXPORT: slice npc99 is compliance tier c99_strict (Fixture for the non-portable banner: uses C99 line comments and loop declarations (CP 3.11)).
 * Non-portable files:
 *   npc99.h (c99_strict)
 *   npc99.c (c99_strict)
 * Build it only with a compiler for that tier; it is not portable C89. */
`

// TestExportBanner (CP 3.11): every file of a non-portable export, in both
// modes, starts with the golden banner, and a dist README.md carries it.
func TestExportBanner(t *testing.T) {
	dir := lockedCopy(t, filepath.Join("..", "..", "testdata", "nonportable_c99"))
	for _, modular := range []bool{false, true} {
		out := t.TempDir()
		res, err := Export(Options{SliceDir: dir, OutDir: out, Version: version.Number, Modular: modular})
		if err != nil {
			t.Fatalf("export (modular=%v): %v", modular, err)
		}
		if len(res.Files) < 3 || res.Files[len(res.Files)-1] != "README.md" {
			t.Fatalf("files %v", res.Files)
		}
		for _, f := range res.Files {
			b, err := os.ReadFile(filepath.Join(out, f))
			if err != nil {
				t.Fatal(err)
			}
			// CP 8.21c: a lane's device object is a linker object holding
			// only symbols (no text to carry a banner); it must be exactly
			// what internal/devmap writes for its lane.
			if filepath.Ext(f) == ".obj" {
				checkDeviceObjectAsset(t, f, b)
				continue
			}
			// The banner opens the file, or follows a line 1 provenance
			// comment it must never displace.
			body := string(b)
			if first, rest, _ := strings.Cut(body, "\n"); strings.HasPrefix(first, "/* @tartarus-") {
				body = rest
			}
			want := exportBannerGolden
			switch filepath.Ext(f) {
			case ".S":
				// After the file's first comment, as the exporter puts it.
				_, body, _ = strings.Cut(string(b), "*/\n")
			case ".asm":
				_, body, _ = strings.Cut(body, "\n")
				want = dosExportBanner(want)
			}
			if !strings.HasPrefix(body, want) {
				t.Fatalf("%s (modular=%v) lacks the golden banner:\n%.400s", f, modular, b)
			}
		}
	}
}

// TestPortableExportUnchanged (CP 3.11): a portable export (examples/ringbuf
// and the t_lock core with its deps) is byte-identical with and without the
// banner step, in both modes, and has no README.md.
func TestPortableExportUnchanged(t *testing.T) {
	slices := []string{lockedCopy(t, filepath.Join("..", "..", "examples", "ringbuf")), filepath.Join("..", "..", "core", "t_lock")}
	for _, dir := range slices {
		openCode := exportTestOverlay(t, dir)
		for _, modular := range []bool{false, true} {
			outA, outB := t.TempDir(), t.TempDir()
			ra, err := Export(Options{SliceDir: dir, OutDir: outA, Version: version.Number, Modular: modular, OpenCode: openCode})
			if err != nil {
				t.Fatal(err)
			}
			applyComplianceBanner = false
			rb, err := Export(Options{SliceDir: dir, OutDir: outB, Version: version.Number, Modular: modular, OpenCode: openCode})
			applyComplianceBanner = true
			if err != nil {
				t.Fatal(err)
			}
			if strings.Join(ra.Files, ",") != strings.Join(rb.Files, ",") {
				t.Fatalf("file lists differ: %v vs %v", ra.Files, rb.Files)
			}
			for _, f := range ra.Files {
				a, _ := os.ReadFile(filepath.Join(outA, f))
				b, _ := os.ReadFile(filepath.Join(outB, f))
				if string(a) != string(b) || f == "README.md" {
					t.Fatalf("%s/%s changed by the banner step (modular=%v)", dir, f, modular)
				}
			}
		}
	}
}

// checkDeviceObjectAsset fails unless body is the device object internal/devmap
// writes for the lane its export path names (CP 8.21c).
func checkDeviceObjectAsset(t *testing.T, f string, body []byte) {
	t.Helper()
	table, err := devmap.Load()
	if err != nil {
		t.Fatal(err)
	}
	for _, lane := range table.Lanes() {
		name, err := DeviceObjectAsset(lane)
		if err != nil {
			t.Fatal(err)
		}
		if filepath.ToSlash(f) != name {
			continue
		}
		want, _, err := table.WatcomOMF(lane)
		if err != nil {
			t.Fatal(err)
		}
		if string(body) != string(want) {
			t.Fatalf("%s differs from the device object devmap writes for %s", f, lane)
		}
		return
	}
	t.Fatalf("%s: an exported object that is no lane's device object", f)
}
