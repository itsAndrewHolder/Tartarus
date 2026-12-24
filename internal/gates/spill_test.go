package gates

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/gen"
)

func runSpill(t *testing.T, mode string) string {
	t.Helper()
	const codec = "t_spill_encode_u32,t_spill_decode_u32"
	return runSpillHarness(t, "testdata/spill_harness.c", mode, []gen.ContainerRequest{
		{Kind: gen.VecKind, Name: "sv", ElemType: "t_u32", ResidentCap: 8, Codec: codec},
		{Kind: gen.VecKind, Name: "rv", ElemType: "t_u32", ResidentCap: 256, Codec: "none"},
		{Kind: gen.PoolKind, Name: "sp", ElemType: "t_u32", ResidentCap: 8, Codec: codec},
		{Kind: gen.PoolKind, Name: "rp", ElemType: "t_u32", ResidentCap: 256, Codec: "none"},
	})
}

// runSpillHarness generates the containers, builds them with the harness,
// the spill code and a file kept in memory, and runs it in mode.
func runSpillHarness(t *testing.T, harness, mode string, reqs []gen.ContainerRequest) string {
	t.Helper()
	dir := t.TempDir()
	bin := filepath.Join(dir, "spill")
	args := []string{"-std=c89", "-pedantic-errors", "-Wall", "-Wextra", "-Werror", "-O2", "-I" + dir, "-o", bin}
	for _, p := range []string{"include/lanes/x86_64-gcc", "include", "core/t_os", "core/t_u64", "core/t_page", "core/t_spill", "core/t_page_policy", "core/t_atomic"} {
		args = append(args, "-I"+filepath.Join(f64Repo, p))
	}
	for _, req := range reqs {
		files, _, err := gen.RenderFiles(gen.DefaultRegistry, req, ".")
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if err := os.WriteFile(filepath.Join(dir, f.RelPath), []byte(f.Content), 0600); err != nil {
				t.Fatal(err)
			}
		}
		args = append(args, filepath.Join(dir, req.Name+".c"))
	}
	for _, p := range []string{"core/t_page/t_page.c", "core/t_page/t_page_release.c", "core/t_page/t_page_lane.c", "core/t_spill/t_spill.c", "core/t_spill/t_codec.c", "core/t_page_policy/t_page_policy.c", "core/t_atomic/t_atomic.x86_64.S", "include/tartarus_sync_pthreads.c", "core/t_rtmath/t_rtmath.c", "include/tartarus_runtime.c", "include/tartarus_rt_assert.c", "arch/linux/t_os_sys.x86_64.S"} {
		args = append(args, filepath.Join(f64Repo, p))
	}
	args = append(args, harness, "testdata/spill_os.c")
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	if out, err := exec.CommandContext(ctx, "gcc", args...).CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	out, err := exec.CommandContext(ctx, bin, mode).CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s", mode, err, out)
	}
	return string(out)
}

func TestPagingPolicy(t *testing.T) {
	t.Run("degraded_visible_and_secret_refused", func(t *testing.T) {
		out := runSpill(t, "policy")
		tr := TraceResult{PagingState: parsePagingState(out)}
		raw, err := json.Marshal(diag.Report{PagingState: pagingState([]TraceResult{{PagingState: "SPILL_ALLOWED"}, tr})})
		if err != nil || !strings.Contains(string(raw), `"paging_state":"DEGRADED_RESIDENT_ONLY"`) {
			t.Fatalf("probe %q report %s: %v", out, raw, err)
		}
	})
}
func TestSpillBacked(t *testing.T) {
	t.Run("pool_vec_8_frames", func(t *testing.T) {
		if out := runSpill(t, "compare"); parsePagingState(out) != "SPILL_ALLOWED" {
			t.Fatal(out)
		}
	})
}

// TestSpillBackedWide (CP 9.13k): a pool and a list with handles of two
// words keep every generation, link and record across their spill file, and
// releasing a stale handle whose page is in the file leaves the caller's pin
// alone.
func TestSpillBackedWide(t *testing.T) {
	const codec = "t_spill_encode_u32,t_spill_decode_u32"
	reqs := []gen.ContainerRequest{
		{Kind: gen.PoolKind, Name: "sw", ElemType: "t_u32", ResidentCap: 8, Codec: codec, Handle: gen.HandleWide},
		{Kind: gen.PoolKind, Name: "rw", ElemType: "t_u32", ResidentCap: 256, Codec: "none", Handle: gen.HandleWide},
		{Kind: gen.ListKind, Name: "sl", ElemType: "t_u32", ResidentCap: 8, Codec: codec, Handle: gen.HandleWide},
		{Kind: gen.ListKind, Name: "rl", ElemType: "t_u32", ResidentCap: 256, Codec: "none", Handle: gen.HandleWide},
	}
	for _, mode := range []string{"pool", "list"} {
		t.Run(mode, func(t *testing.T) {
			if out := runSpillHarness(t, "testdata/spill_wide_harness.c", mode, reqs); parsePagingState(out) != "SPILL_ALLOWED" {
				t.Fatal(out)
			}
		})
	}
}

func TestSpillFaults(t *testing.T) {
	t.Run("write_fault_stays_resident", func(t *testing.T) { runSpill(t, "fault") })
}
