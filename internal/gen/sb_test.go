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

// TestSbTemplate (CP 7.11): the sb kind is registered, refuses what it
// cannot emit, keeps every line within 100 columns for the longest name (an element type other than char, a --type-header, a codec,
// too many pages, a name whose longest identifier passes 31 characters),
// regenerates core/t_sb's t_sb byte for byte (`gen check`), and an
// instance under another name compiles as strict C89 and C23 next to
// core/t_page and core/t_fmt with no identifier from the reference name.
func TestSbTemplate(t *testing.T) {
	repo := filepath.Join("..", "..")

	t.Run("registered", func(t *testing.T) {
		if !slices.Contains(Kinds(), SbKind) {
			t.Fatalf("kinds %v lack %q", Kinds(), SbKind)
		}
	})

	t.Run("rejects", func(t *testing.T) {
		base := ContainerRequest{Kind: SbKind, ElemType: "char", Name: "sb", ResidentCap: 2, Codec: "none"}
		cases := map[string]func(r *ContainerRequest){
			"type_u8":     func(r *ContainerRequest) { r.ElemType = "t_u8" },
			"type_header": func(r *ContainerRequest) { r.TypeHeader = "chars.h" },
			"codec":       func(r *ContainerRequest) { r.Codec = "enc_fn,dec_fn" },
			"cap":         func(r *ContainerRequest) { r.ResidentCap = sbMaxPages + 1 },
			"long_name":   func(r *ContainerRequest) { r.Name = "abcdefghijklmnopq" },
		}
		for name, mut := range cases {
			req := base
			mut(&req)
			if _, _, err := RenderFiles(DefaultRegistry, req, "."); !errors.Is(err, ErrUsage) {
				t.Errorf("%s: want ErrUsage, got %v", name, err)
			}
		}
		req := base
		req.Name = "abcdefghijklmnop"
		if _, _, err := RenderFiles(DefaultRegistry, req, "."); err != nil {
			t.Errorf("16-character name must be accepted: %v", err)
		}
	})

	t.Run("line_width", func(t *testing.T) {
		files, _, err := RenderFiles(DefaultRegistry, ContainerRequest{
			Kind: SbKind, ElemType: "char", Name: "abcdefghijklmnop", ResidentCap: sbMaxPages, Codec: "none",
		}, ".")
		if err != nil {
			t.Fatalf("RenderFiles: %v", err)
		}
		for _, f := range files {
			for i, ln := range strings.Split(f.Content, "\n") {
				if len(ln) > 100 {
					t.Errorf("%s:%d is %d columns (lint limit 100): %q", f.RelPath, i+1, len(ln), ln)
				}
			}
		}
	})

	t.Run("core_t_sb_matches", func(t *testing.T) {
		res, err := CheckSlice(DefaultRegistry, filepath.Join(repo, "core", "t_sb"))
		if err != nil {
			t.Fatalf("CheckSlice: %v", err)
		}
		if !res.Pass() {
			t.Fatalf("core/t_sb differs from its recorded generator command: %+v", res.Diffs)
		}
	})

	t.Run("instance_compiles", func(t *testing.T) {
		gcc, err := exec.LookPath("gcc")
		if err != nil {
			t.Skip("host gcc not found")
		}
		files, _, err := RenderFiles(DefaultRegistry, ContainerRequest{
			Kind: SbKind, ElemType: "char", Name: "log_sb", ResidentCap: 5, Codec: "none",
		}, ".")
		if err != nil {
			t.Fatalf("RenderFiles: %v", err)
		}
		dir := t.TempDir()
		for _, f := range files {
			if strings.Contains(f.Content, "t_sb") || strings.Contains(f.Content, "T_SB") {
				t.Errorf("%s mentions t_sb: the name must be the only prefix", f.RelPath)
			}
			if err := os.WriteFile(filepath.Join(dir, f.RelPath), []byte(f.Content), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		for _, std := range []string{"-std=c89", gccC23Std(t, gcc)} {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			out, err := exec.CommandContext(ctx, gcc, std, "-pedantic-errors", "-Wall", "-Wextra", "-Werror",
				"-I"+dir, "-I"+filepath.Join(repo, "core", "t_page"), "-I"+filepath.Join(repo, "core", "t_fmt"),
				"-I"+filepath.Join(repo, "core", "t_u64"),
				"-I"+filepath.Join(repo, "include", "lanes", "x86_64-gcc"), "-I"+filepath.Join(repo, "include"),
				"-c", filepath.Join(dir, "log_sb.c"), "-o", filepath.Join(dir, "log_sb.o")).CombinedOutput()
			cancel()
			if err != nil {
				t.Fatalf("%s: %v\n%s", std, err, out)
			}
		}
	})
}
