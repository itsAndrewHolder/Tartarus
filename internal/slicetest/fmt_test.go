package slicetest

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/gen"
)

// fmtRun builds the C files srcs (a main among them) with host gcc against
// core/t_sb, core/t_fmt, core/t_page, core/t_rtmath, core/t_u64 and the host runtime
// shim testdata/fmt_rt_shim.c for each host lane,
// under ASan and UBSan, plus genDir's sources when set, runs the program
// and returns its "key value" lines, which must agree across lanes. x86_64
// links the native t_u64 backend and i386 the pair backend, as the
// registry selects them. i386 is skipped with a log line when the host
// cannot build it.
func fmtRun(t *testing.T, genDir string, srcs ...string) map[string]string {
	t.Helper()
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("host gcc not found")
	}
	fmtDir := filepath.Join(f64Repo, "core", "t_fmt")
	sbDir := filepath.Join(f64Repo, "core", "t_sb")
	page := filepath.Join(f64Repo, "core", "t_page")
	rt := filepath.Join(f64Repo, "core", "t_rtmath")
	u64 := filepath.Join(f64Repo, "core", "t_u64")
	var ref string
	kv := map[string]string{}
	for _, ln := range vecLanes {
		bin := filepath.Join(t.TempDir(), "fmt_"+ln.name)
		backend := "t_u64_pair.c"
		if ln.name == "x86_64" {
			backend = "t_u64_native.c"
		}
		args := []string{"-std=c89", "-pedantic-errors", "-O1", "-g", "-Wall", "-Wextra", "-Werror",
			"-fsanitize=address,undefined", "-fno-sanitize-recover=all"}
		if genDir != "" {
			args = append(args, "-I"+genDir)
		}
		args = append(args, "-I"+sbDir, "-I"+fmtDir, "-I"+page, "-I"+u64,
			"-I"+filepath.Join(f64Repo, "include", "lanes", ln.types), "-I"+filepath.Join(f64Repo, "include"))
		args = append(args, srcs...)
		args = append(args, filepath.Join("testdata", "fmt_rt_shim.c"))
		args = append(args, filepath.Join(fmtDir, "t_fmt.c"), filepath.Join(page, "t_page.c"),
			filepath.Join(rt, "t_rtmath.c"), filepath.Join(u64, backend), "-o", bin)
		if ln.flag != "" {
			args = append([]string{ln.flag}, args...)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		out, err := exec.CommandContext(ctx, gcc, args...).CombinedOutput()
		if err != nil {
			cancel()
			if ln.flag != "" {
				t.Logf("%s: host cannot build (%v); skipped", ln.name, strings.TrimSpace(string(out)))
				continue
			}
			t.Fatalf("build %s: %v\n%s", ln.name, err, out)
		}
		res, err := exec.CommandContext(ctx, bin).CombinedOutput()
		cancel()
		if err != nil {
			t.Fatalf("run %s: %v\n%s", ln.name, err, res)
		}
		if ref == "" {
			ref = string(res)
			for _, l := range strings.Split(strings.TrimSpace(ref), "\n") {
				f := strings.Fields(l)
				if len(f) != 2 {
					t.Fatalf("%s: bad line %q", ln.name, l)
				}
				if _, dup := kv[f[0]]; dup {
					t.Fatalf("%s: duplicate key %q", ln.name, f[0])
				}
				kv[f[0]] = f[1]
			}
		} else if ref != string(res) {
			t.Fatalf("%s output differs from x86_64:\n%s\nvs\n%s", ln.name, res, ref)
		}
	}
	return kv
}

// TestFmtOverflowSticky (CP 7.11): the fixture core/t_sb/test_fmt_overflow_sticky.c
// (an 8-char fixed buffer; append 5 then 5 chars; one more char) runs on
// the reference t_sb instance: the second append and the extra char are
// T_SB_OVERFLOW (1), the status stays OVERFLOW, the length stays 5, the
// view is refused, the buffer holds "hello" and its NUL, and the guard
// chars after the buffer never change; x86_64 = i386.
func TestFmtOverflowSticky(t *testing.T) {
	sbDir := filepath.Join(f64Repo, "core", "t_sb")
	kv := fmtRun(t, "", filepath.Join(sbDir, "test_fmt_overflow_sticky.c"), filepath.Join(sbDir, "t_sb.c"))
	vecWant(t, kv, map[string]string{
		"init": "0", "first": "0", "len_first": "5", "second": "1", "status_second": "1",
		"len_second": "5", "one_more": "1", "status_sticky": "1", "len_unchanged": "5",
		"view_refused": "1", "content": "1", "guard": "1",
	})
}

// TestFmtPagedEqualsFixed (CP 7.11): a builder generated from the sb
// template with 4096 pages (64 KB) produces the same 65536 chars in paged
// mode as in fixed mode over a 64 KB buffer, for one pseudo-random
// sequence of every append kind; every call returns the same status on
// both, a refused hex width is recorded on both, the 65537th char is
// OVERFLOW on both and no page stays pinned; x86_64 = i386.
func TestFmtPagedEqualsFixed(t *testing.T) {
	t.Run("64kb", func(t *testing.T) {
		dir := t.TempDir()
		files, _, err := gen.RenderFiles(gen.DefaultRegistry, gen.ContainerRequest{
			Kind: gen.SbKind, ElemType: "char", Name: "big", ResidentCap: 4096, Codec: "none",
		}, ".")
		if err != nil {
			t.Fatalf("RenderFiles: %v", err)
		}
		for _, f := range files {
			if err := os.WriteFile(filepath.Join(dir, f.RelPath), []byte(f.Content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		kv := fmtRun(t, dir, filepath.Join("testdata", "fmt_paged_harness.c"), filepath.Join(dir, "big.c"))
		vecWant(t, kv, map[string]string{
			"fixed_len": "65536", "paged_len": "65536", "final_len": "65536", "ops_ge_5000": "1",
			"refused_width": "1", "status_bad": "0", "byte_bad": "0", "pins": "0",
		})
	})
}
