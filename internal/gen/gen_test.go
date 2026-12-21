package gen

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/lanes"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

// gccC23Std returns gcc's C23 flag (-std=c23 on GCC 14+, -std=c2x before).
func gccC23Std(t *testing.T, gcc string) string {
	t.Helper()
	cmd := exec.Command(gcc, "-std=c23", "-fsyntax-only", "-x", "c", "-")
	cmd.Stdin = strings.NewReader("int x;\n")
	if cmd.Run() == nil {
		return "-std=c23"
	}
	return "-std=c2x"
}

func copyDir(t *testing.T, src, dst string) {
	t.Helper()
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatalf("read dir %s: %v", src, err)
	}
	for _, e := range entries {
		sp := filepath.Join(src, e.Name())
		dp := filepath.Join(dst, e.Name())
		if e.IsDir() {
			if err := os.MkdirAll(dp, 0o755); err != nil {
				t.Fatal(err)
			}
			copyDir(t, sp, dp)
			continue
		}
		data, err := os.ReadFile(sp)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dp, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestGenCheck(t *testing.T) {
	fixtureDir := filepath.Join("..", "..", "testdata", "gen_container")

	t.Run("committed_output_passes", func(t *testing.T) {
		res, err := CheckSlice(DefaultRegistry, fixtureDir)
		if err != nil {
			t.Fatalf("CheckSlice(%s) error: %v", fixtureDir, err)
		}
		if !res.Pass() {
			t.Fatalf("expected gen check pass, got diffs: %+v", res.Diffs)
		}
		if res.CheckedEntries != 1 {
			t.Fatalf("CheckedEntries = %d, want 1", res.CheckedEntries)
		}
		if res.CheckedFiles != 2 {
			t.Fatalf("CheckedFiles = %d, want 2", res.CheckedFiles)
		}
	})

	// CP 5.12: every lane's tartarus_types.h, the host copy and
	// include/generated.json regenerate byte-identically, carry plain
	// typedefs only, and a hand edit or a stale lane directory fails.
	t.Run("lanetypes_regenerate_identical", func(t *testing.T) {
		root := filepath.Join("..", "..")
		res, err := CheckLaneTypes(root)
		if err != nil {
			t.Fatal(err)
		}
		// CP 8.21 + 9.12: types, sys and thread headers per lane, plus host copies,
		// paging table, generated.json, and kernel ABI headers.
		if !res.Pass() || res.CheckedFiles != 3*len(lanes.All())+5+len(KernelABILanes())+1 {
			t.Fatalf("committed lane headers drifted (%d files checked): %+v", res.CheckedFiles, res.Diffs)
		}
		for _, l := range lanes.All() {
			raw, err := os.ReadFile(filepath.Join(root, LaneTypesFile(l.Name)))
			if err != nil {
				t.Fatal(err)
			}
			body := string(raw)
			for _, banned := range []string{"#if ", "#ifdef", "#elif", "#else", "#error", "USHRT_MAX", "UINT_MAX", "ULONG_MAX"} {
				if strings.Contains(body, banned) {
					t.Errorf("%s contains %q", LaneTypesFile(l.Name), banned)
				}
			}
			want := "typedef unsigned int t_u32;"
			if l.DataModel == lanes.DataModelI16LP32 {
				want = "typedef unsigned long t_u32;"
			}
			if !strings.Contains(body, want) {
				t.Errorf("%s: missing %q", LaneTypesFile(l.Name), want)
			}
			// CP 8.13: t_u64n only where long is 64 bits; never in the host
			// fallback copy that -m32 builds use.
			if got := strings.Contains(body, "typedef unsigned long t_u64n;"); got != (l.DataModel == lanes.DataModelLP64) {
				t.Errorf("%s: t_u64n present = %v on data model %s", LaneTypesFile(l.Name), got, l.DataModel)
			}
			sys, err := os.ReadFile(filepath.Join(root, LaneSysFile(l.Name)))
			if err != nil {
				t.Fatal(err)
			}
			size := "4U"
			if l.DataModel == lanes.DataModelLP64 {
				size = "8U"
			}
			if !strings.Contains(string(sys), "typedef signed long t_isys;") || !strings.Contains(string(sys), "(sizeof(t_isys) == "+size+")") {
				t.Errorf("%s: want t_isys as long with size %s:\n%s", LaneSysFile(l.Name), size, sys)
			}
			// The runtime ABI word is the C int: 16 bits only on I16LP32.
			intSize := "4U"
			if l.DataModel == lanes.DataModelI16LP32 {
				intSize = "2U"
			}
			if !strings.Contains(string(sys), "typedef signed int t_irt;") || !strings.Contains(string(sys), "(sizeof(t_irt) == "+intSize+")") {
				t.Errorf("%s: want t_irt as int with size %s:\n%s", LaneSysFile(l.Name), intSize, sys)
			}
		}

		tmp := t.TempDir()
		if _, err := GenerateLaneTypes(tmp, false); err != nil {
			t.Fatal(err)
		}
		if res, err := CheckLaneTypes(tmp); err != nil || !res.Pass() {
			t.Fatalf("fresh generation does not check clean: %v %+v", err, res)
		}
		hostCopy := filepath.Join(tmp, filepath.FromSlash(LaneTypesHostFile))
		if err := os.WriteFile(hostCopy, []byte("#ifndef TARTARUS_TYPES_H\n#define TARTARUS_TYPES_H\n#endif\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := GenerateLaneTypes(tmp, false); !errors.Is(err, ErrHandEdited) {
			t.Fatalf("hand-written host copy overwritten without --force: %v", err)
		}
		if err := os.MkdirAll(filepath.Join(tmp, "include", "lanes", "gone-lane"), 0o755); err != nil {
			t.Fatal(err)
		}
		res, err = CheckLaneTypes(tmp)
		if err != nil {
			t.Fatal(err)
		}
		if res.Pass() || len(res.Diffs) != 2 {
			t.Fatalf("want the hand edit and the stale lane directory reported, got %+v", res.Diffs)
		}
	})

	t.Run("hand_edit_fails", func(t *testing.T) {
		tmp := t.TempDir()
		copyDir(t, fixtureDir, tmp)

		target := filepath.Join(tmp, "gen_stub.c")
		data, err := os.ReadFile(target)
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(data), "\n")
		editedLine := -1
		for i, ln := range lines {
			if strings.Contains(ln, "box->count = (t_u32)0U;") {
				lines[i] = "    box->count = (t_u32)1U; /* hand edit */"
				editedLine = i + 1
				break
			}
		}
		if editedLine < 0 {
			t.Fatalf("could not locate expected line in gen_stub.c")
		}
		if err := os.WriteFile(target, []byte(strings.Join(lines, "\n")), 0o644); err != nil {
			t.Fatal(err)
		}

		res, err := CheckSlice(DefaultRegistry, tmp)
		if err != nil {
			t.Fatalf("CheckSlice returned unexpected error: %v", err)
		}
		if res.Pass() {
			t.Fatalf("expected gen check to fail after hand-editing gen_stub.c")
		}
		if len(res.Diffs) != 1 {
			t.Fatalf("expected 1 diff, got %+v", res.Diffs)
		}
		if res.Diffs[0].File != "gen_stub.c" {
			t.Fatalf("diff file = %q, want gen_stub.c", res.Diffs[0].File)
		}
		if res.Diffs[0].Line != editedLine {
			t.Fatalf("diff line = %d, want %d", res.Diffs[0].Line, editedLine)
		}
		if res.Diffs[0].Reason == "" || !strings.Contains(res.Diffs[0].Committed, "hand edit") || !strings.Contains(res.Diffs[0].Regenerated, "box->count = (t_u32)0U;") {
			t.Fatalf("expected non-empty diff details, got %+v", res.Diffs[0])
		}
	})
}

func TestGenFramework(t *testing.T) {
	t.Run("rejects_function_like_macro", func(t *testing.T) {
		reg := NewRegistry()
		err := reg.Register("badmacro", TemplateFunc(func(req ContainerRequest) ([]OutputFile, error) {
			return []OutputFile{
				{
					RelPath: req.Name + ".h",
					Body: "#ifndef BAD_H\n#define BAD_H\n" +
						"#define ADD(a, b) ((a) + (b))\n" +
						"#endif\n",
				},
			}, nil
		}))
		if err != nil {
			t.Fatalf("Register: %v", err)
		}

		outDir := t.TempDir()
		_, err = GenerateContainer(reg, ContainerRequest{
			Kind:        "badmacro",
			ElemType:    "t_u32",
			Name:        "bad_box",
			ResidentCap: 4,
			Codec:       "none",
			OutDir:      outDir,
		}, outDir)
		if !errors.Is(err, ErrFunctionLikeMacro) {
			t.Fatalf("expected ErrFunctionLikeMacro, got %v", err)
		}
		if !strings.Contains(err.Error(), "ADD") {
			t.Fatalf("expected macro name ADD in error, got %v", err)
		}
		if _, statErr := os.Stat(filepath.Join(outDir, "bad_box.h")); !errors.Is(statErr, os.ErrNotExist) {
			t.Fatalf("rejected template must not write output file to disk")
		}
	})

	t.Run("rejects_line_spliced_and_comment_obfuscated_macro", func(t *testing.T) {
		cases := []struct {
			name string
			src  string
			want string
		}{
			{
				name: "line_spliced",
				src:  "#define \\\n  SQ(x) ((x) * (x))\n",
				want: "SQ",
			},
			{
				name: "comment_before_hash",
				src:  "/* note */ # /* mid */ define /* m */ ZERO() (0U)\n",
				want: "ZERO",
			},
			{
				name: "crlf_spliced",
				src:  "#define \\\r\n  DBL(v) ((v) + (v))\r\n",
				want: "DBL",
			},
			{
				name: "vertical_tab_and_form_feed",
				src:  "#\fdefine\vVTM(x) ((x))\n",
				want: "VTM",
			},
			{
				name: "trigraph_splice",
				src:  "#define FOO??/\n(x) ((x))\n",
				want: "FOO",
			},
			{
				name: "trigraph_hash",
				src:  "??=define TRI(x) ((x))\n",
				want: "TRI",
			},
			{
				name: "digraph_hash",
				src:  "%:define DIG(x) ((x))\n",
				want: "DIG",
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				err := CheckNoFunctionLikeMacros("x.h", tc.src)
				if !errors.Is(err, ErrFunctionLikeMacro) || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("expected ErrFunctionLikeMacro naming %s, got %v", tc.want, err)
				}
			})
		}
	})

	t.Run("allows_object_like_macro_comments_and_strings", func(t *testing.T) {
		src := strings.Join([]string{
			"/* #define FAKE(x) (x) */",
			"#ifndef OK_H",
			"#define OK_H",
			"#define LIMIT (16U)",
			"#define SEPARATED /* comment */(1U)",
			"static const char msg[] = \"#define IN_STR(x) (x)\";",
			"#endif",
		}, "\n") + "\n"
		if err := CheckNoFunctionLikeMacros("ok.h", src); err != nil {
			t.Fatalf("unexpected macro rejection: %v", err)
		}
	})

	t.Run("hand_edit_refused_without_force_and_allowed_with_force", func(t *testing.T) {
		fixtureDir := filepath.Join("..", "..", "testdata", "gen_container")
		tmp := t.TempDir()
		copyDir(t, fixtureDir, tmp)

		// Hand-edit generated source.
		srcPath := filepath.Join(tmp, "gen_stub.c")
		orig, err := os.ReadFile(srcPath)
		if err != nil {
			t.Fatal(err)
		}
		edited := string(orig) + "/* manual tweak */\n"
		if err := os.WriteFile(srcPath, []byte(edited), 0o644); err != nil {
			t.Fatal(err)
		}

		req := ContainerRequest{
			Kind:        "stub",
			ElemType:    "t_u32",
			Name:        "gen_stub",
			ResidentCap: 4,
			Codec:       "none",
			OutDir:      tmp,
		}
		if _, err := GenerateContainer(DefaultRegistry, req, tmp); !errors.Is(err, ErrHandEdited) {
			t.Fatalf("expected ErrHandEdited without --force, got %v", err)
		}

		// With --force, overwrite succeeds and updates manifest + lock hashes.
		req.ResidentCap = 8
		req.Force = true
		res, err := GenerateContainer(DefaultRegistry, req, tmp)
		if err != nil {
			t.Fatalf("GenerateContainer with --force failed: %v", err)
		}
		if !res.ManifestUpdated || !res.LockUpdated {
			t.Fatalf("expected manifest and lock updated, got %+v", res)
		}
		m, err := contract.LoadManifest(tmp)
		if err != nil {
			t.Fatalf("LoadManifest after --force: %v", err)
		}
		if err := contract.VerifyLock(tmp, m); err != nil {
			t.Fatalf("VerifyLock after --force: %v", err)
		}
		checkRes, err := CheckSlice(DefaultRegistry, tmp)
		if err != nil || !checkRes.Pass() {
			t.Fatalf("CheckSlice after --force failed: res=%+v err=%v", checkRes, err)
		}
	})

	t.Run("rejects_unknown_kind_and_bad_args", func(t *testing.T) {
		outDir := t.TempDir()
		if _, err := GenerateContainer(DefaultRegistry, ContainerRequest{
			Kind:        "map",
			ElemType:    "t_u32",
			Name:        "my_vec",
			ResidentCap: 4,
			Codec:       "none",
			OutDir:      outDir,
		}, outDir); !errors.Is(err, ErrUsage) {
			t.Fatalf("expected ErrUsage for unregistered M7 kind map, got %v", err)
		}
		if _, err := ValidateContainerRequest(ContainerRequest{
			Kind:        "stub",
			ElemType:    "t_u32",
			Name:        "bool",
			ResidentCap: 4,
		}); !errors.Is(err, ErrUsage) {
			t.Fatalf("expected ErrUsage for C23 keyword name 'bool', got %v", err)
		}
		if _, err := GenerateContainer(DefaultRegistry, ContainerRequest{
			Kind:        "stub",
			ElemType:    "t_u32",
			Name:        "bad_codec",
			ResidentCap: 4,
			Codec:       "my_enc,my_dec",
			OutDir:      outDir,
		}, outDir); !errors.Is(err, ErrUsage) {
			t.Fatalf("expected ErrUsage for stub with non-none codec, got %v", err)
		}
		if _, err := ValidateContainerRequest(ContainerRequest{
			Kind:        "stub",
			ElemType:    strings.Repeat("a", 65),
			Name:        "ok_name",
			ResidentCap: 4,
		}); !errors.Is(err, ErrUsage) {
			t.Fatalf("expected ErrUsage for >64 char --type, got %v", err)
		}
	})

	t.Run("command_roundtrip_and_banner_line_limit", func(t *testing.T) {
		req := ContainerRequest{
			Kind:        "stub",
			ElemType:    "const t_u8 *",
			Name:        "long_name_twentyfour_chr",
			ResidentCap: 16,
			Codec:       "none",
			OutDir:      "sub/dir",
		}
		cmd := FormatContainerCommand(req, "sub/dir")
		toks, err := SplitCommand(cmd)
		if err != nil {
			t.Fatalf("SplitCommand(%q): %v", cmd, err)
		}
		if len(toks) < 3 || toks[0] != "tartarus" || toks[1] != "gen" || toks[2] != "container" {
			t.Fatalf("unexpected prefix tokens: %v", toks)
		}
		parsed, err := ParseContainerArgs(toks[3:])
		if err != nil {
			t.Fatalf("ParseContainerArgs(%v): %v", toks[3:], err)
		}
		if parsed.ElemType != req.ElemType || parsed.OutDir != "sub/dir" || parsed.ResidentCap != 16 {
			t.Fatalf("round-trip mismatch: got %+v want %+v", parsed, req)
		}

		// Banner lines must stay <= 100 columns even for a long --out token.
		banner := formatCommandBanner("tartarus gen container --out " + strings.Repeat("segment", 20))
		for i, ln := range strings.Split(banner, "\n") {
			if len(ln) > 100 {
				t.Fatalf("banner line %d exceeds 100 cols (%d): %q", i+1, len(ln), ln)
			}
		}
	})

	t.Run("slice_relative_out_subdir_and_no_manifest_or_lock", func(t *testing.T) {
		// Standalone directory without tartarus.json still generates cleanly.
		standalone := t.TempDir()
		res, err := GenerateContainer(DefaultRegistry, ContainerRequest{
			Kind:        "stub",
			ElemType:    "t_u32",
			Name:        "solo",
			ResidentCap: 2,
			Codec:       "none",
			OutDir:      standalone,
		}, standalone)
		if err != nil {
			t.Fatalf("standalone GenerateContainer: %v", err)
		}
		if res.ManifestUpdated || res.LockUpdated {
			t.Fatalf("expected no manifest/lock updates standalone, got %+v", res)
		}

		// Slice with --out relative to sliceDir (subdir), no lockfile yet.
		sliceDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(sliceDir, "test_sub.c"), []byte("/* @tartarus-file version="+version.Number+" schema=2 env=hosted mem=no_alloc compliance=portable */\n#include \"sub/sub_box.h\"\nint main(void) { return 0; }\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		manifest := `{
  "schema_version": 2,
  "name": "sub_slice",
  "mode": "brownfield",
  "triage": "tartarus_core",
  "purpose": "Subdir gen test",
  "env": "hosted",
  "concurrency": "pure",
  "memory": "no_alloc",
  "compliance": "portable",
  "header": "sub/sub_box.h",
  "sources": [],
  "tests": ["test_sub.c"],
  "unverified_boundary": "none"
}`
		if err := os.WriteFile(filepath.Join(sliceDir, contract.ManifestFilename), []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
		subRes, err := GenerateContainer(DefaultRegistry, ContainerRequest{
			Kind:        "stub",
			ElemType:    "t_u32",
			Name:        "sub_box",
			ResidentCap: 3,
			Codec:       "none",
			OutDir:      "sub",
		}, sliceDir)
		if err != nil {
			t.Fatalf("subdir GenerateContainer: %v", err)
		}
		if !subRes.ManifestUpdated || subRes.LockUpdated {
			t.Fatalf("expected manifest updated and lock not updated, got %+v", subRes)
		}
		chk, err := CheckSlice(DefaultRegistry, sliceDir)
		if err != nil || !chk.Pass() {
			t.Fatalf("CheckSlice on subdir slice failed: res=%+v err=%v", chk, err)
		}
	})

	t.Run("refuses_bannerless_overwrite_and_drifted_tests_and_symlinks", func(t *testing.T) {
		// Banner-less existing file refused without --force, overwritten with --force.
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "hand.c"), []byte("int hand_written(void) { return 0; }\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		req := ContainerRequest{
			Kind:        "stub",
			ElemType:    "t_u32",
			Name:        "hand",
			ResidentCap: 2,
			Codec:       "none",
			OutDir:      dir,
		}
		if _, err := GenerateContainer(DefaultRegistry, req, dir); !errors.Is(err, ErrHandEdited) {
			t.Fatalf("expected ErrHandEdited for bannerless file, got %v", err)
		}
		req.Force = true
		if _, err := GenerateContainer(DefaultRegistry, req, dir); err != nil {
			t.Fatalf("expected --force to overwrite bannerless file, got %v", err)
		}

		// Drifted locked test must refuse lock re-seal even with --force.
		fixtureDir := filepath.Join("..", "..", "testdata", "gen_container")
		tmp := t.TempDir()
		copyDir(t, fixtureDir, tmp)
		if err := os.WriteFile(filepath.Join(tmp, "test_gen_stub.c"), []byte("/* drifted */\nint main(void) { return 0; }\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := GenerateContainer(DefaultRegistry, ContainerRequest{
			Kind:        "stub",
			ElemType:    "t_u32",
			Name:        "gen_stub",
			ResidentCap: 8,
			Codec:       "none",
			OutDir:      tmp,
			Force:       true,
		}, tmp); err == nil || !strings.Contains(err.Error(), "locked tests drifted") {
			t.Fatalf("expected locked tests drifted error, got %v", err)
		}

		// Symlinked subdirectory must be rejected.
		symSlice := t.TempDir()
		outside := t.TempDir()
		if err := os.Symlink(outside, filepath.Join(symSlice, "escape")); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		if _, err := GenerateContainer(DefaultRegistry, ContainerRequest{
			Kind:        "stub",
			ElemType:    "t_u32",
			Name:        "sym_box",
			ResidentCap: 2,
			Codec:       "none",
			OutDir:      "escape",
		}, symSlice); err == nil || !strings.Contains(err.Error(), "symlink") {
			t.Fatalf("expected symlink rejection, got %v", err)
		}
	})

	t.Run("rejects_v1_and_quarantine_and_bad_template_paths", func(t *testing.T) {
		v1Dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(v1Dir, contract.ManifestFilename), []byte(`{"schema_version":1,"name":"v1","mode":"brownfield","triage":"tartarus_core"}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := GenerateContainer(DefaultRegistry, ContainerRequest{
			Kind: "stub", ElemType: "t_u32", Name: "x", ResidentCap: 2, OutDir: v1Dir,
		}, v1Dir); err == nil || !strings.Contains(err.Error(), "schema_version 2") {
			t.Fatalf("expected schema_version 2 error, got %v", err)
		}

		qDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(qDir, contract.ManifestFilename), []byte(`{"schema_version":2,"name":"q","mode":"brownfield","triage":"foreign_quarantine"}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := GenerateContainer(DefaultRegistry, ContainerRequest{
			Kind: "stub", ElemType: "t_u32", Name: "x", ResidentCap: 2, OutDir: qDir,
		}, qDir); err == nil || !strings.Contains(err.Error(), "foreign_quarantine") {
			t.Fatalf("expected foreign_quarantine rejection, got %v", err)
		}

		reg := NewRegistry()
		if err := reg.Register("badpath", TemplateFunc(func(req ContainerRequest) ([]OutputFile, error) {
			return []OutputFile{{RelPath: "../outside.h", Body: "int x;\n"}}, nil
		})); err != nil {
			t.Fatal(err)
		}
		if _, _, err := RenderFiles(reg, ContainerRequest{Kind: "badpath", ElemType: "t_u32", Name: "x", ResidentCap: 2}, "."); err == nil {
			t.Fatalf("expected invalid relative path error")
		}
	})

	t.Run("first_diff_line_edge_cases", func(t *testing.T) {
		if line, _, _ := firstDiffLine([]byte("a\nb\n"), []byte("a\nb")); line != 3 {
			t.Fatalf("trailing newline diff line = %d, want 3", line)
		}
		if line, _, _ := firstDiffLine([]byte("a\r\nb\n"), []byte("a\nb\n")); line != 1 {
			t.Fatalf("CRLF diff line = %d, want 1", line)
		}
		if line, _, _ := firstDiffLine([]byte(""), []byte("first\n")); line != 1 {
			t.Fatalf("empty file diff line = %d, want 1", line)
		}
	})
}

func TestPagingLaneNumbers(t *testing.T) {
	rows := strings.Split(PagingTable(), "\n")
	for i, l := range lanes.All() {
		body, err := LaneTypesBody(l)
		if err != nil || !strings.Contains(body, fmt.Sprintf("T_PAGING_LANE = %d }", i+1)) {
			t.Fatalf("%s index: %v", l.Name, err)
		}
		if l.Paging.Frames < 1 || l.Paging.PageBytes < 12*poolPerPage || l.Paging.PageBytes < 4*vecPerPage {
			t.Fatalf("undersized cache on %s", l.Name)
		}
		if !strings.Contains(rows[i+8], "/* "+l.Name+" */") {
			t.Fatalf("paging row %d: %s", i+1, rows[i+8])
		}
		threadBody, terr := LaneThreadBody(l)
		if terr != nil {
			t.Fatalf("%s thread body: %v", l.Name, terr)
		}
		wantStack := 16384
		if l.OSBackend == lanes.OSPosix {
			wantStack = l.ThreadMinStack
			bad := l
			bad.ThreadMinStack = 0
			if _, berr := LaneThreadBody(bad); !errors.Is(berr, ErrUsage) {
				t.Fatalf("%s missing thread_min_stack: got %v, want ErrUsage", l.Name, berr)
			}
		}
		if !strings.Contains(threadBody, fmt.Sprintf("T_LANE_THREAD_MIN_STACK = %d }", wantStack)) {
			t.Fatalf("%s missing T_LANE_THREAD_MIN_STACK = %d", l.Name, wantStack)
		}
		sysBody, serr := LaneSysBody(l)
		if serr != nil {
			t.Fatalf("%s sys body: %v", l.Name, serr)
		}
		if strings.Contains(sysBody, "T_LANE_THREAD_MIN_STACK") {
			t.Fatalf("%s tartarus_sys.h should not declare T_LANE_THREAD_MIN_STACK", l.Name)
		}
	}
}
