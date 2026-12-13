package gen

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// TestListTemplate (CP 7.24): the list kind is registered, refuses what it
// cannot emit, keeps every emitted line within 100 columns even at the
// longest legal name, regenerates core/t_list byte for byte (`gen check`),
// and alternate instances (including non-power-of-two cap and spill codec)
// compile cleanly as strict C89 and C23.
func TestListTemplate(t *testing.T) {
	repo := filepath.Join("..", "..")

	t.Run("registered", func(t *testing.T) {
		if !slices.Contains(Kinds(), ListKind) {
			t.Fatalf("kinds %v lack %q", Kinds(), ListKind)
		}
	})

	t.Run("rejects", func(t *testing.T) {
		base := ContainerRequest{Kind: ListKind, ElemType: "t_u32", Name: "l", ResidentCap: 2, Codec: "none"}
		cases := map[string]func(r *ContainerRequest){
			"codec":     func(r *ContainerRequest) { r.Codec = "enc_fn,dec_fn" },
			"cap":       func(r *ContainerRequest) { r.ResidentCap = listMaxPages + 1 },
			"long_name": func(r *ContainerRequest) { r.Name = "abcdefghijklmno" },
		}
		for name, mut := range cases {
			req := base
			mut(&req)
			if _, _, err := RenderFiles(DefaultRegistry, req, "."); !errors.Is(err, ErrUsage) {
				t.Errorf("%s: want ErrUsage, got %v", name, err)
			}
		}
	})

	t.Run("line_width", func(t *testing.T) {
		reqs := []ContainerRequest{
			{Kind: ListKind, ElemType: "t_u32", Name: "abcdefghijklmn", ResidentCap: 2, Codec: "none"},
			{Kind: ListKind, ElemType: "t_u32", Name: "abcdefghijklmn", ResidentCap: 1, Codec: "t_spill_encode_u32,t_spill_decode_u32"},
		}
		for _, req := range reqs {
			files, _, err := RenderFiles(DefaultRegistry, req, ".")
			if err != nil {
				t.Fatalf("RenderFiles(%+v): %v", req, err)
			}
			for _, f := range files {
				for idx, line := range strings.Split(f.Content, "\n") {
					if len(line) > mapLineLimit {
						t.Errorf("%s:%d (codec=%s): len=%d > %d: %q", f.RelPath, idx+1, req.Codec, len(line), mapLineLimit, line)
					}
				}
			}
		}
	})

	t.Run("core_t_list_matches", func(t *testing.T) {
		res, err := CheckSlice(DefaultRegistry, filepath.Join(repo, "core", "t_list"))
		if err != nil {
			t.Fatalf("CheckSlice: %v", err)
		}
		if !res.Pass() {
			t.Fatalf("core/t_list differs from its recorded generator command: %+v", res.Diffs)
		}
	})

	t.Run("other_instance_compiles", func(t *testing.T) {
		gcc, err := exec.LookPath("gcc")
		if err != nil {
			t.Skip("host gcc not found")
		}
		files, _, err := RenderFiles(DefaultRegistry, ContainerRequest{
			Kind: ListKind, ElemType: "t_u16", Name: "nodes", ResidentCap: 3, Codec: "none",
		}, ".")
		if err != nil {
			t.Fatalf("RenderFiles: %v", err)
		}
		dir := t.TempDir()
		for _, f := range files {
			if strings.Contains(f.Content, "t_list") || strings.Contains(f.Content, "t_pool") {
				t.Errorf("%s mentions t_list or t_pool: the name must be the only prefix", f.RelPath)
			}
			if err := os.WriteFile(filepath.Join(dir, f.RelPath), []byte(f.Content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		for _, std := range []string{"-std=c89", gccC23Std(t, gcc)} {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			out, err := exec.CommandContext(ctx, gcc, std, "-pedantic-errors", "-Wall", "-Wextra", "-Werror",
				"-I"+dir, "-I"+filepath.Join(repo, "core", "t_page"),
				"-I"+filepath.Join(repo, "include", "lanes", "x86_64-gcc"), "-I"+filepath.Join(repo, "include"),
				"-c", filepath.Join(dir, "nodes.c"), "-o", filepath.Join(dir, "nodes.o")).CombinedOutput()
			cancel()
			if err != nil {
				t.Fatalf("%s: %v\n%s", std, err, out)
			}
		}
	})

	t.Run("spill_instance_compiles", func(t *testing.T) {
		gcc, err := exec.LookPath("gcc")
		if err != nil {
			t.Skip("host gcc not found")
		}
		files, _, err := RenderFiles(DefaultRegistry, ContainerRequest{
			Kind: ListKind, ElemType: "t_u32", Name: "items", ResidentCap: 1, Codec: "t_spill_encode_u32,t_spill_decode_u32",
		}, ".")
		if err != nil {
			t.Fatalf("RenderFiles: %v", err)
		}
		dir := t.TempDir()
		for _, f := range files {
			if err := os.WriteFile(filepath.Join(dir, f.RelPath), []byte(f.Content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		for _, std := range []string{"-std=c89", gccC23Std(t, gcc)} {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			out, err := exec.CommandContext(ctx, gcc, std, "-pedantic-errors", "-Wall", "-Wextra", "-Werror",
				"-I"+dir, "-I"+filepath.Join(repo, "core", "t_spill"),
				"-I"+filepath.Join(repo, "core", "t_page"), "-I"+filepath.Join(repo, "core", "t_page_policy"),
				"-I"+filepath.Join(repo, "core", "t_os"), "-I"+filepath.Join(repo, "core", "t_u64"),
				"-I"+filepath.Join(repo, "core", "t_f64"),
				"-I"+filepath.Join(repo, "include", "lanes", "x86_64-gcc"), "-I"+filepath.Join(repo, "include"),
				"-c", filepath.Join(dir, "items.c"), "-o", filepath.Join(dir, "items.o")).CombinedOutput()
			cancel()
			if err != nil {
				t.Fatalf("%s: %v\n%s", std, err, out)
			}
		}
	})
}
