package main

import (
	"encoding/json"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// captureStreams runs fn with both os.Stdout and os.Stderr piped and drained
// concurrently so >64 KiB output cannot deadlock and panics never leak fds.
func captureStreams(t *testing.T, fn func() int) (stdout, stderr string, rc int) {
	t.Helper()
	origOut, origErr := os.Stdout, os.Stderr
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe stdout: %v", err)
	}
	errR, errW, err := os.Pipe()
	if err != nil {
		_ = outR.Close()
		_ = outW.Close()
		t.Fatalf("os.Pipe stderr: %v", err)
	}

	os.Stdout = outW
	os.Stderr = errW
	defer func() {
		os.Stdout = origOut
		os.Stderr = origErr
		_ = outW.Close()
		_ = errW.Close()
		_ = outR.Close()
		_ = errR.Close()
	}()

	type readRes struct {
		data []byte
		err  error
	}
	outCh := make(chan readRes, 1)
	errCh := make(chan readRes, 1)
	go func() {
		b, rerr := io.ReadAll(outR)
		outCh <- readRes{b, rerr}
	}()
	go func() {
		b, rerr := io.ReadAll(errR)
		errCh <- readRes{b, rerr}
	}()

	rc = fn()
	_ = outW.Close()
	_ = errW.Close()
	os.Stdout = origOut
	os.Stderr = origErr

	oRes := <-outCh
	eRes := <-errCh
	if oRes.err != nil {
		t.Fatalf("read captured stdout: %v", oRes.err)
	}
	if eRes.err != nil {
		t.Fatalf("read captured stderr: %v", eRes.err)
	}
	return string(oRes.data), string(eRes.data), rc
}

func TestCmdGuidePersona(t *testing.T) {
	t.Run("default_guide", func(t *testing.T) {
		out, errOut, rc := captureStreams(t, func() int {
			return cmdGuide([]string{})
		})
		if rc != 0 {
			t.Fatalf("rc = %d, want 0 (stderr=%q)", rc, errOut)
		}
		if errOut != "" {
			t.Fatalf("unexpected stderr: %q", errOut)
		}
		if !strings.Contains(out, "Core Workflow") {
			t.Fatalf("default guide output missing general playbook:\n%s", out)
		}
	})

	t.Run("help_flags_and_subcommand", func(t *testing.T) {
		for _, args := range [][]string{{"guide", "--help"}, {"guide", "-h"}, {"help", "guide"}} {
			out, errOut, rc := captureStreams(t, func() int {
				return runCLI(args)
			})
			if rc != 0 {
				t.Fatalf("runCLI(%v) rc = %d, want 0 (stderr=%q)", args, rc, errOut)
			}
			if errOut != "" {
				t.Fatalf("runCLI(%v) unexpected stderr: %q", args, errOut)
			}
			if !strings.Contains(out, "--persona") {
				t.Fatalf("runCLI(%v) usage missing --persona:\n%s", args, out)
			}
		}
	})

	t.Run("persona_list_human_via_runCLI", func(t *testing.T) {
		out, errOut, rc := captureStreams(t, func() int {
			return runCLI([]string{"guide", "--persona", "list"})
		})
		if rc != 0 {
			t.Fatalf("rc = %d, want 0 (stderr=%q)", rc, errOut)
		}
		if errOut != "" {
			t.Fatalf("unexpected stderr: %q", errOut)
		}
		lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
		if len(lines) < 10 {
			t.Fatalf("list printed %d lines, want >= 10:\n%s", len(lines), out)
		}
		wantIDs := diag.PersonaIDs()
		if len(lines) != len(wantIDs) {
			t.Fatalf("list printed %d lines, want %d:\n%s", len(lines), len(wantIDs), out)
		}
		for i, id := range wantIDs {
			fields := strings.Fields(lines[i])
			if len(fields) == 0 || fields[0] != id {
				t.Fatalf("list line %d = %q, want prefix %q", i, lines[i], id)
			}
		}
	})

	t.Run("persona_list_json", func(t *testing.T) {
		out, errOut, rc := captureStreams(t, func() int {
			return cmdGuide([]string{"--persona", "LIST", "--json"})
		})
		if rc != 0 {
			t.Fatalf("rc = %d, want 0 (stderr=%q)", rc, errOut)
		}
		if errOut != "" {
			t.Fatalf("unexpected stderr: %q", errOut)
		}
		var list struct {
			Schema int                 `json:"report_schema"`
			Items  []diag.PersonaGuide `json:"items"`
		}
		if err := json.Unmarshal([]byte(out), &list); err != nil || list.Schema != diag.ReportSchemaVersion {
			t.Fatalf("json.Unmarshal list: %v, report_schema %d\nraw:\n%s", err, list.Schema, out)
		}
		personas := list.Items
		if len(personas) != len(diag.PersonaIDs()) || len(personas) < 10 {
			t.Fatalf("decoded %d personas, want %d (>=10)", len(personas), len(diag.PersonaIDs()))
		}
	})

	t.Run("all_ten_personas_human", func(t *testing.T) {
		for _, id := range diag.PersonaIDs() {
			out, errOut, rc := captureStreams(t, func() int {
				return cmdGuide([]string{"--persona", id})
			})
			if rc != 0 {
				t.Fatalf("persona %q: rc = %d, want 0 (stderr=%q)", id, rc, errOut)
			}
			if errOut != "" {
				t.Fatalf("persona %q: unexpected stderr: %q", id, errOut)
			}
			st, ok := diag.PersonaStatusFor(id)
			if !ok {
				t.Fatalf("PersonaStatusFor(%q) not found", id)
			}
			if !strings.Contains(out, string(st)) {
				t.Fatalf("persona %q output missing status %q:\n%s", id, st, out)
			}
		}
	})

	t.Run("persona_cxx_json_equals_and_whitespace_case", func(t *testing.T) {
		for _, args := range [][]string{
			{"--persona", "cxx", "--json"},
			{"--persona=cxx", "--json"},
			{"--persona", "  CXX  ", "--json"},
		} {
			out, errOut, rc := captureStreams(t, func() int {
				return cmdGuide(args)
			})
			if rc != 0 {
				t.Fatalf("args %v: rc = %d, want 0 (stderr=%q)", args, rc, errOut)
			}
			if errOut != "" {
				t.Fatalf("args %v: unexpected stderr: %q", args, errOut)
			}
			var got diag.PersonaGuide
			if err := json.Unmarshal([]byte(out), &got); err != nil {
				t.Fatalf("args %v: json.Unmarshal: %v\nraw:\n%s", args, err, out)
			}
			if got.ID != "cxx" {
				t.Fatalf("args %v: got ID = %q, want %q", args, got.ID, "cxx")
			}
			if got.Opening != diag.SharedMeetUsersOpening {
				t.Fatalf("args %v: got Opening = %q, want %q", args, got.Opening, diag.SharedMeetUsersOpening)
			}
		}
	})

	t.Run("error_paths_exit_2_with_empty_stdout", func(t *testing.T) {
		cases := []struct {
			name    string
			args    []string
			wantErr string
		}{
			{"unknown_persona", []string{"--persona", "unknown-track"}, "unknown persona"},
			{"unknown_persona_json", []string{"--persona", "nope", "--json"}, "unknown persona"},
			{"empty_persona", []string{"--persona", ""}, "empty --persona value"},
			{"whitespace_persona", []string{"--persona", "   "}, "empty --persona value"},
			{"bare_persona_flag", []string{"--persona"}, "flag needs an argument"},
			{"extra_positional", []string{"extra"}, "unexpected arguments"},
			{"extra_with_flag", []string{"extra", "--persona", "cxx"}, "unexpected arguments"},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				out, errOut, rc := captureStreams(t, func() int {
					return cmdGuide(tc.args)
				})
				if rc != 2 {
					t.Fatalf("rc = %d, want 2 (stdout=%q stderr=%q)", rc, out, errOut)
				}
				if out != "" {
					t.Fatalf("expected empty stdout on error, got %q", out)
				}
				if !strings.Contains(errOut, tc.wantErr) {
					t.Fatalf("stderr = %q, want substring %q", errOut, tc.wantErr)
				}
			})
		}
	})
}
