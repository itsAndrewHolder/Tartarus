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

// TestPoolTemplate (CP 7.5): the pool kind is registered, refuses what it
// cannot emit, regenerates core/t_pool byte for byte (`gen check`), and a
// second instance with another name, type and capacity compiles as strict
// C89 and C23 next to core/t_page.
func TestPoolTemplate(t *testing.T) {
	repo := filepath.Join("..", "..")

	t.Run("registered", func(t *testing.T) {
		if !slices.Contains(Kinds(), PoolKind) {
			t.Fatalf("kinds %v lack %q", Kinds(), PoolKind)
		}
	})

	t.Run("rejects", func(t *testing.T) {
		base := ContainerRequest{Kind: PoolKind, ElemType: "t_u32", Name: "p", ResidentCap: 2, Codec: "none"}
		cases := map[string]func(r *ContainerRequest){
			"codec":     func(r *ContainerRequest) { r.Codec = "enc_fn,dec_fn" },
			"cap":       func(r *ContainerRequest) { r.ResidentCap = poolMaxPages + 1 },
			"long_name": func(r *ContainerRequest) { r.Name = "abcdefghijklmno" },
		}
		for name, mut := range cases {
			req := base
			mut(&req)
			if _, _, err := RenderFiles(DefaultRegistry, req, "."); !errors.Is(err, ErrUsage) {
				t.Errorf("%s: want ErrUsage, got %v", name, err)
			}
		}
		req := base
		req.Name = "abcdefghijklmn"
		if _, _, err := RenderFiles(DefaultRegistry, req, "."); err != nil {
			t.Errorf("14-character name must be accepted: %v", err)
		}
	})

	t.Run("zero_init", func(t *testing.T) {
		for in, want := range map[string]string{
			"t_u32": "(t_u32)0", "unsigned char": "(unsigned char)0", "t_u8 *": "NULL", "frame_rec_t": "{0}",
		} {
			if got := poolZeroInit(in); got != want {
				t.Errorf("poolZeroInit(%q) = %q, want %q", in, got, want)
			}
		}
	})

	t.Run("core_t_pool_matches", func(t *testing.T) {
		res, err := CheckSlice(DefaultRegistry, filepath.Join(repo, "core", "t_pool"))
		if err != nil {
			t.Fatalf("CheckSlice: %v", err)
		}
		if !res.Pass() {
			t.Fatalf("core/t_pool differs from its recorded generator command: %+v", res.Diffs)
		}
	})

	t.Run("other_instance_compiles", func(t *testing.T) {
		gcc, err := exec.LookPath("gcc")
		if err != nil {
			t.Skip("host gcc not found")
		}
		files, _, err := RenderFiles(DefaultRegistry, ContainerRequest{
			Kind: PoolKind, ElemType: "t_u16", Name: "frames", ResidentCap: 3, Codec: "none",
		}, ".")
		if err != nil {
			t.Fatalf("RenderFiles: %v", err)
		}
		dir := t.TempDir()
		for _, f := range files {
			if strings.Contains(f.Content, "t_pool") {
				t.Errorf("%s mentions t_pool: the name must be the only prefix", f.RelPath)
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
				"-c", filepath.Join(dir, "frames.c"), "-o", filepath.Join(dir, "frames.o")).CombinedOutput()
			cancel()
			if err != nil {
				t.Fatalf("%s: %v\n%s", std, err, out)
			}
		}
	})
}
