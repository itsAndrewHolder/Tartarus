package main

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
)

func TestSplitPositionalAndFlags(t *testing.T) {
	valueFlags := map[string]bool{
		"phase": true,
		"image": true,
	}

	pos1, flg1 := splitPositionalAndFlags([]string{"./my_slice", "--phase", "contract", "--json"}, valueFlags)
	if !reflect.DeepEqual(pos1, []string{"./my_slice"}) || !reflect.DeepEqual(flg1, []string{"--phase", "contract", "--json"}) {
		t.Fatalf("after positional mismatch: pos=%v flags=%v", pos1, flg1)
	}

	pos2, flg2 := splitPositionalAndFlags([]string{"--phase", "contract", "--json", "--image=custom:v1", "./my_slice"}, valueFlags)
	if !reflect.DeepEqual(pos2, []string{"./my_slice"}) || !reflect.DeepEqual(flg2, []string{"--phase", "contract", "--json", "--image=custom:v1"}) {
		t.Fatalf("before positional mismatch: pos=%v flags=%v", pos2, flg2)
	}

	pos3, flg3 := splitPositionalAndFlags([]string{"init", "./dir"}, map[string]bool{"image": true})
	if !reflect.DeepEqual(pos3, []string{"init", "./dir"}) || len(flg3) != 0 {
		t.Fatalf("ratchet-style args mismatch: pos=%v flags=%v", pos3, flg3)
	}
}

func TestSanitizeCIdent(t *testing.T) {
	got, err := sanitizeCIdent("my-ring_buf2")
	if err != nil || got != "my_ring_buf2" {
		t.Fatalf("expected my_ring_buf2, got %q (err=%v)", got, err)
	}
	if _, err := sanitizeCIdent("1bad"); err == nil {
		t.Fatalf("expected digit-leading name to fail")
	}
	if _, err := sanitizeCIdent("bad/name"); err == nil {
		t.Fatalf("expected slash name to fail")
	}
	if _, err := sanitizeCIdent("   "); err == nil {
		t.Fatalf("expected empty name to fail")
	}
}

func TestCmdInitFlagsBeforePathAndValidation(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "my-slice")
	rc := cmdInit([]string{"--env", "hosted", "--name", "my-slice", dir})
	if rc != 0 {
		t.Fatalf("expected cmdInit exit 0, got %d", rc)
	}

	m, err := contract.LoadManifest(dir)
	if err != nil {
		t.Fatalf("load generated manifest: %v", err)
	}
	if m.Name != "my_slice" || m.Header != "my_slice.h" || m.Env != "hosted" || m.TartarusVersion == "" {
		t.Fatalf("unexpected generated manifest: %+v", m)
	}
	for _, fn := range []string{"my_slice.h", "my_slice.c", "test_my_slice.c"} {
		b, rerr := os.ReadFile(filepath.Join(dir, fn))
		if rerr != nil {
			t.Fatal(rerr)
		}
		if !strings.HasPrefix(string(b), "/* @tartarus-file ") {
			t.Fatalf("expected provenance stamp in %s, got:\n%s", fn, string(b))
		}
	}
	testData, err := os.ReadFile(filepath.Join(dir, "test_my_slice.c"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(testData), "t_emit_u32(\"ready\"") {
		t.Fatalf("expected t_emit_u32 trace in generated test file:\n%s", string(testData))
	}

	if got := cmdCheck([]string{"--phase", "contract", "--fast", dir}); got != 2 {
		t.Fatalf("expected exit 2 when combining --fast with --phase contract, got %d", got)
	}

	// Invalid enum flags MUST fail with exit 2 without creating slice files.
	badDir := filepath.Join(t.TempDir(), "bad")
	if got := cmdInit([]string{badDir, "--env", "baremetal"}); got != 2 {
		t.Fatalf("expected exit 2 for invalid --env, got %d", got)
	}
	if _, serr := os.Stat(filepath.Join(badDir, contract.ManifestFilename)); serr == nil {
		t.Fatalf("invalid cmdInit should not write manifest")
	}
}

func TestRunCLIHelpAndVersion(t *testing.T) {
	for _, args := range [][]string{
		{"--help"},
		{"-h"},
		{"help"},
		{"help", "check"},
		{"help", "export"},
		{"help", "migrate"},
		{"help", "gen"},
		{"gen", "--help"},
		{"gen", "help"},
		{"guide"},
		{"guide", "--json"},
		{"explain", "--list"},
		{"explain", "T-L5-CBMC-TIMEOUT"},
		{"explain", "T-L4-COVERAGE-LINE"},
		{"--version"},
		{"-v"},
		{"version"},
	} {
		if rc := runCLI(args); rc != 0 {
			t.Fatalf("runCLI(%v) returned %d, want 0", args, rc)
		}
	}
	if rc := runCLI([]string{"explain", "T-UNKNOWN-999"}); rc == 0 {
		t.Fatalf("expected non-zero exit for unknown rule ID")
	}
}

func TestMajorMinor(t *testing.T) {
	for in, want := range map[string]string{"0.3": "0.3", "v0.4.0": "0.4", "v1.7.2-rc1": "1.7", "0.4.0.1": "0.4", "dev": "", "": "", "1.x.0": ""} {
		got, ok := majorMinor(in)
		if got != want || ok != (want != "") {
			t.Errorf("majorMinor(%q) = %q,%v; want %q", in, got, ok, want)
		}
	}
}

func captureStdout(t *testing.T, fn func() int) (string, int) {
	t.Helper()
	orig := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe: %v", err)
	}
	os.Stdout = w
	rc := fn()
	_ = w.Close()
	os.Stdout = orig
	out, err := io.ReadAll(r)
	_ = r.Close()
	if err != nil {
		t.Fatalf("read captured stdout: %v", err)
	}
	return string(out), rc
}

func TestCmdTriageCompdb(t *testing.T) {
	tokCompdb := filepath.Join("..", "..", "testdata", "compdb_tok", "compile_commands.json")
	out, rc := captureStdout(t, func() int {
		return cmdTriage([]string{"--compdb", tokCompdb, "--json"})
	})
	if rc != 0 {
		t.Fatalf("expected exit 0 for valid tokCompdb compdb, got %d", rc)
	}
	var parsed struct {
		Status         string `json:"status"`
		ProposedSlices []struct {
			Dialect string `json:"dialect"`
		} `json:"proposed_slices"`
	}
	if err := json.Unmarshal([]byte(out), &parsed); err != nil {
		t.Fatalf("invalid JSON from triage --compdb: %v\n%s", err, out)
	}
	if parsed.Status != "pass" || len(parsed.ProposedSlices) < 2 {
		t.Fatalf("unexpected tokCompdb report: %+v", parsed)
	}

	// Human text format on compdb path.
	txtOut, rc := captureStdout(t, func() int {
		return cmdTriage([]string{"--compdb", tokCompdb, "--format", "text"})
	})
	if rc != 0 || !strings.Contains(txtOut, "Proposed slices") {
		t.Fatalf("expected text proposed slices, got rc=%d out=%s", rc, txtOut)
	}

	// Dialect mismatch -> exit 1 + SARIF valid JSON with results.
	c23 := filepath.Join("..", "..", "testdata", "compdb_c23_mixed", "compile_commands.json")
	sarifOut, rc := captureStdout(t, func() int {
		return cmdTriage([]string{"--compdb", c23, "--format", "sarif", "--max-diagnostics", "1"})
	})
	if rc != 1 {
		t.Fatalf("expected exit 1 for dialect mismatch compdb, got %d", rc)
	}
	if !json.Valid([]byte(sarifOut)) || !strings.Contains(sarifOut, "T-L0-COMPDB-DIALECT") {
		t.Fatalf("expected valid SARIF containing T-L0-COMPDB-DIALECT, got:\n%s", sarifOut)
	}

	// Format conflict (--json + --format sarif) -> exit 2.
	if _, rc := captureStdout(t, func() int {
		return cmdTriage([]string{"--compdb", tokCompdb, "--json", "--format", "sarif"})
	}); rc != 2 {
		t.Fatalf("expected exit 2 for --json + --format sarif conflict, got %d", rc)
	}

	// Empty compdb -> exit 2.
	bad := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(bad, []byte("[]"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, rc := captureStdout(t, func() int {
		return cmdTriage([]string{"--compdb", bad, "--json"})
	}); rc != 2 {
		t.Fatalf("expected exit 2 for empty compdb, got %d", rc)
	}

	// Nonexistent compdb -> exit 2.
	if _, rc := captureStdout(t, func() int {
		return cmdTriage([]string{"--compdb", filepath.Join(t.TempDir(), "nope.json"), "--json"})
	}); rc != 2 {
		t.Fatalf("expected exit 2 for nonexistent compdb, got %d", rc)
	}

	// Bad root dir or extra positional -> exit 2.
	if rc := cmdTriage([]string{"--compdb", tokCompdb, filepath.Join(t.TempDir(), "missing_dir")}); rc != 2 {
		t.Fatalf("expected exit 2 for nonexistent root dir, got %d", rc)
	}
	if rc := cmdTriage([]string{"--compdb", tokCompdb, ".", "."}); rc != 2 {
		t.Fatalf("expected exit 2 for extra positional arg, got %d", rc)
	}

	// --write without --compdb -> exit 2.
	if rc := cmdTriage([]string{"--write", filepath.Dir(tokCompdb)}); rc != 2 {
		t.Fatalf("expected exit 2 for --write without --compdb, got %d", rc)
	}

	// --write happy path in tempdir.
	wdir := t.TempDir()
	if err := os.WriteFile(filepath.Join(wdir, "a.c"), []byte("int a(void){return 0;}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wdir, "compile_commands.json"), []byte(`[{"directory":".","file":"a.c","command":"cc -std=c99 -c a.c"}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	wOut, rc := captureStdout(t, func() int {
		return cmdTriage([]string{"--compdb", filepath.Join(wdir, "compile_commands.json"), "--write", "--json"})
	})
	if rc != 0 || !strings.Contains(wOut, `"written_drafts"`) {
		t.Fatalf("expected --write exit 0 with written_drafts, got rc=%d out=%s", rc, wOut)
	}
	if _, err := os.Stat(filepath.Join(wdir, "tartarus.json")); err != nil {
		t.Fatalf("expected tartarus.json draft written: %v", err)
	}
}

func TestCmdBuildArgs(t *testing.T) {
	// Missing positional -> exit 2.
	if rc := cmdBuild([]string{"--target", "native"}); rc != 2 {
		t.Fatalf("expected exit 2 for missing slice dir, got %d", rc)
	}
	// Extra positional -> exit 2.
	if rc := cmdBuild([]string{"examples/ringbuf", "extra"}); rc != 2 {
		t.Fatalf("expected exit 2 for extra positional arg, got %d", rc)
	}
	// Invalid --target -> exit 2.
	if rc := cmdBuild([]string{"examples/ringbuf", "--target", "wasm"}); rc != 2 {
		t.Fatalf("expected exit 2 for invalid --target, got %d", rc)
	}
	// Invalid --format -> exit 2.
	if rc := cmdBuild([]string{"examples/ringbuf", "--format", "sarif"}); rc != 2 {
		t.Fatalf("expected exit 2 for invalid --format, got %d", rc)
	}
	// Conflicting --json and --format text -> exit 2.
	if rc := cmdBuild([]string{"examples/ringbuf", "--json", "--format", "text"}); rc != 2 {
		t.Fatalf("expected exit 2 for --json + --format text, got %d", rc)
	}
	// --help -> exit 0.
	if _, rc := captureStdout(t, func() int { return cmdBuild([]string{"--help"}) }); rc != 0 {
		t.Fatalf("expected exit 0 for --help, got %d", rc)
	}
	// Tier 1 c89_lp64 refused on DOS before Docker -> exit 1 with non-portable 64-bit in .summary.
	tier1 := filepath.Join("..", "..", "testdata", "tier1_lp64_ok")
	out, rc := captureStdout(t, func() int {
		return cmdBuild([]string{tier1, "--target", "dos", "--json"})
	})
	if rc != 1 {
		t.Fatalf("expected exit 1 for tier1_lp64_ok on dos, got %d (out=%s)", rc, out)
	}
	if !strings.Contains(out, "non-portable 64-bit") || !strings.Contains(out, `"T-BUILD-UNSUPPORTED-TARGET"`) {
		t.Fatalf("expected non-portable 64-bit summary and T-BUILD-UNSUPPORTED-TARGET in:\n%s", out)
	}
}
