package contract

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

func setupGeneratedSlice(t *testing.T, manifestJSON string) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"parser.h":      "#ifndef P_H\n#define P_H\nint p_run(void);\n#endif\n",
		"parser.y":      "%token NUM\n%%\nexpr: NUM;\n%%\n",
		"parser.c":      "#include \"parser.h\"\nint p_run(void) { return 0; }\n",
		"test_parser.c": "#include \"parser.h\"\nint main(void) { return p_run(); }\n",
		"tartarus.json": manifestJSON,
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestGeneratedSchemaV2Validation(t *testing.T) {
	base := func(schema int, triage, extra, genEntry string) string {
		return `{
  "schema_version": ` + itoa(schema) + `,
  "name": "gen_demo",
  "mode": "brownfield",
  "triage": "` + triage + `",
  "purpose": "Generated source test slice",
  "env": "hosted",
  "concurrency": "pure",
  "memory": "no_alloc",` + extra + `
  "header": "parser.h",
  "sources": [],
  "generated": [` + genEntry + `],
  "tests": ["test_parser.c"],
  "unverified_boundary": "none"
}`
	}
	goodGen := `{"tool":"bison","version":"2:3.8.2+dfsg-1+b2","inputs":["parser.y"],"outputs":["parser.c"],"command":"bison --no-lines -o parser.c parser.y"}`

	t.Run("v2_valid_portable", func(t *testing.T) {
		dir := setupGeneratedSlice(t, base(2, "tartarus_core", ` "compliance": "portable",`, goodGen))
		m, err := LoadManifest(dir)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(m.Generated) != 1 || m.Generated[0].Tool != "bison" {
			t.Fatalf("unexpected generated: %+v", m.Generated)
		}
		all := m.AllSources()
		if len(all) != 1 || all[0] != "parser.c" {
			t.Fatalf("AllSources() = %v, want [parser.c]", all)
		}
		g, ok := m.GeneratedForFile(dir, "/workspace/src/parser.c")
		if !ok || g.Tool != "bison" || len(g.Inputs) != 1 || g.Inputs[0] != "parser.y" {
			t.Fatalf("GeneratedForFile failed: ok=%v g=%+v", ok, g)
		}
	})

	t.Run("v1_rejected", func(t *testing.T) {
		dir := setupGeneratedSlice(t, base(1, "tartarus_core", "", goodGen))
		if _, err := LoadManifest(dir); err == nil || !strings.Contains(err.Error(), "schema_version 2") {
			t.Fatalf("expected schema_version 2 error, got %v", err)
		}
	})

	t.Run("per_file_quarantine_rejected", func(t *testing.T) {
		badGen := `{"tool":"bison","version":"3.8.2","inputs":["parser.y"],"outputs":["parser.c"],"command":"bison parser.y","quarantine":true}`
		dir := setupGeneratedSlice(t, base(2, "tartarus_core", ` "compliance": "portable",`, badGen))
		if _, err := LoadManifest(dir); err == nil || !strings.Contains(err.Error(), "per-file") {
			t.Fatalf("expected per-file quarantine error, got %v", err)
		}
	})

	t.Run("per_file_exempt_rejected", func(t *testing.T) {
		badGen := `{"tool":"bison","version":"3.8.2","inputs":["parser.y"],"outputs":["parser.c"],"command":"bison parser.y","exempt":true}`
		dir := setupGeneratedSlice(t, base(2, "tartarus_core", ` "compliance": "portable",`, badGen))
		if _, err := LoadManifest(dir); err == nil || !strings.Contains(err.Error(), "per-file") {
			t.Fatalf("expected per-file exempt error, got %v", err)
		}
	})

	t.Run("tartarus_gen_cannot_be_quarantined", func(t *testing.T) {
		for _, tc := range []struct {
			name, tool, cmd string
		}{
			{"tartarus_space_gen", "tartarus gen", "tartarus gen parser.y"},
			{"tartarus_underscore", "tartarus_gen", "tartarus_gen parser.y"},
			{"tartarus_abs_path", "/usr/local/bin/tartarus", "/usr/local/bin/tartarus gen parser.y"},
			{"renamed_tool_with_tartarus_cmd", "custom", "/opt/bin/tartarus gen parser.y"},
		} {
			t.Run(tc.name, func(t *testing.T) {
				tgen := `{"tool":"` + tc.tool + `","version":"0.4.0","inputs":["parser.y"],"outputs":["parser.c"],"command":"` + tc.cmd + `"}`
				dir := setupGeneratedSlice(t, base(2, "foreign_quarantine", ` "foreign_dialect": "gnu11",`, tgen))
				if _, err := LoadManifest(dir); err == nil || !strings.Contains(err.Error(), "Tartarus-owned") {
					t.Fatalf("expected Tartarus-owned generator quarantine error for %s, got %v", tc.name, err)
				}
			})
		}
	})

	t.Run("output_cannot_overlap_tests", func(t *testing.T) {
		badGen := `{"tool":"bison","version":"3.8.2","inputs":["parser.y"],"outputs":["test_parser.c"],"command":"bison parser.y"}`
		dir := setupGeneratedSlice(t, base(2, "tartarus_core", ` "compliance": "portable",`, badGen))
		if _, err := LoadManifest(dir); err == nil || !strings.Contains(err.Error(), "tests") {
			t.Fatalf("expected overlap with tests error, got %v", err)
		}
	})

	t.Run("generated_for_file_rejects_other_dirs", func(t *testing.T) {
		dir := setupGeneratedSlice(t, base(2, "tartarus_core", ` "compliance": "portable",`, goodGen))
		m, err := LoadManifest(dir)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := m.GeneratedForFile(dir, "/deps/other/parser.c"); ok {
			t.Fatalf("GeneratedForFile must not match unrelated /deps path by bare basename")
		}
		if _, ok := m.GeneratedForFile(dir, "sub/parser.c"); ok {
			t.Fatalf("GeneratedForFile must not match different relative subdir by bare basename")
		}
	})

	t.Run("quarantine_cannot_declare_compliance", func(t *testing.T) {
		dir := setupGeneratedSlice(t, base(2, "foreign_quarantine", ` "compliance": "portable", "foreign_dialect": "gnu11",`, goodGen))
		if _, err := LoadManifest(dir); err == nil || !strings.Contains(err.Error(), "forfeits its compliance tier") {
			t.Fatalf("expected compliance forbidden in foreign_quarantine, got %v", err)
		}
	})

	t.Run("quarantine_valid_for_external_generator", func(t *testing.T) {
		dir := setupGeneratedSlice(t, base(2, "foreign_quarantine", ` "foreign_dialect": "gnu11",`, goodGen))
		if _, err := LoadManifest(dir); err != nil {
			t.Fatalf("expected external generator quarantine to be valid, got %v", err)
		}
	})

	t.Run("missing_command_rejected", func(t *testing.T) {
		badGen := `{"tool":"bison","version":"3.8.2","inputs":["parser.y"],"outputs":["parser.c"]}`
		dir := setupGeneratedSlice(t, base(2, "tartarus_core", ` "compliance": "portable",`, badGen))
		if _, err := LoadManifest(dir); err == nil || !strings.Contains(err.Error(), "command is required") {
			t.Fatalf("expected missing command error, got %v", err)
		}
	})
}

func TestGeneratedLockHashesAndDrift(t *testing.T) {
	manifestJSON := `{
  "schema_version": 2,
  "name": "gen_lock",
  "mode": "brownfield",
  "triage": "tartarus_core",
  "purpose": "Generated lock hash test",
  "env": "hosted",
  "concurrency": "pure",
  "memory": "no_alloc",
  "compliance": "portable",
  "header": "parser.h",
  "sources": [],
  "generated": [
    {
      "tool": "bison",
      "version": "2:3.8.2+dfsg-1+b2",
      "inputs": ["parser.y"],
      "outputs": ["parser.c"],
      "command": "bison --no-lines -o parser.c parser.y"
    }
  ],
  "tests": ["test_parser.c"],
  "unverified_boundary": "none"
}`
	dir := setupGeneratedSlice(t, manifestJSON)
	m, err := LoadManifest(dir)
	if err != nil {
		t.Fatal(err)
	}
	lf, err := ComputeLock(dir, m)
	if err != nil {
		t.Fatal(err)
	}
	if lf.GeneratedInputHashes["parser.y"] == "" || lf.GeneratedOutputHashes["parser.c"] == "" {
		t.Fatalf("expected both input and output hashes, got in=%v out=%v", lf.GeneratedInputHashes, lf.GeneratedOutputHashes)
	}
	if err := WriteLock(dir, lf); err != nil {
		t.Fatal(err)
	}
	if err := VerifyLock(dir, m); err != nil {
		t.Fatalf("VerifyLock on clean slice failed: %v", err)
	}

	// Mutating the generator input must be caught by VerifyLock.
	origY, err := os.ReadFile(filepath.Join(dir, "parser.y"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "parser.y"), append(origY, []byte("\n/* edit */\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := VerifyLock(dir, m); err == nil || !strings.Contains(err.Error(), "generated input parser.y") {
		t.Fatalf("expected generated input drift error, got %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "parser.y"), origY, 0o644); err != nil {
		t.Fatal(err)
	}

	// Mutating the generated output must also be caught by VerifyLock.
	if err := os.WriteFile(filepath.Join(dir, "parser.c"), []byte("#include \"parser.h\"\nint p_run(void) { return 1; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := VerifyLock(dir, m); err == nil || !strings.Contains(err.Error(), "generated output parser.c") {
		t.Fatalf("expected generated output drift error, got %v", err)
	}
}

func TestGeneratedTartarusGenEmptyInputsAndUpsert(t *testing.T) {
	dir := setupGeneratedSlice(t, `{
  "schema_version": 2,
  "name": "gen_demo",
  "mode": "brownfield",
  "triage": "tartarus_core",
  "purpose": "Tartarus gen empty-inputs test",
  "env": "hosted",
  "concurrency": "pure",
  "memory": "no_alloc",
  "compliance": "portable",
  "header": "parser.h",
  "sources": [],
  "generated": [
    {
      "tool": "tartarus gen",
      "version": "`+version.Number+`",
      "inputs": [],
      "outputs": ["parser.h", "parser.c"],
      "command": "tartarus gen container --kind stub --type t_u32 --name parser --resident-cap 4 --codec none --out ."
    }
  ],
  "tests": ["test_parser.c"],
  "unverified_boundary": "none"
}`)

	m, err := LoadManifest(dir)
	if err != nil {
		t.Fatalf("tartarus gen with empty inputs should validate: %v", err)
	}
	lf, err := ComputeLock(dir, m)
	if err != nil {
		t.Fatalf("ComputeLock: %v", err)
	}
	if len(lf.GeneratedInputHashes) != 0 {
		t.Fatalf("expected empty GeneratedInputHashes when inputs empty, got %+v", lf.GeneratedInputHashes)
	}
	if len(lf.GeneratedOutputHashes) != 2 || lf.GeneratedOutputHashes["parser.h"] == "" || lf.GeneratedOutputHashes["parser.c"] == "" {
		t.Fatalf("expected both outputs hashed, got %+v", lf.GeneratedOutputHashes)
	}
	if err := WriteLock(dir, lf); err != nil {
		t.Fatal(err)
	}
	if err := VerifyLock(dir, m); err != nil {
		t.Fatalf("VerifyLock failed: %v", err)
	}

	// External generators like bison must still require >= 1 input file.
	badDir := setupGeneratedSlice(t, `{
  "schema_version": 2,
  "name": "gen_demo",
  "mode": "brownfield",
  "triage": "tartarus_core",
  "purpose": "Bison empty-inputs must fail",
  "env": "hosted",
  "concurrency": "pure",
  "memory": "no_alloc",
  "compliance": "portable",
  "header": "parser.h",
  "sources": [],
  "generated": [
    {
      "tool": "bison",
      "version": "3.8.2",
      "inputs": [],
      "outputs": ["parser.c"],
      "command": "bison parser.y"
    }
  ],
  "tests": ["test_parser.c"],
  "unverified_boundary": "none"
}`)
	if _, err := LoadManifest(badDir); err == nil || !strings.Contains(err.Error(), "at least one input file") {
		t.Fatalf("expected bison empty inputs error, got %v", err)
	}

	// Spoofing tool:"tartarus" with a non-Tartarus command must also be rejected for empty inputs.
	spoofDir := setupGeneratedSlice(t, `{
  "schema_version": 2,
  "name": "gen_demo",
  "mode": "brownfield",
  "triage": "tartarus_core",
  "purpose": "Spoofed tartarus tool with bison command must fail empty inputs",
  "env": "hosted",
  "concurrency": "pure",
  "memory": "no_alloc",
  "compliance": "portable",
  "header": "parser.h",
  "sources": [],
  "generated": [
    {
      "tool": "tartarus",
      "version": "`+version.Number+`",
      "inputs": [],
      "outputs": ["parser.c"],
      "command": "bison parser.y"
    }
  ],
  "tests": ["test_parser.c"],
  "unverified_boundary": "none"
}`)
	if _, err := LoadManifest(spoofDir); err == nil || !strings.Contains(err.Error(), "at least one input file") {
		t.Fatalf("expected spoofed tartarus tool + bison command empty inputs error, got %v", err)
	}

	// UpsertGenerated rejects duplicate or invalid outputs within the entry itself.
	if err := m.UpsertGenerated(GeneratedEntry{
		Tool:    "tartarus gen",
		Version: version.Number,
		Inputs:  []string{},
		Outputs: []string{"parser.c", "./parser.c"},
		Command: "tartarus gen container --kind stub --type t_u32 --name parser --resident-cap 4 --codec none --out .",
	}); err == nil {
		t.Fatalf("expected duplicate output inside entry error")
	}
	if err := m.UpsertGenerated(GeneratedEntry{
		Tool:    "tartarus gen",
		Version: version.Number,
		Inputs:  []string{},
		Outputs: []string{"../escape.c"},
		Command: "tartarus gen container --kind stub --type t_u32 --name parser --resident-cap 4 --codec none --out .",
	}); err == nil {
		t.Fatalf("expected escaping output path error")
	}

	// UpsertGenerated replaces identical output set with same tool.
	updated := GeneratedEntry{
		Tool:    "tartarus gen",
		Version: version.Number,
		Inputs:  []string{},
		Outputs: []string{"./parser.h", "parser.c"},
		Command: "tartarus gen container --kind stub --type t_u32 --name parser --resident-cap 8 --codec none --out .",
	}
	if err := m.UpsertGenerated(updated); err != nil {
		t.Fatalf("UpsertGenerated replace failed: %v", err)
	}
	if len(m.Generated) != 1 || !strings.Contains(m.Generated[0].Command, "--resident-cap 8") {
		t.Fatalf("expected in-place replace, got %+v", m.Generated)
	}

	// Partial overlap or different tool must be rejected.
	if err := m.UpsertGenerated(GeneratedEntry{
		Tool:    "tartarus gen",
		Version: version.Number,
		Inputs:  []string{},
		Outputs: []string{"parser.c"},
		Command: "tartarus gen container --kind stub --type t_u32 --name parser --resident-cap 8 --codec none --out .",
	}); err == nil {
		t.Fatalf("expected partial overlap error")
	}
	if err := m.UpsertGenerated(GeneratedEntry{
		Tool:    "bison",
		Version: "3.8.2",
		Inputs:  []string{"parser.y"},
		Outputs: []string{"parser.h", "parser.c"},
		Command: "bison parser.y",
	}); err == nil {
		t.Fatalf("expected different-tool overlap error")
	}

	// WriteManifest round-trip preserves valid manifest.
	if err := WriteManifest(dir, m); err != nil {
		t.Fatalf("WriteManifest: %v", err)
	}
	m2, err := LoadManifest(dir)
	if err != nil {
		t.Fatalf("LoadManifest after WriteManifest: %v", err)
	}
	if len(m2.Generated) != 1 || m2.Generated[0].Command != updated.Command {
		t.Fatalf("round-trip mismatch: %+v", m2.Generated)
	}
}

func itoa(n int) string {
	if n == 1 {
		return "1"
	}
	return "2"
}
