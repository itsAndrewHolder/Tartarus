package contract

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// execOracleLockManifest is a valid v2 slice declaring an exec_oracle over
// corpus/case1 (CP 4.11).
const execOracleLockManifest = `{
  "schema_version": 2,
  "name": "exec_oracle_demo",
  "mode": "brownfield",
  "triage": "tartarus_core",
  "purpose": "Executable-level oracle corpus lock test",
  "env": "hosted",
  "concurrency": "pure",
  "memory": "no_alloc",
  "compliance": "portable",
  "header": "demo.h",
  "sources": ["demo.c"],
  "tests": ["test_demo.c"],
  "exec_oracle": {
    "reference_cmd": "./ref --flag",
    "candidate_cmd": "./cand",
    "corpus_dir": "corpus",
    "normalize": ["strip_ansi", "sort_lines"]
  },
  "unverified_boundary": "none"
}`

// writeSliceFile writes body to dir/rel, creating parent directories.
func writeSliceFile(t *testing.T, dir, rel, body string) {
	t.Helper()
	full := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// setupExecOracleSlice builds a slice with a header, one source, one test and
// the case directory corpus/case1/{args,stdin,input.txt}.
func setupExecOracleSlice(t *testing.T, manifestJSON string) string {
	t.Helper()
	dir := t.TempDir()
	writeSliceFile(t, dir, "demo.h", "#ifndef D_H\n#define D_H\nint d_run(void);\n#endif\n")
	writeSliceFile(t, dir, "demo.c", "#include \"demo.h\"\nint d_run(void) { return 0; }\n")
	writeSliceFile(t, dir, "test_demo.c", "#include \"demo.h\"\nint main(void) { return d_run(); }\n")
	writeSliceFile(t, dir, "corpus/case1/args", "--verbose\n")
	writeSliceFile(t, dir, "corpus/case1/stdin", "hello\n")
	writeSliceFile(t, dir, "corpus/case1/input.txt", "payload\n")
	writeSliceFile(t, dir, "tartarus.json", manifestJSON)
	return dir
}

func TestExecOracleCorpusLock(t *testing.T) {
	dir := setupExecOracleSlice(t, execOracleLockManifest)
	m, err := LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"corpus/case1/args", "corpus/case1/input.txt", "corpus/case1/stdin"}
	files, err := ExecOracleCorpusFiles(dir, m)
	if err != nil {
		t.Fatalf("ExecOracleCorpusFiles failed: %v", err)
	}
	if len(files) != len(want) {
		t.Fatalf("ExecOracleCorpusFiles() = %v, want %v", files, want)
	}
	for i, w := range want {
		if files[i] != w {
			t.Fatalf("ExecOracleCorpusFiles() = %v, want %v", files, want)
		}
	}

	lf, err := ComputeLock(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range want {
		if lf.ExecOracleCorpusHashes[c] == "" {
			t.Fatalf("lock is missing the exec_oracle corpus hash for %s: %v", c, lf.ExecOracleCorpusHashes)
		}
	}
	if len(lf.ExecOracleCorpusHashes) != len(want) {
		t.Fatalf("lock hashes %d corpus files, want %d: %v", len(lf.ExecOracleCorpusHashes), len(want), lf.ExecOracleCorpusHashes)
	}
	if err := WriteLock(dir, lf); err != nil {
		t.Fatal(err)
	}
	if err := VerifyLock(dir, m); err != nil {
		t.Fatalf("VerifyLock on a clean exec_oracle slice failed: %v", err)
	}

	// Editing a corpus file without re-locking must be caught, naming the file.
	inputPath := filepath.Join(dir, "corpus", "case1", "input.txt")
	origInput, err := os.ReadFile(inputPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(inputPath, append(origInput, []byte("edited\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	err = VerifyLock(dir, m)
	if err == nil || !strings.Contains(err.Error(), "exec_oracle corpus file") || !strings.Contains(err.Error(), "corpus/case1/input.txt") {
		t.Fatalf("expected exec_oracle corpus drift naming corpus/case1/input.txt, got %v", err)
	}
	if err := os.WriteFile(inputPath, origInput, 0o644); err != nil {
		t.Fatal(err)
	}

	// Adding a corpus file after lock must be caught as an addition.
	extraPath := filepath.Join(dir, "corpus", "case1", "extra.txt")
	if err := os.WriteFile(extraPath, []byte("extra\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	err = VerifyLock(dir, m)
	if err == nil || !strings.Contains(err.Error(), "added") || !strings.Contains(err.Error(), "corpus/case1/extra.txt") {
		t.Fatalf("expected added exec_oracle corpus file error, got %v", err)
	}
	if err := os.Remove(extraPath); err != nil {
		t.Fatal(err)
	}

	// Removing a corpus file after lock must be caught as a removal.
	if err := os.Remove(filepath.Join(dir, "corpus", "case1", "stdin")); err != nil {
		t.Fatal(err)
	}
	err = VerifyLock(dir, m)
	if err == nil || !strings.Contains(err.Error(), "removed") || !strings.Contains(err.Error(), "corpus/case1/stdin") {
		t.Fatalf("expected removed exec_oracle corpus file error, got %v", err)
	}

	t.Run("slice_without_exec_oracle_omits_field", func(t *testing.T) {
		plain := `{
  "schema_version": 2,
  "name": "no_exec_oracle",
  "mode": "brownfield",
  "triage": "tartarus_core",
  "purpose": "Slice without an exec_oracle keeps its lock bytes",
  "env": "hosted",
  "concurrency": "pure",
  "memory": "no_alloc",
  "compliance": "portable",
  "header": "demo.h",
  "sources": ["demo.c"],
  "tests": ["test_demo.c"],
  "unverified_boundary": "none"
}`
		plainDir := setupExecOracleSlice(t, plain)
		pm, err := LoadManifest(plainDir)
		if err != nil {
			t.Fatal(err)
		}
		plf, err := ComputeLock(plainDir, pm)
		if err != nil {
			t.Fatal(err)
		}
		if plf.ExecOracleCorpusHashes != nil {
			t.Fatalf("expected no exec_oracle corpus hashes, got %v", plf.ExecOracleCorpusHashes)
		}
		if err := WriteLock(plainDir, plf); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(plainDir, LockFilename))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "exec_oracle_corpus_hashes") {
			t.Fatalf("%s must omit exec_oracle_corpus_hashes without an exec_oracle:\n%s", LockFilename, data)
		}
		// The corpus is not part of the lock recipe: a second lock of the same
		// slice yields the same digest, and drift in an undeclared corpus dir is
		// not a contract change.
		plf2, err := ComputeLock(plainDir, pm)
		if err != nil {
			t.Fatal(err)
		}
		if plf.LockDigest != plf2.LockDigest {
			t.Fatalf("lock digest changed without an exec_oracle: %s != %s", plf.LockDigest, plf2.LockDigest)
		}
		if err := VerifyLock(plainDir, pm); err != nil {
			t.Fatalf("VerifyLock without an exec_oracle failed: %v", err)
		}
	})
}

// execOracleSnippet builds the "exec_oracle" member for a manifest body.
func execOracleSnippet(fields string) string {
	return `  "exec_oracle": {` + fields + `},`
}

func execOracleManifest(schema, mode, triage, eo string) string {
	if triage == "" {
		triage = "tartarus_core"
	}
	return `{
  "schema_version": ` + schema + `,
  "name": "exec_oracle_validation",
  "mode": "` + mode + `",
  "triage": "` + triage + `",
  "purpose": "Executable oracle validation",
  "env": "hosted",
  "concurrency": "pure",
  "memory": "no_alloc",
  "compliance": "portable",
  "header": "demo.h",
  "sources": ["demo.c"],
  "tests": ["test_demo.c"],
` + eo + `
  "unverified_boundary": "none"
}`
}

func TestExecOracleManifestValidation(t *testing.T) {
	goodFields := `"reference_cmd": "./ref --flag", "candidate_cmd": "./cand", "corpus_dir": "corpus", "normalize": ["strip_ansi", "sort_lines", "mask_paths"]`

	t.Run("valid_v2", func(t *testing.T) {
		dir := setupExecOracleSlice(t, execOracleManifest("2", "brownfield", "", execOracleSnippet(goodFields)))
		m, err := LoadManifest(dir)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if m.ExecOracle == nil || m.ExecOracle.CorpusDir != "corpus" || len(m.ExecOracle.Normalize) != 3 {
			t.Fatalf("unexpected exec_oracle: %+v", m.ExecOracle)
		}
	})

	t.Run("v1_rejected", func(t *testing.T) {
		dir := setupExecOracleSlice(t, execOracleManifest("1", "brownfield", "", execOracleSnippet(goodFields)))
		if _, err := LoadManifest(dir); err == nil || !strings.Contains(err.Error(), "schema_version 2") {
			t.Fatalf("expected schema_version 2 error, got %v", err)
		}
	})

	t.Run("adopted_rejected", func(t *testing.T) {
		adopted := `{
  "schema_version": 2,
  "name": "exec_oracle_adopted",
  "mode": "adopted",
  "triage": "adopted",
  "purpose": "Adopted projects have no exec_oracle",
  "unverified_boundary": "none",
` + execOracleSnippet(goodFields) + `
  "adopted": {"compdb": "compile_commands.json", "test_cmd": "make test"}
}`
		dir := setupExecOracleSlice(t, adopted)
		if _, err := LoadManifest(dir); err == nil || !strings.Contains(err.Error(), "exec_oracle") {
			t.Fatalf("expected exec_oracle rejection in adopted mode, got %v", err)
		}
	})

	for _, tc := range []struct {
		name   string
		fields string
		want   string
	}{
		{
			name:   "missing_reference_cmd",
			fields: `"candidate_cmd": "./cand", "corpus_dir": "corpus"`,
			want:   "exec_oracle.reference_cmd is required",
		},
		{
			name:   "missing_candidate_cmd",
			fields: `"reference_cmd": "./ref", "corpus_dir": "corpus"`,
			want:   "exec_oracle.candidate_cmd is required",
		},
		{
			name:   "missing_corpus_dir",
			fields: `"reference_cmd": "./ref", "candidate_cmd": "./cand"`,
			want:   "exec_oracle.corpus_dir is required",
		},
		{
			name:   "empty_corpus_dir",
			fields: `"reference_cmd": "./ref", "candidate_cmd": "./cand", "corpus_dir": "  "`,
			want:   "exec_oracle.corpus_dir is required",
		},
		{
			name:   "newline_in_reference_cmd",
			fields: `"reference_cmd": "./ref\n--flag", "candidate_cmd": "./cand", "corpus_dir": "corpus"`,
			want:   "NUL, CR, or LF",
		},
		{
			name:   "nul_in_candidate_cmd",
			fields: `"reference_cmd": "./ref", "candidate_cmd": "./cand\u0000", "corpus_dir": "corpus"`,
			want:   "NUL, CR, or LF",
		},
		{
			name:   "corpus_dir_traversal",
			fields: `"reference_cmd": "./ref", "candidate_cmd": "./cand", "corpus_dir": "../outside"`,
			want:   "escapes slice directory",
		},
		{
			name:   "unknown_normalizer",
			fields: `"reference_cmd": "./ref", "candidate_cmd": "./cand", "corpus_dir": "corpus", "normalize": ["strip_ansi", "trim_trailing"]`,
			want:   "is not a normalizer",
		},
		{
			name:   "duplicate_normalizer",
			fields: `"reference_cmd": "./ref", "candidate_cmd": "./cand", "corpus_dir": "corpus", "normalize": ["sort_lines", "sort_lines"]`,
			want:   "duplicate normalizer",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := setupExecOracleSlice(t, execOracleManifest("2", "brownfield", "", execOracleSnippet(tc.fields)))
			_, err := LoadManifest(dir)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("expected error containing %q, got %v", tc.want, err)
			}
		})
	}

	t.Run("case_missing_args", func(t *testing.T) {
		dir := setupExecOracleSlice(t, execOracleManifest("2", "brownfield", "", execOracleSnippet(goodFields)))
		if err := os.MkdirAll(filepath.Join(dir, "corpus", "case2"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "corpus", "case2", "stdin"), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadManifest(dir); err == nil || !strings.Contains(err.Error(), "args") {
			t.Fatalf("expected a missing 'args' file error, got %v", err)
		}
	})

	t.Run("corpus_without_cases", func(t *testing.T) {
		dir := setupExecOracleSlice(t, execOracleManifest("2", "brownfield", "", execOracleSnippet(goodFields)))
		if err := os.RemoveAll(filepath.Join(dir, "corpus", "case1")); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadManifest(dir); err == nil || !strings.Contains(err.Error(), "at least one case subdirectory") {
			t.Fatalf("expected an at-least-one-case error, got %v", err)
		}
	})

	t.Run("symlink_in_corpus_rejected", func(t *testing.T) {
		dir := setupExecOracleSlice(t, execOracleManifest("2", "brownfield", "", execOracleSnippet(goodFields)))
		if err := os.WriteFile(filepath.Join(dir, "escape.txt"), []byte("outside the corpus\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		link := filepath.Join(dir, "corpus", "case1", "link.txt")
		if err := os.Symlink(filepath.Join("..", "..", "escape.txt"), link); err != nil {
			t.Skipf("symlinks unsupported here: %v", err)
		}
		if _, err := LoadManifest(dir); err == nil || !strings.Contains(err.Error(), "symlinks are not allowed") {
			t.Fatalf("expected a symlink rejection under corpus_dir, got %v", err)
		}
		if _, err := ExecOracleCorpusFiles(dir, &Manifest{ExecOracle: &ExecOracle{
			ReferenceCmd: "./ref", CandidateCmd: "./cand", CorpusDir: "corpus",
		}}); err == nil {
			t.Fatal("ExecOracleCorpusFiles must reject a symlink under corpus_dir")
		}
	})

	t.Run("symlink_case_dir_rejected", func(t *testing.T) {
		dir := setupExecOracleSlice(t, execOracleManifest("2", "brownfield", "", execOracleSnippet(goodFields)))
		if err := os.MkdirAll(filepath.Join(dir, "elsewhere", "case9"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "elsewhere", "case9", "args"), []byte("\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join("..", "elsewhere", "case9"), filepath.Join(dir, "corpus", "case9")); err != nil {
			t.Skipf("symlinks unsupported here: %v", err)
		}
		if _, err := LoadManifest(dir); err == nil || !strings.Contains(err.Error(), "symlinks are not allowed") {
			t.Fatalf("expected a symlink rejection for a case directory, got %v", err)
		}
	})

	t.Run("corpus_dir_dot_and_symlink_root_rejected", func(t *testing.T) {
		dotFields := `"reference_cmd": "./ref", "candidate_cmd": "./cand", "corpus_dir": "."`
		dir := setupExecOracleSlice(t, execOracleManifest("2", "brownfield", "", execOracleSnippet(dotFields)))
		if _, err := LoadManifest(dir); err == nil || !strings.Contains(err.Error(), "not the slice root") {
			t.Fatalf("expected corpus_dir '.' rejection, got %v", err)
		}

		dir2 := setupExecOracleSlice(t, execOracleManifest("2", "brownfield", "", execOracleSnippet(goodFields)))
		outside := t.TempDir()
		if err := os.MkdirAll(filepath.Join(outside, "case1"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(outside, "case1", "args"), []byte("\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.RemoveAll(filepath.Join(dir2, "corpus")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(outside, filepath.Join(dir2, "corpus")); err != nil {
			t.Skipf("symlinks unsupported here: %v", err)
		}
		if _, err := LoadManifest(dir2); err == nil || !strings.Contains(err.Error(), "symlinks are not allowed") {
			t.Fatalf("expected symlinked corpus_dir rejection, got %v", err)
		}
	})

	t.Run("stray_root_file_and_dotfile_rejected", func(t *testing.T) {
		dir := setupExecOracleSlice(t, execOracleManifest("2", "brownfield", "", execOracleSnippet(goodFields)))
		if err := os.WriteFile(filepath.Join(dir, "corpus", "README.md"), []byte("stray\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadManifest(dir); err == nil || !strings.Contains(err.Error(), "only case directories") {
			t.Fatalf("expected stray root file rejection, got %v", err)
		}
		if err := os.Remove(filepath.Join(dir, "corpus", "README.md")); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "corpus", "case1", ".hidden"), []byte("x\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadManifest(dir); err == nil || !strings.Contains(err.Error(), "dot-prefixed") {
			t.Fatalf("expected dot-prefixed file rejection, got %v", err)
		}
	})

	t.Run("removing_exec_oracle_after_lock_fails_with_clear_drift", func(t *testing.T) {
		dir := setupExecOracleSlice(t, execOracleManifest("2", "brownfield", "", execOracleSnippet(goodFields)))
		m, err := LoadManifest(dir)
		if err != nil {
			t.Fatalf("LoadManifest: %v", err)
		}
		lf, err := ComputeLock(dir, m)
		if err != nil {
			t.Fatalf("ComputeLock: %v", err)
		}
		if err := WriteLock(dir, lf); err != nil {
			t.Fatalf("WriteLock: %v", err)
		}
		// Remove exec_oracle from manifest without re-locking.
		if err := os.WriteFile(filepath.Join(dir, ManifestFilename), []byte(execOracleManifest("2", "brownfield", "", "")), 0o644); err != nil {
			t.Fatal(err)
		}
		mNoEO, err := LoadManifest(dir)
		if err != nil {
			t.Fatalf("LoadManifest without exec_oracle: %v", err)
		}
		if err := VerifyLock(dir, mNoEO); err == nil || !strings.Contains(err.Error(), "locked exec_oracle removed") {
			t.Fatalf("expected 'locked exec_oracle removed' drift error, got %v", err)
		}
	})
}
