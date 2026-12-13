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

// TestVecTemplate (CP 7.6): the vec kind is registered, refuses what it
// cannot emit, regenerates core/t_vec byte for byte (`gen check`), and an
// instance over a struct element type declared in a --type-header compiles
// as strict C89 and C23 next to core/t_page; --type-header round-trips
// through the recorded command and is refused when it is not a plain
// relative header path.
func TestVecTemplate(t *testing.T) {
	repo := filepath.Join("..", "..")

	t.Run("registered", func(t *testing.T) {
		if !slices.Contains(Kinds(), VecKind) {
			t.Fatalf("kinds %v lack %q", Kinds(), VecKind)
		}
	})

	t.Run("rejects", func(t *testing.T) {
		base := ContainerRequest{Kind: VecKind, ElemType: "t_u32", Name: "v", ResidentCap: 2, Codec: "none"}
		cases := map[string]func(r *ContainerRequest){
			"codec":       func(r *ContainerRequest) { r.Codec = "enc_fn,dec_fn" },
			"cap":         func(r *ContainerRequest) { r.ResidentCap = vecMaxPages + 1 },
			"long_name":   func(r *ContainerRequest) { r.Name = "abcdefghijklmno" },
			"hdr_parent":  func(r *ContainerRequest) { r.TypeHeader = "../frame.h" },
			"hdr_abs":     func(r *ContainerRequest) { r.TypeHeader = "/usr/include/frame.h" },
			"hdr_not_h":   func(r *ContainerRequest) { r.TypeHeader = "frame.c" },
			"hdr_quote":   func(r *ContainerRequest) { r.TypeHeader = "fr\"ame.h" },
			"hdr_bslash":  func(r *ContainerRequest) { r.TypeHeader = "sub\\frame.h" },
			"hdr_too_big": func(r *ContainerRequest) { r.TypeHeader = strings.Repeat("a", 64) + ".h" },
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

	t.Run("core_t_vec_matches", func(t *testing.T) {
		res, err := CheckSlice(DefaultRegistry, filepath.Join(repo, "core", "t_vec"))
		if err != nil {
			t.Fatalf("CheckSlice: %v", err)
		}
		if !res.Pass() {
			t.Fatalf("core/t_vec differs from its recorded generator command: %+v", res.Diffs)
		}
	})

	t.Run("type_header_round_trips", func(t *testing.T) {
		req := ContainerRequest{Kind: VecKind, ElemType: "frame_t", TypeHeader: "sub/frame.h", Name: "fv", ResidentCap: 3, Codec: "none"}
		cmd := FormatContainerCommand(req, ".")
		if !strings.Contains(cmd, "--type frame_t --type-header sub/frame.h --name fv") {
			t.Fatalf("command %q lacks --type-header in place", cmd)
		}
		toks, err := SplitCommand(cmd)
		if err != nil {
			t.Fatal(err)
		}
		got, err := ParseContainerArgs(toks[3:])
		if err != nil {
			t.Fatal(err)
		}
		if got.TypeHeader != "sub/frame.h" {
			t.Fatalf("parsed TypeHeader %q", got.TypeHeader)
		}
		plain := FormatContainerCommand(ContainerRequest{Kind: VecKind, ElemType: "t_u32", Name: "fv", ResidentCap: 3, Codec: "none"}, ".")
		if strings.Contains(plain, "--type-header") {
			t.Fatalf("command %q names --type-header without one", plain)
		}
	})

	t.Run("struct_instance_compiles", func(t *testing.T) {
		gcc, err := exec.LookPath("gcc")
		if err != nil {
			t.Skip("host gcc not found")
		}
		files, _, err := RenderFiles(DefaultRegistry, ContainerRequest{
			Kind: VecKind, ElemType: "frame_t", TypeHeader: "frame.h", Name: "frames", ResidentCap: 3, Codec: "none",
		}, ".")
		if err != nil {
			t.Fatalf("RenderFiles: %v", err)
		}
		dir := t.TempDir()
		hdr := "#ifndef FRAME_H\n#define FRAME_H\n#include \"tartarus.h\"\ntypedef struct frame_s { t_u32 node; t_u16 next; } frame_t;\n#endif\n"
		if err := os.WriteFile(filepath.Join(dir, "frame.h"), []byte(hdr), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			if strings.Contains(f.Content, "t_vec") {
				t.Errorf("%s mentions t_vec: the name must be the only prefix", f.RelPath)
			}
			if strings.HasSuffix(f.RelPath, ".h") && !strings.Contains(f.Content, "#include \"frame.h\"\n") {
				t.Errorf("%s does not include the type header", f.RelPath)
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
