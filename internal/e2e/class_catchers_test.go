package e2e

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
	"github.com/itsAndrewHolder/Tartarus/internal/version"
)

// classCatchers plants one example for each way in which a bug class of
// docs/bug-classes.json shows itself. A class counts as caught because the
// real check finds the example, not because a tool says that it looks for it
// (Andrew, 2026-12-26). /*@*/ marks the line of the finding; FN is the name
// of the function that the example is made of.
var classCatchers = []struct{ class, name, code string }{
	{"SRC-SLIP", "assign", `t_u32 FN(t_u32 a)
{
    t_u32 b = a;
    if (b = 3U) { /*@*/
        b = 1U;
    }
    return b;
}
`},
	{"SRC-SLIP", "break", `t_u32 FN(t_u32 a)
{
    t_u32 b = 0U;
    switch (a) {
    case 1U:
        b = 1U;
    case 2U: /*@*/
        b = 2U;
        break;
    default:
        b = 3U;
        break;
    }
    return b;
}
`},
	{"SRC-SLIP", "effect", `t_u32 FN(t_u32 a)
{
    t_u32 b = a;
    b == 3U; /*@*/
    return b;
}
`},
	{"SRC-SLIP", "never", `t_u32 FN(t_u32 a)
{
    t_u32 b = a;
    const t_u32 n = (t_u32)sizeof(b++); /*@*/
    return b + n;
}
`},
	{"SRC-SLIP", "brace", `t_u32 FN(t_u32 a)
{
    t_u32 b = a;
    if (a > 2U)
        b = 1U;
        b = 2U; /*@*/
    return b;
}
`},
	{"SRC-DEAD", "after", `t_u32 FN(t_u32 a)
{
    t_u32 b = a;
    return b;
    b = 2U; /*@*/
}
`},
	{"SRC-DEAD", "condition", `t_u32 FN(t_u32 a)
{
    t_u32 b = a;
    if ((a > 5U) && (a < 3U)) { /*@*/
        b = 1U;
    }
    return b;
}
`},
	{"SRC-DEAD", "store", `t_u32 FN(t_u32 a)
{
    t_u32 b = 0U;
    b = a + 1U; /*@*/
    b = 4U;
    return b;
}
`},
	{"SRC-GAP", "default", `t_u32 FN(t_u32 a)
{
    t_u32 b = 0U;
    switch (a) { /*@*/
    case 1U:
        b = 1U;
        break;
    case 2U:
        b = 2U;
        break;
    }
    return b;
}
`},
	{"SRC-GAP", "return", `t_u32 FN(t_u32 a)
{
    if (a > 2U) {
        return 1U;
    }
} /*@*/
`},
	{"SRC-GAP", "enum", `typedef enum { FN_A = 0, FN_B = 1, FN_C = 2 } FN_t;
t_u32 FN(t_u32 a)
{
    const FN_t k = (a > 2U) ? FN_A : FN_B;
    t_u32 b = 0U;
    switch (k) { /*@*/
    case FN_A:
        b = 1U;
        break;
    case FN_B:
        b = 2U;
        break;
    }
    return b;
}
`},
	{"UB-QUALIFIER", "const", `t_u32 FN(t_u32 a)
{
    const t_u32 b = a;
    t_u32 *p = (t_u32 *)&b; /*@*/
    *p = 2U;
    return b;
}
`},
	{"UB-QUALIFIER", "volatile", `t_u32 FN(t_u32 a)
{
    volatile t_u32 b = a;
    const t_u32 *p = (const t_u32 *)&b; /*@*/
    return *p;
}
`},
	{"UB-QUALIFIER", "literal", `t_u32 FN(t_u32 a)
{
    char *s = "abc"; /*@*/
    if (a > 2U) {
        s[0] = 'x';
    }
    return a;
}
`},
	{"ERR-SILENT", "ignored", `static t_bool FN_ok(t_u32 a)
{
    return (a > 2U) ? T_TRUE : T_FALSE;
}
t_u32 FN(t_u32 a)
{
    FN_ok(a); /*@*/
    return a;
}
`},
	{"ERR-SILENT", "unread", `static t_bool FN_ok(t_u32 a)
{
    return (a > 2U) ? T_TRUE : T_FALSE;
}
t_u32 FN(t_u32 a)
{
    t_bool ok = T_FALSE;
    ok = FN_ok(a); /*@*/
    ok = FN_ok(a + 1U);
    return (ok == T_TRUE) ? 1U : 0U;
}
`},
	{"FLT-EXACT", "equal", `t_u32 FN(t_u32 a)
{
    const float x = (float)a / 3.0F;
    const float y = (float)a * 0.5F;
    return (x == y) ? 1U : 0U; /*@*/
}
`},
}

// TestClassCatchers checks one slice with every example in each C tier. In
// each tier a catcher that the register names for the class has to find each
// example, and each catcher that the register says exists has to find one.
func TestClassCatchers(t *testing.T) {
	t.Parallel()
	bin, image, root := requireE2E(t)
	var register struct {
		Items   []struct{ ID, Status string }
		Classes []struct {
			ID       string
			Catchers []struct{ Item string }
		}
	}
	raw, err := os.ReadFile(filepath.Join(root, "docs", "bug-classes.json"))
	if err == nil {
		err = json.Unmarshal(raw, &register)
	}
	if err != nil {
		t.Fatal(err)
	}
	exists := map[string]bool{}
	for _, item := range register.Items {
		exists[item.ID] = item.Status == "exists"
	}
	named := map[string][]string{}
	for _, class := range register.Classes {
		for _, c := range class.Catchers {
			if exists[c.Item] {
				named[class.ID] = append(named[class.ID], c.Item)
			}
		}
	}

	found := map[string]bool{} // class and catcher
	for _, tier := range []string{contract.CompliancePortable, contract.ComplianceC99Strict, contract.ComplianceC11Strict,
		contract.ComplianceC17Strict, contract.ComplianceC23Strict, contract.ComplianceGNU11Linux} {
		dir, lines := plantClasses(t, tier)
		_, rep, out := runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--fast", "--max-diagnostics", "0", "--all-related", "--image", image, "--json")
		for i, example := range classCatchers {
			hit := false
			for _, d := range rep.Diagnostics {
				if !findsLine(d, "classes.c", lines[i]) {
					continue
				}
				for _, item := range []string{"gate:" + d.Gate, "rule:" + d.RuleID} {
					if slices.Contains(named[example.class], item) {
						hit, found[example.class+" "+item] = true, true
					}
				}
			}
			if !hit {
				t.Errorf("%s: no catcher of %s finds %q on line %d", tier, example.class, example.name, lines[i])
			}
		}
		if t.Failed() {
			t.Log(out)
		}
	}
	for _, example := range classCatchers {
		for _, item := range named[example.class] {
			if !found[example.class+" "+item] {
				t.Errorf("docs/bug-classes.json names %s for %s, and it found no example", item, example.class)
			}
		}
	}
}

// findsLine tells whether d, or one of the findings grouped under it, is there.
func findsLine(d diag.Diagnostic, file string, line int) bool {
	return d.File == file && d.Line == line ||
		slices.ContainsFunc(d.Related, func(r diag.Location) bool { return r.File == file && r.Line == line })
}

// plantClasses writes and locks a slice of the tier with every example, and
// returns the line on which the finding of each belongs.
func plantClasses(t *testing.T, tier string) (string, []int) {
	t.Helper()
	dir, reason, profile := t.TempDir(), "", "portable"
	if tier != contract.CompliancePortable {
		profile = "non_portable profile=" + tier + ` reason="Planted bug classes"`
		reason = "\n  \"compliance_reason\": \"Planted bug classes\","
	}
	stamp := "/* @tartarus-file version=" + version.Number + " schema=2 env=hosted mem=no_alloc compliance=" + profile + " */\n"
	header := stamp + "#ifndef CLASSES_H\n#define CLASSES_H\n\n#include \"tartarus.h\"\n\n"
	source := stamp + "#include \"classes.h\"\n"
	var lines []int
	for _, example := range classCatchers {
		fn := "classes_" + strings.ToLower(strings.ReplaceAll(example.class, "-", "_")) + "_" + example.name
		before, after, ok := strings.Cut(strings.ReplaceAll(example.code, "FN", fn), " /*@*/")
		if !ok {
			t.Fatalf("%s %s: no line is marked", example.class, example.name)
		}
		header += fmt.Sprintf("/* Holds one planted fault. */\nt_u32 %s(t_u32 a);\n", fn)
		source += "\n" + before
		lines = append(lines, strings.Count(source, "\n")+1)
		source += after
	}
	for name, text := range map[string]string{
		"classes.h": header + "\n#endif\n", "classes.c": source,
		"test_classes.c": stamp + "#include \"classes.h\"\n\nint main(void)\n{\n    return (classes_src_dead_store(1U) == 4U) ? 0 : 1;\n}\n",
		"tartarus.json": `{
  "schema_version": 2,
  "tartarus_version": "` + version.Number + `",
  "name": "classes",
  "purpose": "One planted example per way in which a bug class shows itself",
  "unverified_boundary": "none",
  "mode": "greenfield",
  "triage": "tartarus_core",
  "compliance": "` + tier + `",` + reason + `
  "concurrency": "pure",
  "env": "hosted",
  "memory": "no_alloc",
  "header": "classes.h",
  "sources": ["classes.c"],
  "tests": ["test_classes.c"],
  "formal_harnesses": []
}
`,
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	lockSliceDir(t, dir)
	return dir, lines
}
