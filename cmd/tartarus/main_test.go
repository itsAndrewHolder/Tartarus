package main

import (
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
