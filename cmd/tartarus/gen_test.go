package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func copyFixtureDir(t *testing.T, src, dst string) {
	t.Helper()
	entries, err := os.ReadDir(src)
	if err != nil {
		t.Fatalf("read %s: %v", src, err)
	}
	for _, e := range entries {
		sp := filepath.Join(src, e.Name())
		dp := filepath.Join(dst, e.Name())
		if e.IsDir() {
			if err := os.MkdirAll(dp, 0o755); err != nil {
				t.Fatal(err)
			}
			copyFixtureDir(t, sp, dp)
			continue
		}
		b, err := os.ReadFile(sp)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dp, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCmdGenCLI(t *testing.T) {
	fixture := filepath.Join("..", "..", "testdata", "gen_container")

	t.Run("gen_check_pass_human", func(t *testing.T) {
		out, errOut, rc := captureStreams(t, func() int {
			return runCLI([]string{"gen", "check", fixture})
		})
		if rc != 0 {
			t.Fatalf("gen check rc=%d want 0 (stdout=%q stderr=%q)", rc, out, errOut)
		}
		if !strings.Contains(out, "gen check OK") {
			t.Fatalf("expected 'gen check OK' in stdout, got %q", out)
		}
	})

	t.Run("gen_check_pass_json", func(t *testing.T) {
		out, errOut, rc := captureStreams(t, func() int {
			return runCLI([]string{"gen", "check", fixture, "--json"})
		})
		if rc != 0 {
			t.Fatalf("gen check --json rc=%d want 0 (stdout=%q stderr=%q)", rc, out, errOut)
		}
		var payload struct {
			Status         string `json:"status"`
			CheckedEntries int    `json:"checked_entries"`
			CheckedFiles   int    `json:"checked_files"`
		}
		if err := json.Unmarshal([]byte(out), &payload); err != nil {
			t.Fatalf("invalid JSON %q: %v", out, err)
		}
		if payload.Status != "pass" || payload.CheckedEntries != 1 || payload.CheckedFiles != 2 {
			t.Fatalf("unexpected JSON payload: %+v", payload)
		}
	})

	t.Run("gen_check_hand_edit_exits_1_with_file_and_line", func(t *testing.T) {
		tmp := t.TempDir()
		copyFixtureDir(t, fixture, tmp)
		target := filepath.Join(tmp, "gen_stub.c")
		raw, err := os.ReadFile(target)
		if err != nil {
			t.Fatal(err)
		}
		edited := strings.Replace(string(raw), "box->count = (t_u32)0U;", "box->count = (t_u32)1U;", 1)
		if err := os.WriteFile(target, []byte(edited), 0o644); err != nil {
			t.Fatal(err)
		}

		out, errOut, rc := captureStreams(t, func() int {
			return runCLI([]string{"gen", "check", tmp})
		})
		if rc != 1 {
			t.Fatalf("gen check hand-edited rc=%d want 1 (stdout=%q stderr=%q)", rc, out, errOut)
		}
		if !strings.Contains(out, "gen check FAIL: gen_stub.c:") {
			t.Fatalf("expected file:line failure on stdout, got stdout=%q stderr=%q", out, errOut)
		}

		jOut, jErr, jRC := captureStreams(t, func() int {
			return runCLI([]string{"gen", "check", tmp, "--json"})
		})
		if jRC != 1 {
			t.Fatalf("gen check --json hand-edited rc=%d want 1 (stdout=%q stderr=%q)", jRC, jOut, jErr)
		}
		var payload struct {
			Status string `json:"status"`
			Diffs  []struct {
				File string `json:"file"`
				Line int    `json:"line"`
			} `json:"diffs"`
		}
		if err := json.Unmarshal([]byte(jOut), &payload); err != nil {
			t.Fatalf("invalid fail JSON %q: %v", jOut, err)
		}
		if payload.Status != "fail" || len(payload.Diffs) != 1 || payload.Diffs[0].File != "gen_stub.c" || payload.Diffs[0].Line < 1 {
			t.Fatalf("unexpected fail JSON payload: %+v", payload)
		}
	})

	t.Run("gen_container_hand_edit_refused_and_preserves_file", func(t *testing.T) {
		tmp := t.TempDir()
		copyFixtureDir(t, fixture, tmp)
		target := filepath.Join(tmp, "gen_stub.c")
		raw, err := os.ReadFile(target)
		if err != nil {
			t.Fatal(err)
		}
		edited := string(raw) + "/* custom edit */\n"
		if err := os.WriteFile(target, []byte(edited), 0o644); err != nil {
			t.Fatal(err)
		}

		out, errOut, rc := captureStreams(t, func() int {
			return runCLI([]string{"gen", "container", "--kind", "stub", "--type", "t_u32", "--name", "gen_stub", "--resident-cap", "4", "--codec", "none", "--out", tmp})
		})
		if rc != 1 {
			t.Fatalf("hand-edit refusal rc=%d want 1 (stdout=%q stderr=%q)", rc, out, errOut)
		}
		after, err := os.ReadFile(target)
		if err != nil {
			t.Fatal(err)
		}
		if string(after) != edited {
			t.Fatalf("refused overwrite modified target file")
		}

		jOut, jErr, jRC := captureStreams(t, func() int {
			return runCLI([]string{"gen", "container", "--kind", "stub", "--type", "t_u32", "--name", "gen_stub", "--resident-cap", "4", "--codec", "none", "--out", tmp, "--json"})
		})
		if jRC != 1 {
			t.Fatalf("hand-edit refusal --json rc=%d want 1 (stdout=%q stderr=%q)", jRC, jOut, jErr)
		}
		var payload struct {
			Status string `json:"status"`
			Error  string `json:"error"`
		}
		if err := json.Unmarshal([]byte(jOut), &payload); err != nil {
			t.Fatalf("invalid error JSON %q: %v", jOut, err)
		}
		if payload.Status != "fail" || !strings.Contains(payload.Error, "hand-edited") {
			t.Fatalf("unexpected JSON error payload: %+v", payload)
		}
	})

	t.Run("handle_option", func(t *testing.T) {
		args := func(kind, handle, out string) []string {
			return []string{"gen", "container", "--kind", kind, "--type", "t_u32", "--name", "h", "--resident-cap", "2", "--codec", "none", "--handle", handle, "--out", out}
		}
		for _, tc := range [][2]string{{"pool", "narrow"}, {"vec", "wide"}} {
			tmp := t.TempDir()
			out, errOut, rc := captureStreams(t, func() int { return runCLI(args(tc[0], tc[1], tmp)) })
			if rc != 2 || !strings.Contains(errOut, "--handle") {
				t.Errorf("%s --handle %s: rc=%d want 2 with a message about --handle (stdout=%q stderr=%q)", tc[0], tc[1], rc, out, errOut)
			}
			if left, err := os.ReadDir(tmp); err != nil || len(left) != 0 {
				t.Errorf("%s --handle %s wrote %v (%v)", tc[0], tc[1], left, err)
			}
		}
		for _, kind := range []string{"pool", "list"} {
			tmp := t.TempDir()
			if out, errOut, rc := captureStreams(t, func() int { return runCLI(args(kind, "wide", tmp)) }); rc != 0 {
				t.Fatalf("%s --handle wide: rc=%d (stdout=%q stderr=%q)", kind, rc, out, errOut)
			}
			raw, err := os.ReadFile(filepath.Join(tmp, "h.h"))
			if err != nil || !strings.Contains(string(raw), "h_handle_t") {
				t.Errorf("%s --handle wide: no h_handle_t in h.h (%v)", kind, err)
			}
		}
	})

	t.Run("gen_check_missing_manifest_exits_1", func(t *testing.T) {
		empty := t.TempDir()
		_, _, rc := captureStreams(t, func() int {
			return runCLI([]string{"gen", "check", empty})
		})
		if rc != 1 {
			t.Fatalf("missing manifest rc=%d want 1", rc)
		}
		jOut, _, jRC := captureStreams(t, func() int {
			return runCLI([]string{"gen", "check", empty, "--json"})
		})
		if jRC != 1 {
			t.Fatalf("missing manifest --json rc=%d want 1", jRC)
		}
		var payload struct {
			Status string `json:"status"`
			Error  string `json:"error"`
		}
		if err := json.Unmarshal([]byte(jOut), &payload); err != nil || payload.Status != "fail" || payload.Error == "" {
			t.Fatalf("unexpected missing manifest JSON %q err=%v", jOut, err)
		}
	})

	t.Run("usage_errors_exit_2_with_empty_stdout", func(t *testing.T) {
		cases := [][]string{
			{"gen"},
			{"gen", "bogus"},
			{"gen", "check"},
			{"gen", "check", "a", "b"},
			{"gen", "check", fixture, "--out", "x"},
			{"gen", "container"},
			{"gen", "container", "--kind", "stub", "--type", "t_u32", "--name", "ok"},
		}
		for _, argv := range cases {
			out, errOut, rc := captureStreams(t, func() int {
				return runCLI(argv)
			})
			if rc != 2 {
				t.Fatalf("runCLI(%v) rc=%d want 2 (stdout=%q stderr=%q)", argv, rc, out, errOut)
			}
			if out != "" {
				t.Fatalf("runCLI(%v) wrote unexpected stdout %q", argv, out)
			}
			if errOut == "" {
				t.Fatalf("runCLI(%v) wrote empty stderr", argv)
			}
		}
	})
}
