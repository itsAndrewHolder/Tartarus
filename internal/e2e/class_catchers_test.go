package e2e

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode"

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
	{"STRUCT-PAD", "sent", `typedef struct { t_u8 kind; t_u32 size; } FN_t;
static t_u32 FN_sum(const t_u8 *bytes, t_u32 n)
{
    t_u32 sum = n;
    t_u32 i;
    for (i = 0U; i < n; ++i) {
        sum = (sum * 33U) ^ (t_u32)bytes[i];
    }
    return sum;
}
t_u32 FN(t_u32 a)
{
    FN_t r;
    r.kind = 1U;
    r.size = a;
    return FN_sum((const t_u8 *)&r, (t_u32)sizeof(r)); /*@*/
}
`},
	{"STRUCT-PAD", "zeros", `typedef struct { t_u32 size; t_u8 kind; } FN_t;
t_u32 FN(t_u32 a)
{
    FN_t r = { 0U, 0U };
    const t_u8 *bytes = (const t_u8 *)&r;
    t_u32 sum = a;
    t_u32 i;
    for (i = 0U; i < (t_u32)sizeof(r); ++i) {
        sum += bytes[i]; /*@*/
    }
    return sum;
}
`},
	{"STRUCT-PAD", "compared", `typedef struct { t_u8 kind; t_u32 size; } FN_t;
t_u32 FN(t_u32 a)
{
    FN_t r;
    FN_t s;
    r.kind = 1U;
    r.size = a;
    s = r;
    return (memcmp(&r, &s, sizeof(r)) == 0) ? 1U : 0U; /*@*/
}
`},
	{"TRUST-OLD-BYTES", "member", `typedef struct { t_u32 kind; t_u32 size; } FN_t;
static t_u32 FN_sum(const t_u8 *bytes, t_u32 n)
{
    t_u32 sum = n;
    t_u32 i;
    for (i = 0U; i < n; ++i) {
        sum = (sum * 33U) ^ (t_u32)bytes[i];
    }
    return sum;
}
t_u32 FN(t_u32 a)
{
    FN_t r;
    r.kind = a;
    return FN_sum((const t_u8 *)&r, (t_u32)sizeof(r)); /*@*/
}
`},
	{"TRUST-OLD-BYTES", "rest", `static t_u32 FN_sum(const t_u8 *bytes, t_u32 n)
{
    t_u32 sum = n;
    t_u32 i;
    for (i = 0U; i < n; ++i) {
        sum = (sum * 33U) ^ (t_u32)bytes[i];
    }
    return sum;
}
t_u32 FN(t_u32 a)
{
    t_u8 line[8];
    t_u32 i;
    for (i = 0U; i < a; ++i) {
        line[i] = 32U;
    }
    return FN_sum(line, (t_u32)sizeof(line)); /*@*/
}
`},
	{"ORD-REENTRANT", "static", `static const t_u32 *FN_last(t_u32 a)
{
    static t_u32 last;
    last = a;
    return &last; /*@*/
}
t_u32 FN(t_u32 a)
{
    const t_u32 *one = FN_last(a);
    const t_u32 *two = FN_last(a / 2U);
    return *one - *two;
}
`},
	{"SRC-UNIT", "pointer", `t_u32 FN(t_u32 a)
{
    t_u32 all[8];
    t_u32 *p = all;
    t_secure_zero(p, sizeof(p)); /*@*/
    return all[a & 7U];
}
`},
	{"SRC-UNIT", "param", `static t_u32 FN_count(const t_u32 all[8])
{
    return (t_u32)(sizeof(all) / sizeof(all[0])); /*@*/
}
t_u32 FN(t_u32 a)
{
    static const t_u32 all[8] = { 0U, 1U, 2U, 3U, 4U, 5U, 6U, 7U };
    return FN_count(all) + a;
}
`},
	{"SRC-ARG-MIX", "swapped", `static t_u32 FN_area(t_u32 width, t_u32 height)
{
    return (width * 2U) + height;
}
t_u32 FN(t_u32 a)
{
    const t_u32 width = a;
    const t_u32 height = 3U;
    return FN_area(height, width); /*@*/
}
`},
	{"LINK-MISMATCH", "pointer", `static t_u32 FN_two(t_u32 a, t_u32 b)
{
    return a + b;
}
typedef t_u32 (*FN_one_t)(t_u32 a);
t_u32 FN(t_u32 a)
{
    const FN_one_t f = (FN_one_t)&FN_two; /*@*/
    return f(a);
}
`},
	{"LINK-MISMATCH", "undeclared", `t_u32 FN_other(t_u32 a) /*@*/
{
    return a;
}
t_u32 FN(t_u32 a)
{
    return FN_other(a);
}
`},
	{"NAME-OWNED", "library", `#undef NULL /*@*/
#define NULL 0
t_u32 FN(t_u32 a)
{
    return a;
}
`},
	{"NAME-OWNED", "function", `static t_u32 isalnum(t_u32 a) /*@*/
{
    return a;
}
t_u32 FN(t_u32 a)
{
    return isalnum(a);
}
`},
	{"SRC-PREPROC", "unknown", `#if FN_SIZE > 2 /*@*/
enum { FN_N = 1 };
#else
enum { FN_N = 2 };
#endif
t_u32 FN(t_u32 a)
{
    return a + (t_u32)FN_N;
}
`},
	{"SRC-PREPROC", "paste", `#define FN_NAME(a, b) a##b##1 /*@*/
t_u32 FN(t_u32 a)
{
    const t_u32 FN_NAME(x, y) = a;
    return xy1;
}
`},
	{"LIB-VARIES", "number", `#include <stdlib.h>
t_u32 FN(t_u32 a)
{
    return (atoi("12") == 12) ? a : 0U; /*@*/
}
`},
	{"LIB-VARIES", "order", `#include <stdlib.h>
static int FN_cmp(const void *x, const void *y)
{
    return (*(const t_u32 *)x < *(const t_u32 *)y) ? 1 : 0;
}
t_u32 FN(t_u32 a)
{
    t_u32 all[2] = { 1U, 2U };
    qsort(all, 2U, sizeof(all[0]), &FN_cmp); /*@*/
    return all[a & 1U];
}
`},
}

// classRegister is what the class tests read of docs/bug-classes.json.
type classRegister struct {
	Items   []struct{ ID, Kind, Status, Note string }
	Classes []struct {
		ID       string
		Catchers []struct{ Item string }
	}
}

func readClassRegister(t *testing.T, root string) classRegister {
	t.Helper()
	var register classRegister
	raw, err := os.ReadFile(filepath.Join(root, "docs", "bug-classes.json"))
	if err == nil {
		err = json.Unmarshal(raw, &register)
	}
	if err != nil {
		t.Fatal(err)
	}
	return register
}

// rulesOf gives the rule ids that a note names.
func rulesOf(note string) []string {
	var rules []string
	for _, word := range strings.FieldsFunc(note, func(r rune) bool {
		return !strings.ContainsRune("-.", r) && !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}) {
		if word = strings.TrimRight(word, "."); strings.HasPrefix(word, "T-") {
			rules = append(rules, word)
		}
	}
	return rules
}

// reportingCatchers gives the catchers of each planted class that exist and
// have to find an example. A card finds nothing itself, what it built does:
// so each rule that the note of a finished card names has to be a catcher of
// the class too, and wrong says where one is not.
func reportingCatchers(register classRegister) (named map[string][]string, wrong []string) {
	planted, items := map[string]bool{}, map[string]int{}
	for _, example := range classCatchers {
		planted[example.class] = true
	}
	for i, item := range register.Items {
		items[item.ID] = i
	}
	named = map[string][]string{}
	for _, class := range register.Classes {
		if !planted[class.ID] {
			continue
		}
		var built []string
		for _, c := range class.Catchers {
			i, known := items[c.Item]
			if !known {
				wrong = append(wrong, fmt.Sprintf("docs/bug-classes.json: %s names %s, which is no item", class.ID, c.Item))
				continue
			}
			item := register.Items[i]
			switch {
			case item.Status != "exists":
			case item.Kind == "card":
				for _, rule := range rulesOf(item.Note) {
					built = append(built, "rule:"+rule)
				}
			default:
				named[class.ID] = append(named[class.ID], c.Item)
			}
		}
		for _, rule := range built {
			if !slices.Contains(named[class.ID], rule) {
				wrong = append(wrong, fmt.Sprintf("docs/bug-classes.json: a finished card of %s built %s, which is no catcher of the class", class.ID, rule))
			}
		}
	}
	return named, wrong
}

// TestClassCatchersAfterClose reads the register as it will be once every
// card is done: closing a card sets its item to "exists" after the last check
// before the commit, so what TestClassCatchers asks must not change with it
// (the background run of CP 9.17 failed on that).
func TestClassCatchersAfterClose(t *testing.T) {
	t.Parallel()
	register := readClassRegister(t, filepath.Join("..", ".."))
	before, _ := reportingCatchers(register)
	for i := range register.Items {
		if register.Items[i].Kind == "card" {
			register.Items[i].Status = "exists"
		}
	}
	after, wrong := reportingCatchers(register)
	if len(wrong) != 0 || !maps.EqualFunc(before, after, slices.Equal[[]string]) {
		t.Errorf("a closed card changes what the class test asks: %v, before %v, after %v", wrong, before, after)
	}
	for _, example := range classCatchers {
		if len(after[example.class]) == 0 {
			t.Errorf("docs/bug-classes.json names no catcher that exists for %s", example.class)
		}
	}
	for class, items := range after {
		for _, item := range items {
			if !strings.HasPrefix(item, "gate:") && !strings.HasPrefix(item, "rule:") {
				t.Errorf("docs/bug-classes.json names %s for %s, and no finding of a check can carry it", item, class)
			}
		}
	}
	// A finished card whose rule is no catcher of the class is told, and so
	// is a catcher that is no item.
	for _, catcher := range []string{"card:x", "card:unknown"} {
		var bad classRegister
		raw := `{"items": [{"id": "card:x", "kind": "card", "status": "exists", "note": "built T-L1-NOT-NAMED."}],
			"classes": [{"id": "SRC-SLIP", "catchers": [{"item": "` + catcher + `"}]}]}`
		if err := json.Unmarshal([]byte(raw), &bad); err != nil {
			t.Fatal(err)
		}
		if _, wrong := reportingCatchers(bad); len(wrong) != 1 {
			t.Errorf("%s: %v", catcher, wrong)
		}
	}
	if got := rulesOf("T-MISRA-10.3, (T-GCC) and T-CPPCHECK-variableScope."); !slices.Equal(got, []string{"T-MISRA-10.3", "T-GCC", "T-CPPCHECK-variableScope"}) {
		t.Errorf("rules of a note: %q", got)
	}
}

// TestClassCatchers checks one slice with every example in each C tier. In
// each tier a catcher that the register names for the class has to find each
// example, and each catcher that the register says exists has to find one.
func TestClassCatchers(t *testing.T) {
	t.Parallel()
	bin, image, root := requireE2E(t)
	named, wrong := reportingCatchers(readClassRegister(t, root))
	if len(wrong) != 0 {
		t.Fatal(strings.Join(wrong, "\n"))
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
	header := stamp + "#ifndef CLASSES_H\n#define CLASSES_H\n\n#include <string.h>\n#include \"tartarus.h\"\n\n"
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
