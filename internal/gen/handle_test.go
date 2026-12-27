package gen

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const handleSpillCodec = "t_spill_encode_u32,t_spill_decode_u32"

func writeRendered(t *testing.T, dir string, req ContainerRequest) []RenderedFile {
	t.Helper()
	files, _, err := RenderFiles(DefaultRegistry, req, ".")
	if err != nil {
		t.Fatalf("RenderFiles(%+v): %v", req, err)
	}
	for _, f := range files {
		if err := os.WriteFile(filepath.Join(dir, f.RelPath), []byte(f.Content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return files
}

// handleCompile compiles one file of dir as std and returns the compiler's
// output and error.
func handleCompile(t *testing.T, gcc, std, dir, file string) (string, error) {
	t.Helper()
	repo := filepath.Join("..", "..")
	args := []string{std, "-pedantic-errors", "-Wall", "-Wextra", "-Werror", "-I" + dir}
	for _, p := range []string{"core/t_page", "core/t_page_shared", "core/t_spinlock", "core/t_atomic", "core/t_page_policy", "core/t_spill", "core/t_os", "core/t_u64", "include/lanes/x86_64-gcc", "include"} {
		args = append(args, "-I"+filepath.Join(repo, filepath.FromSlash(p)))
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	out, err := exec.CommandContext(ctx, gcc, append(args, "-c", filepath.Join(dir, file), "-o", filepath.Join(dir, "out.o"))...).CombinedOutput()
	return string(out), err
}

// TestHandleOption (CP 9.13k): --handle takes packed or wide, for pools and
// lists only; packed is the default and leaves no trace in the output or in
// the recorded command.
func TestHandleOption(t *testing.T) {
	for _, tc := range []struct{ kind, handle string }{
		{PoolKind, "narrow"}, {ListKind, "64"}, {VecKind, HandleWide}, {MapKind, HandleWide}, {SbKind, HandleWide},
	} {
		req := ContainerRequest{Kind: tc.kind, ElemType: "t_u32", Name: "x", ResidentCap: 2, Codec: "none", Handle: tc.handle}
		if tc.kind == MapKind {
			req.Key = "t_u32"
		}
		if _, _, err := RenderFiles(DefaultRegistry, req, "."); !errors.Is(err, ErrUsage) || !strings.Contains(err.Error(), "--handle") {
			t.Errorf("%s --handle %s: want ErrUsage about --handle, got %v", tc.kind, tc.handle, err)
		}
	}
	for _, kind := range []string{PoolKind, ListKind} {
		req := ContainerRequest{Kind: kind, ElemType: "t_u32", Name: "x", ResidentCap: 2, Codec: "none"}
		plain, _, err := RenderFiles(DefaultRegistry, req, ".")
		if err != nil {
			t.Fatal(err)
		}
		req.Handle = HandlePacked
		packed, _, err := RenderFiles(DefaultRegistry, req, ".")
		if err != nil {
			t.Fatal(err)
		}
		req.Handle = HandleWide
		wide, _, err := RenderFiles(DefaultRegistry, req, ".")
		if err != nil {
			t.Fatal(err)
		}
		for i := range plain {
			if plain[i].Content != packed[i].Content {
				t.Errorf("%s %s: --handle packed differs from no option", kind, plain[i].RelPath)
			}
			if strings.Contains(plain[i].Content, "--handle") || strings.Contains(plain[i].Content, "x_handle_t") {
				t.Errorf("%s %s: the packed form mentions the wide one", kind, plain[i].RelPath)
			}
			if !strings.Contains(wide[i].Content, "--handle wide") {
				t.Errorf("%s %s: the recorded command lacks --handle wide", kind, wide[i].RelPath)
			}
			if strings.Contains(strings.NewReplacer("@tartarus-file", "", " @tartarus-resource acquire=", "", " @tartarus-resource keeps=", "").Replace(wide[i].Content), "@") {
				t.Errorf("%s %s: a template token is left", kind, wide[i].RelPath)
			}
		}
	}
}

// TestHandleWideCompiles (CP 9.13k): wide pools and lists compile as strict
// C89 and C23, resident, shared and with a spill codec, with the longest
// legal name, and no emitted line is longer than 100 columns.
func TestHandleWideCompiles(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("host gcc not found")
	}
	for _, tc := range []struct {
		name string
		req  ContainerRequest
	}{
		{"pool", ContainerRequest{Kind: PoolKind, ElemType: "t_u16", Name: "frames", ResidentCap: 3, Codec: "none"}},
		{"pool_shared", ContainerRequest{Kind: PoolKind, ElemType: "t_u32", Name: "abcdefghijklmn", ResidentCap: 2, Codec: "none", Shared: true}},
		{"pool_codec", ContainerRequest{Kind: PoolKind, ElemType: "t_u32", Name: "abcdefghijklmn", ResidentCap: 2, Codec: handleSpillCodec}},
		{"list", ContainerRequest{Kind: ListKind, ElemType: "t_u16", Name: "nodes", ResidentCap: 3, Codec: "none"}},
		{"list_codec", ContainerRequest{Kind: ListKind, ElemType: "t_u32", Name: "abcdefghijklmn", ResidentCap: 1, Codec: handleSpillCodec}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tc.req.Handle = HandleWide
			dir := t.TempDir()
			for _, f := range writeRendered(t, dir, tc.req) {
				for i, line := range strings.Split(f.Content, "\n") {
					if len(line) > mapLineLimit {
						t.Errorf("%s:%d: %d columns: %q", f.RelPath, i+1, len(line), line)
					}
				}
			}
			for _, std := range []string{"-std=c89", gccC23Std(t, gcc)} {
				if out, err := handleCompile(t, gcc, std, dir, tc.req.Name+".c"); err != nil {
					t.Fatalf("%s: %v\n%s", std, err, out)
				}
			}
		})
	}
}

// TestHandleTypesDoNotMix (CP 9.13k): a wide handle is a type of its own.
// The compiler refuses a packed handle, a number and the handle of another
// container where one is wanted, and the other way round, so no code can
// turn one form into the other by an assignment or a call. Each refusal
// stands next to the same program with the right type, which compiles.
func TestHandleTypesDoNotMix(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("host gcc not found")
	}
	dir := t.TempDir()
	for _, req := range []ContainerRequest{
		{Kind: PoolKind, ElemType: "t_u32", Name: "np", ResidentCap: 2, Codec: "none"},
		{Kind: PoolKind, ElemType: "t_u32", Name: "wp", ResidentCap: 2, Codec: "none", Handle: HandleWide},
		{Kind: ListKind, ElemType: "t_u32", Name: "nl", ResidentCap: 2, Codec: "none"},
		{Kind: ListKind, ElemType: "t_u32", Name: "wl", ResidentCap: 2, Codec: "none", Handle: HandleWide},
	} {
		writeRendered(t, dir, req)
	}
	const head = "#include \"np.h\"\n#include \"wp.h\"\n#include \"nl.h\"\n#include \"wl.h\"\nvoid use(np_t *np, wp_t *wp, nl_t *nl, wl_t *wl, t_u32 n, wp_handle_t p, wl_handle_t l);\n" +
		"void use(np_t *np, wp_t *wp, nl_t *nl, wl_t *wl, t_u32 n, wp_handle_t p, wl_handle_t l)\n{\n    (void)np;\n    (void)wp;\n    (void)nl;\n    (void)wl;\n    (void)n;\n    (void)p;\n    (void)l;\n"
	at := fmt.Sprintf("use.c:%d:", strings.Count(head, "\n")+1)
	for _, tc := range []struct {
		name, line string
		ok         bool
	}{
		{"right_types", "(void)np_free(np, n); (void)wp_free(wp, p); (void)nl_remove(nl, n); (void)wl_remove(wl, l);", true},
		{"number_to_wide_pool", "(void)wp_free(wp, n);", false},
		{"number_to_wide_list", "(void)wl_remove(wl, n);", false},
		{"wide_to_packed_pool", "(void)np_free(np, p);", false},
		{"wide_to_packed_list", "(void)nl_remove(nl, l);", false},
		{"wide_pool_to_wide_list", "(void)wl_remove(wl, p);", false},
		{"wide_list_to_wide_pool", "(void)wp_free(wp, l);", false},
		{"wide_out_of_packed_alloc", "(void)np_alloc(np, &p);", false},
		{"packed_out_of_wide_alloc", "(void)wp_alloc(wp, &n);", false},
		{"cast_number_to_wide", "p = (wp_handle_t)n;", false},
		{"cast_wide_to_number", "n = (t_u32)p;", false},
		{"compare_wide", "n = (p == p) ? 1U : 0U;", false},
	} {
		if err := os.WriteFile(filepath.Join(dir, "use.c"), []byte(head+"    "+tc.line+"\n}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		out, err := handleCompile(t, gcc, "-std=c89", dir, "use.c")
		if tc.ok && err != nil {
			t.Fatalf("%s must compile: %v\n%s", tc.name, err, out)
		}
		if !tc.ok && (err == nil || !strings.Contains(out, at)) {
			t.Errorf("%s: want a refusal at %s, got %v\n%s", tc.name, at, err, out)
		}
	}
}
