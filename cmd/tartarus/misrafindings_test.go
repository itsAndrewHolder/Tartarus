package main

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// TestMisraFindingsPublicHeaderTypes (Andrew's ruling of 2026-12-11, STATE.md
// "Found during CP 7.13d"): misra-findings judges Rule 2.3 on a public
// header's type against the whole tree. A type some slice uses is not
// reported although the linted translation unit never names it; a type
// nothing in the tree uses is still reported; every other finding, and a
// Rule 2.3 finding outside the public headers, is untouched.
func TestMisraFindingsPublicHeaderTypes(t *testing.T) {
	root := t.TempDir()
	write := func(rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("include/x_types.h", "typedef struct {\n    int a;\n} t_view_t;\n\ntypedef struct {\n    int a;\n} t_orphan_t;\n")
	write("include/x_runtime.c", "#include \"x_types.h\"\ntypedef int t_local_t;\nint x_run(void)\n{\n    return 0;\n}\n")
	write("core/t_s/t_s.c", "#include \"x_types.h\"\nint t_s_len(t_view_t v)\n{\n    t_local_t *p = 0;\n    (void)p;\n    return v.a;\n}\n")
	ds := []diag.Diagnostic{
		{RuleID: "T-MISRA-2.3", File: "/src/include/x_types.h", Line: 1},
		{RuleID: "T-MISRA-2.3", File: "/src/include/x_types.h", Line: 5},
		// Not a public header: the translation unit's own verdict stands,
		// even though another file happens to name the type.
		{RuleID: "T-MISRA-2.3", File: "include/x_runtime.c", Line: 2},
		{RuleID: "T-MISRA-17.7", File: "/src/include/x_types.h", Line: 1},
		{RuleID: "T-NOT-MISRA", File: "include/x_runtime.c", Line: 3},
	}
	got, err := misraFindingLines(root, "", ds)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"include/x_types.h|5|Rule 2.3",
		"include/x_runtime.c|2|Rule 2.3",
		"include/x_types.h|1|Rule 17.7",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("findings:\n got %q\nwant %q", got, want)
	}

	// Once nothing uses the type, the same finding is reported again.
	if err := os.Remove(filepath.Join(root, "core", "t_s", "t_s.c")); err != nil {
		t.Fatal(err)
	}
	got, err = misraFindingLines(root, "include/x_types.h", ds)
	if err != nil {
		t.Fatal(err)
	}
	want = []string{"include/x_types.h|1|Rule 2.3", "include/x_types.h|5|Rule 2.3", "include/x_types.h|1|Rule 17.7"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("with no user in the tree:\n got %q\nwant %q", got, want)
	}
}
