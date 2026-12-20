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

// TestMapTemplate (CP 7.8): the map kind is registered, needs --key bytes or
// --key u32 (and --key is refused for other kinds), refuses what it cannot
// emit, regenerates core/t_map byte for byte (`gen check`), round-trips --key
// through the recorded command, keeps every generated line within the lint's
// 100 columns for the longest accepted name, and an instance of several pages
// (a slot count that is not a power of two) compiles as strict C89 and C23.
func TestMapTemplate(t *testing.T) {
	repo := filepath.Join("..", "..")

	t.Run("registered", func(t *testing.T) {
		if !slices.Contains(Kinds(), MapKind) {
			t.Fatalf("kinds %v lack %q", Kinds(), MapKind)
		}
	})

	t.Run("rejects", func(t *testing.T) {
		base := ContainerRequest{Kind: MapKind, ElemType: "t_u32", Key: MapKeyBytes, Name: "m", ResidentCap: 1, Codec: "none"}
		cases := map[string]func(r *ContainerRequest){
			"codec":     func(r *ContainerRequest) { r.Codec = "enc_fn,dec_fn" },
			"cap":       func(r *ContainerRequest) { r.ResidentCap = mapMaxPages + 1 },
			"long_name": func(r *ContainerRequest) { r.Name = "abcdefghijklmno" },
			"no_key":    func(r *ContainerRequest) { r.Key = "" },
			"bad_key":   func(r *ContainerRequest) { r.Key = "u64" },
			"vec_key":   func(r *ContainerRequest) { r.Kind = VecKind },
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

	t.Run("core_t_map_matches", func(t *testing.T) {
		res, err := CheckSlice(DefaultRegistry, filepath.Join(repo, "core", "t_map"))
		if err != nil {
			t.Fatalf("CheckSlice: %v", err)
		}
		if !res.Pass() {
			t.Fatalf("core/t_map differs from its recorded generator commands: %+v", res.Diffs)
		}
	})

	t.Run("key_round_trips", func(t *testing.T) {
		req := ContainerRequest{Kind: MapKind, ElemType: "t_u32", Key: MapKeyU32, Name: "wm", ResidentCap: 2, Codec: "none"}
		cmd := FormatContainerCommand(req, ".")
		if !strings.Contains(cmd, "--type t_u32 --key u32 --name wm") {
			t.Fatalf("command %q lacks --key in place", cmd)
		}
		toks, err := SplitCommand(cmd)
		if err != nil {
			t.Fatal(err)
		}
		got, err := ParseContainerArgs(toks[3:])
		if err != nil {
			t.Fatal(err)
		}
		if got.Key != MapKeyU32 {
			t.Fatalf("parsed Key %q", got.Key)
		}
		vec := FormatContainerCommand(ContainerRequest{Kind: VecKind, ElemType: "t_u32", Name: "v", ResidentCap: 2, Codec: "none"}, ".")
		if strings.Contains(vec, "--key") {
			t.Fatalf("command %q names --key without one", vec)
		}
	})

	t.Run("lines_fit_and_multi_page_compiles", func(t *testing.T) {
		dir := t.TempDir()
		for _, key := range []string{MapKeyBytes, MapKeyU32} {
			for _, cap := range []int{1, 13} {
				name := "abcdefghijklmn"
				if cap > 1 {
					name = "mp" + key
				}
				files, _, err := RenderFiles(DefaultRegistry, ContainerRequest{
					Kind: MapKind, ElemType: "t_u32", Key: key, Name: name, ResidentCap: cap, Codec: "none",
				}, ".")
				if err != nil {
					t.Fatalf("RenderFiles %s/%d: %v", key, cap, err)
				}
				for _, f := range files {
					if f.RelPath == name+".h" {
						if !strings.Contains(f.Content, strings.ToUpper(name)+"_CAPACITY =") ||
							!strings.Contains(f.Content, name+"_cap(") {
							t.Errorf("%s: expected distinct capacity constant and query", f.RelPath)
						}
					}
					for i, ln := range strings.Split(f.Content, "\n") {
						if len(ln) > mapLineLimit {
							t.Errorf("%s/%d %s:%d has %d columns", key, cap, f.RelPath, i+1, len(ln))
						}
					}
					if err := os.WriteFile(filepath.Join(dir, f.RelPath), []byte(f.Content), 0o644); err != nil {
						t.Fatal(err)
					}
				}
			}
		}
		gcc, err := exec.LookPath("gcc")
		if err != nil {
			t.Skip("host gcc not found")
		}
		for _, src := range []string{"mpbytes.c", "mpu32.c"} {
			for _, std := range []string{"-std=c89", gccC23Std(t, gcc)} {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
				out, err := exec.CommandContext(ctx, gcc, std, "-pedantic-errors", "-Wall", "-Wextra", "-Werror",
					"-I"+dir, "-I"+filepath.Join(repo, "core", "t_page"),
					"-I"+filepath.Join(repo, "include", "lanes", "x86_64-gcc"), "-I"+filepath.Join(repo, "include"),
					"-c", filepath.Join(dir, src), "-o", filepath.Join(dir, src+".o")).CombinedOutput()
				cancel()
				if err != nil {
					t.Fatalf("%s %s: %v\n%s", src, std, err, out)
				}
			}
		}
	})
}
