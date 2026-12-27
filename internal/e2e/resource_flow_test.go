package e2e

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// The pairs of a user's own header, one of each kind that a declaration can
// describe (CP 9.16).
const resourceFlowHeader = `#ifndef RES_H
#define RES_H
typedef enum { RES_OK = 0, RES_FULL = 1, RES_BAD = 2 } res_t;
typedef enum { NO = 0, YES = 1 } yes_t;
typedef unsigned int file_t;
typedef struct { int state; } lock_t;
typedef struct { file_t log; int open; } box_t;
typedef struct { int slots[8]; } pool_t;
typedef struct { file_t kept; } keeper_t;
extern void stop(void) __attribute__((noreturn));
/* @tartarus-resource acquire=f_open,f_two release=f_close release_all=f_end ok=RES_OK */
extern res_t f_open(int name, file_t *out);
extern res_t f_two(file_t *a, file_t *b);
extern res_t f_write(file_t f, int v);
extern res_t f_close(file_t f);
extern res_t f_end(void);
/* @tartarus-resource acquire=l_lock,l_try release=l_unlock lock=l ok=YES */
extern void l_lock(lock_t *l);
extern yes_t l_try(lock_t *l);
extern void l_unlock(lock_t *l);
/* @tartarus-resource acquire=b_init release=b_fini object=b ok=RES_OK */
extern res_t b_init(box_t *b);
extern res_t b_fini(box_t *b);
/* @tartarus-resource acquire=p_get release=p_put key=h ok=RES_OK */
extern res_t p_get(pool_t *p, unsigned int h, const int **rec);
extern res_t p_put(pool_t *p, unsigned int h);
/* @tartarus-resource acquire=m_new release=m_free */
extern int *m_new(int n);
extern void m_free(int *m);
/* @tartarus-resource acquire=d_open release=d_close */
extern int d_open(int name);
extern int d_close(int d);
extern int d_read(int d);
/* @tartarus-resource acquire=whole_init release=whole_destroy ok=RES_OK */
extern res_t whole_init(int limit);
extern void whole_destroy(void);
/* @tartarus-resource keeps=k_store:f */
extern void k_store(keeper_t *k, file_t f);
extern int look(const file_t *f);
#endif
`

// Each marked line has exactly the finding that its mark names; a line without
// a mark has none. The functions named ok_ are right code.
const resourceFlowSource = `#include "res.h"
static keeper_t keeper;
static lock_t gate;

res_t leak_branch(int v) {
    file_t f = 0U;
    res_t r = f_open(1, &f); /*@leak*/
    if (r == RES_OK) {
        r = f_write(f, v);
        if (r == RES_OK) { r = f_close(f); }
    }
    return r;
}
res_t leak_early_return(int v) {
    file_t f = 0U;
    if (f_open(1, &f) != RES_OK) { return RES_FULL; } /*@leak*/
    if (v > 3) { return RES_BAD; }
    return f_close(f);
}
res_t leak_goto(int v) {
    file_t f = 0U;
    res_t r = f_open(1, &f); /*@leak*/
    if (r != RES_OK) { return r; }
    r = f_write(f, v);
    if (r != RES_OK) { goto out; }
    r = f_close(f);
out:
    return r;
}
res_t leak_only_read(void) {
    file_t f = 0U;
    res_t r = f_open(1, &f); /*@leak*/
    if (r == RES_OK) { r = (look(&f) > 0) ? RES_OK : RES_BAD; }
    return r;
}
res_t leak_second(void) {
    file_t a = 0U;
    file_t b = 0U;
    res_t r = f_two(&a, &b); /*@leak*/
    if (r == RES_OK) { r = f_close(a); }
    return r;
}
int leak_result(int n) {
    int *m = m_new(n); /*@leak*/
    int v = 0;
    if (m != 0) { v = *m; if (v > 2) { m_free(m); } }
    return v;
}
void leak_lock(int v) {
    l_lock(&gate); /*@leak*/
    if (v > 0) { l_unlock(&gate); }
}
void leak_try(void) {
    if (l_try(&gate) == YES) { gate.state = 1; } /*@leak*/
}
res_t leak_object(int v) {
    box_t b;
    res_t r = b_init(&b); /*@leak*/
    if ((r == RES_OK) && (v > 0)) { r = b_fini(&b); }
    return r;
}
res_t leak_switch(int v) {
    file_t f = 0U;
    res_t r = f_open(1, &f); /*@leak*/
    if (r == RES_OK) {
        switch (v) {
        case 1: r = f_close(f); break;
        case 2: (void)f_close(f); r = RES_BAD; break;
        default: r = RES_BAD; break;
        }
    }
    return r;
}
int leak_number(void) {
    int d = d_open(1); /*@leak*/
    if (d < 0) { return -1; }
    if (d_read(d) < 0) { return -1; }
    return d_close(d);
}
res_t leak_field(void) {
    box_t b = { 0U, 0 };
    res_t r = f_open(1, &b.log); /*@leak*/
    if (r == RES_OK) { r = f_write(b.log, b.open); }
    return r;
}
res_t leak_flag(int v) {
    file_t f = 0U;
    yes_t opened = NO;
    res_t r = f_open(1, &f); /*@leak*/
    if (r == RES_OK) { opened = (v > 2) ? YES : NO; }
    if (opened == YES) { r = f_close(f); }
    return r;
}
res_t twice(void) {
    file_t f = 0U;
    res_t r = f_open(1, &f);
    if (r == RES_OK) {
        r = f_close(f);
        r = f_close(f); /*@twice*/
    }
    return r;
}
res_t twice_on_error(int v) {
    file_t f = 0U;
    res_t r = f_open(1, &f);
    if (r != RES_OK) { return r; }
    r = f_write(f, v);
    if (r != RES_OK) { (void)f_close(f); }
    (void)f_close(f); /*@twice*/
    return r;
}
int twice_key(pool_t *p, unsigned int h) {
    const int *rec = 0;
    int v = 0;
    if (p_get(p, h, &rec) == RES_OK) {
        v = *rec;
        (void)p_put(p, h);
        (void)p_put(p, h); /*@twice*/
    }
    return v;
}
void twice_result(int n) {
    int *m = m_new(n);
    if (m != 0) {
        m_free(m);
        m_free(m); /*@twice*/
    }
}
res_t twice_whole(int v) {
    res_t r = whole_init(v);
    if (r == RES_OK) {
        whole_destroy();
        whole_destroy(); /*@twice*/
    }
    return r;
}
res_t after(int v) {
    file_t f = 0U;
    res_t r = f_open(1, &f);
    if (r == RES_OK) {
        (void)f_close(f);
        r = f_write(f, v); /*@after*/
    }
    return r;
}
int after_record(pool_t *p, unsigned int h) {
    const int *rec = 0;
    int v = 0;
    if (p_get(p, h, &rec) == RES_OK) {
        (void)p_put(p, h);
        v = *rec; /*@after*/
    }
    return v;
}
res_t lost_in_loop(int n) {
    file_t f = 0U;
    res_t r = RES_OK;
    int i;
    for (i = 0; i < n; ++i) { r = f_open(i, &f); } /*@lost*/
    if (r == RES_OK) { r = f_close(f); }
    return r;
}
res_t lost_overwritten(void) {
    file_t f = 0U;
    res_t r = f_open(1, &f);
    if (r == RES_OK) {
        f = 0U; /*@lost*/
        r = f_close(f);
    }
    return r;
}

res_t ok_status(int v) {
    file_t f = 0U;
    res_t r = f_open(1, &f);
    if (r == RES_OK) {
        res_t c;
        r = f_write(f, v);
        c = f_close(f);
        if (r == RES_OK) { r = c; }
    }
    return r;
}
res_t ok_goto(int v) {
    file_t f = 0U;
    res_t r = f_open(1, &f);
    if (r != RES_OK) { return r; }
    r = f_write(f, v);
    if (r != RES_OK) { goto out; }
    r = f_write(f, v + 1);
out:
    (void)f_close(f);
    return r;
}
int ok_number(void) {
    int d = d_open(1);
    int v;
    if (d < 0) { return -1; }
    v = d_read(d);
    while ((v > 0) && (v < 9)) { v = d_read(d); }
    if (d_close(d) != 0) { v = -1; }
    return v;
}
res_t ok_flag(int v) {
    file_t f = 0U;
    yes_t opened = NO;
    res_t r = f_open(1, &f);
    if (r == RES_OK) { opened = YES; }
    if (v > 2) { r = RES_BAD; }
    if (opened == YES) { (void)f_close(f); }
    return r;
}
res_t ok_field(void) {
    box_t b = { 0U, 0 };
    res_t r = f_open(1, &b.log);
    if (r == RES_OK) { r = f_close(b.log); }
    return r;
}
res_t ok_field_handed_out(box_t *out) {
    file_t f = 0U;
    res_t r = f_open(1, &f);
    if (r == RES_OK) { out->log = f; }
    return r;
}
res_t ok_array(void) {
    file_t all[4];
    res_t r = RES_OK;
    int n = 0;
    while ((n < 4) && (r == RES_OK)) {
        r = f_open(n, &all[n]);
        if (r == RES_OK) { ++n; }
    }
    while (n > 0) { --n; (void)f_close(all[n]); }
    return r;
}
res_t ok_assigned_in_condition(void) {
    file_t f = 0U;
    res_t r;
    if ((r = f_open(1, &f)) == RES_OK) { r = f_close(f); }
    return r;
}
res_t ok_nested(int v) {
    file_t f = 0U;
    res_t r = RES_FULL;
    if ((v > 1) && (f_open(1, &f) == RES_OK)) {
        do { r = f_write(f, v); --v; } while ((v > 0) && (r == RES_OK));
        r = (f_close(f) == RES_OK) ? r : RES_BAD;
    }
    return r;
}
res_t ok_copy(void) {
    file_t f = 0U;
    file_t g;
    res_t r = f_open(1, &f);
    g = f;
    if (r == RES_OK) { r = f_close(g); }
    return r;
}
res_t ok_whole(int v) {
    res_t r = whole_init(v);
    if (r == RES_OK) { whole_destroy(); }
    return r;
}
res_t ok_two(void) {
    file_t a = 0U;
    file_t b = 0U;
    res_t r = f_open(1, &a);
    if (r == RES_OK) {
        r = f_open(2, &b);
        if (r == RES_OK) { r = f_close(b); }
        (void)f_close(a);
    }
    return r;
}
res_t ok_handed_out(file_t *out) { return f_open(1, out); }
int *ok_result(int n) { return m_new(n); }
res_t ok_stored(void) {
    file_t f = 0U;
    res_t r = f_open(1, &f);
    if (r == RES_OK) { keeper.kept = f; }
    return r;
}
res_t ok_kept(void) {
    file_t f = 0U;
    res_t r = f_open(1, &f);
    if (r == RES_OK) { k_store(&keeper, f); }
    return r;
}
res_t ok_all(void) {
    file_t f = 0U;
    res_t r = f_open(1, &f);
    if (r == RES_OK) { r = f_write(f, 1); }
    (void)f_end();
    return r;
}
res_t ok_program_ends(int v) {
    file_t f = 0U;
    res_t r = f_open(1, &f);
    if (r == RES_OK) {
        if (v < 0) { stop(); }
        r = f_close(f);
    }
    return r;
}
res_t ok_loop(int n) {
    file_t f = 0U;
    res_t r = RES_OK;
    int i;
    for (i = 0; i < n; ++i) {
        r = f_open(i, &f);
        if (r != RES_OK) { break; }
        r = f_close(f);
    }
    return r;
}
void ok_try(void) {
    if (l_try(&gate) == YES) { gate.state = 1; l_unlock(&gate); }
}
int ok_let_go(lock_t *held) {
    int v;
    l_unlock(held);
    v = look(&keeper.kept);
    l_lock(held);
    return v;
}
int ok_remembered(pool_t *p, unsigned int h) {
    const int *rec = 0;
    const yes_t held = (p_put(p, h) == RES_OK) ? YES : NO;
    int v = 0;
    if (held == YES) {
        const res_t back = p_get(p, h, &rec);
        if (back != RES_OK) { stop(); }
        v = *rec;
    }
    return v;
}
int ok_null(int n) {
    int *m = m_new(n);
    int v = 0;
    if (m == 0) { return 0; }
    v = *m;
    m_free(m);
    return v;
}
res_t ok_inside(void) {
    box_t b;
    res_t r = b_init(&b);
    if (r == RES_OK) {
        r = f_open(1, &b.log);
        (void)b_fini(&b);
    }
    return r;
}
res_t ok_again(void) {
    file_t f = 0U;
    res_t r = f_open(1, &f);
    if (r == RES_OK) {
        r = f_close(f);
        r = f_open(2, &f);
        if (r == RES_OK) { r = f_close(f); }
    }
    return r;
}
static res_t helper_close(file_t f) { return f_close(f); }
res_t ok_helper(void) {
    file_t f = 0U;
    res_t r = f_open(1, &f);
    if (r == RES_OK) { r = helper_close(f); }
    return r;
}
static res_t helper_open(file_t *f) { return f_open(1, f); }
res_t leak_helper(int v) {
    file_t f = 0U;
    res_t r = helper_open(&f); /*@leak*/
    if ((r == RES_OK) && (v > 0)) { r = f_close(f); }
    return r;
}
`

// TestResourceFlow runs the one check of declared pairs (T-M25-D4-13, in C23
// T-L1-RESOURCE-FLOW) over every way to lose, repeat or outlive a resource that
// we know, in each language tier.
func TestResourceFlow(t *testing.T) {
	t.Parallel()
	_, image, _ := requireE2E(t)
	header := strings.TrimSuffix(resourceFlowHeader, "#endif\n") + resourceFlowMoreHeader + "#endif\n"
	pairs, err := contract.ParseResourcePairs(header)
	if err != nil {
		t.Fatal(err)
	}
	systemPairs, err := contract.ParseResourcePairs(resourceFlowSystemHeader)
	if err != nil {
		t.Fatal(err)
	}
	for _, tier := range []struct {
		compliance, std string
		c99, gnu        bool
	}{
		{contract.CompliancePortable, "c89", false, false}, {contract.ComplianceC99Strict, "c99", true, false},
		{contract.ComplianceC11Strict, "c11", true, false}, {contract.ComplianceC17Strict, "c17", true, false},
		{contract.ComplianceC23Strict, "c23", true, false}, {contract.ComplianceGNU11Linux, "gnu11", true, true},
	} {
		sources := map[string]string{"first": resourceFlowSource, "more": resourceFlowMore,
			"main": resourceFlowMain, "main_unseen": resourceFlowMainUnseen}
		if tier.c99 {
			sources["c99"] = resourceFlowC99
		}
		if tier.gnu {
			sources["gnu"] = resourceFlowGNU
		}
		if tier.c99 && tier.std != "c99" {
			sources["threads"] = resourceFlowThreads
		}
		for name, source := range sources {
			t.Run(tier.compliance+"/"+name, func(t *testing.T) {
				release := acquireProcessSlot(t)
				defer release()
				flowFindings(t, image, tier.compliance, tier.std, header, source, pairs)
			})
		}
		// The calls of the system need no declaration at all.
		for name, source := range map[string]string{"system": resourceFlowSystem, "own_names": resourceFlowOwnNames} {
			t.Run(tier.compliance+"/"+name, func(t *testing.T) {
				release := acquireProcessSlot(t)
				defer release()
				flowFindings(t, image, tier.compliance, tier.std, "", source, nil)
			})
		}
		t.Run(tier.compliance+"/system_own", func(t *testing.T) {
			release := acquireProcessSlot(t)
			defer release()
			flowFindings(t, image, tier.compliance, tier.std, resourceFlowSystemHeader, resourceFlowSystemOwn, systemPairs)
		})
	}
}

// flowFindings lints source and compares the findings with its marks.
func flowFindings(t *testing.T, image, compliance, std, header, source string, pairs []contract.ResourcePair) {
	t.Helper()
	kinds := map[string]string{
		"leak": "can reach the end of", "twice": "a second time", "after": "is used after", "lost": "is overwritten in",
		"held": "locked on exit",
	}
	rule := "T-M25-D4-13"
	if std == "c23" {
		rule = "T-L1-RESOURCE-FLOW"
	}
	dir := t.TempDir()
	for name, body := range map[string]string{"probe.c": source, "res.h": header} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	args := []string{"tartarus-lint", "--mode=pure", "--env=hosted", "--memory=no_alloc", "--slice-dir=/workspace/src",
		"--slice-name=probe", "--slice-mode=greenfield", "--compliance=" + compliance}
	for _, p := range pairs {
		args = append(args, "--resource-pair="+p.String())
	}
	out, stderr, runErr := runTool(t, 5*time.Minute, image, dir, append(args, "/workspace/src/probe.c", "--", "-std="+std)...)
	ds, err := diag.ParseTartarusLintJSON("L1-tartarus-lint", out)
	if err != nil {
		t.Fatalf("lint %v parse %v: %s", runErr, err, stderr)
	}
	if strings.Contains(string(stderr), "Error while processing") {
		t.Fatalf("the examples do not compile: %s", stderr)
	}
	want := map[int]string{}
	for i, line := range strings.Split(source, "\n") {
		if _, mark, ok := strings.Cut(line, "/*@"); ok {
			want[i+1], _, _ = strings.Cut(mark, "*/")
		}
	}
	if strings.Contains(source, "/*@held*/") {
		// Each lock is reported once: by the rule for C11's threads or by the pairs.
		threads := std == "c11" || std == "c17"
		maps.DeleteFunc(want, func(_ int, kind string) bool { return (kind == "held") != threads })
	}
	for _, d := range ds {
		if d.RuleID != "T-M25-D4-13" && d.RuleID != "T-L1-RESOURCE-FLOW" && d.RuleID != "T-L1-MISRA-22-16" {
			continue
		}
		kind, rule := want[d.Line], rule
		if kind == "held" {
			rule = "T-L1-MISRA-22-16"
		}
		if d.RuleID != rule || kind == "" || !strings.Contains(d.Message, kinds[kind]) || (std == "c23" && strings.Contains(d.Message, "Dir ")) {
			t.Errorf("line %d, marked %q: %s %s", d.Line, kind, d.RuleID, d.Message)
		}
		delete(want, d.Line)
	}
	for line, kind := range want {
		t.Errorf("line %d: no finding of %q", line, kind)
	}
}

// TestC11LocksConcurrent lints a concurrent slice that uses the locks of C11:
// right code passes in C11 and C17, and each fault has a finding of
// T-L1-CONCURRENT-LOCK and none of the pairs (CP 9.17). In C23 and GNU C that
// check does not know mtx_t yet and refuses every such slice
// (docs/v0.4.1/details.md); it has to go on doing so until it does.
func TestC11LocksConcurrent(t *testing.T) {
	t.Parallel()
	_, image, _ := requireE2E(t)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "probe.c"), []byte(c11LocksConcurrent), 0o644); err != nil {
		t.Fatal(err)
	}
	for tier, std := range map[string]string{contract.ComplianceC11Strict: "c11", contract.ComplianceC17Strict: "c17",
		contract.ComplianceC23Strict: "c23", contract.ComplianceGNU11Linux: "gnu11"} {
		out, stderr, runErr := runTool(t, 5*time.Minute, image, dir, "tartarus-lint", "--mode=concurrent", "--env=hosted",
			"--memory=no_alloc", "--slice-dir=/workspace/src", "--slice-name=probe", "--slice-mode=greenfield",
			"--compliance="+tier, "/workspace/src/probe.c", "--", "-std="+std)
		ds, err := diag.ParseTartarusLintJSON("L1-tartarus-lint", out)
		if err != nil {
			t.Fatalf("lint %v parse %v: %s", runErr, err, stderr)
		}
		if strings.Contains(string(stderr), "Error while processing") {
			t.Fatalf("%s: the example does not compile: %s", tier, stderr)
		}
		got := map[int][]string{}
		for _, d := range ds {
			switch d.RuleID {
			case "T-L1-CONCURRENT-LOCK":
				got[d.Line] = append(got[d.Line], d.Message)
			case "T-L1-RESOURCE-FLOW", "T-M25-D4-13":
				t.Errorf("%s: line %d is reported by the pairs as well: %s", tier, d.Line, d.Message)
			}
		}
		if std != "c11" && std != "c17" {
			if len(got) == 0 {
				t.Errorf("%s: the slice passes, and nothing follows its locks", tier)
			}
			continue
		}
		for i, line := range strings.Split(c11LocksConcurrent, "\n") {
			_, mark, marked := strings.Cut(strings.TrimSuffix(line, "*/"), "/*@")
			found := got[i+1]
			if marked && !slices.ContainsFunc(found, func(m string) bool { return strings.Contains(m, mark) }) || !marked && len(found) != 0 {
				t.Errorf("%s: line %d, marked %q: %q", tier, i+1, mark, found)
			}
		}
	}
}

// TestResourceDeclarations lints a public header as Tier 0 and as C17: which
// names need a declaration, and which declarations check nothing because they do
// not fit their functions (CP 9.16). Each marked line has one finding with
// that text, a line without a mark has none.
func TestResourceDeclarations(t *testing.T) {
	t.Parallel()
	_, image, _ := requireE2E(t)
	const header = `#ifndef RES_H
#define RES_H
typedef enum { RES_OK = 0, RES_BAD = 1 } res_t;
typedef unsigned int one_t;
typedef int two_t;
typedef struct { int state; } box_t;
/* @tartarus-resource acquire=f_open release=f_close ok=RES_OK */
res_t f_open(int name, one_t *out);
res_t f_close(unsigned int f);
void f_close_all(void); /*@f_close_all() takes something back, but no*/
/* @tartarus-resource acquire=g_open release=g_close ok=RES_GOOD */
res_t g_open(int name, one_t *out); /*@no enumerator is named 'RES_GOOD'*/
res_t g_close(one_t f); /*@no enumerator is named 'RES_GOOD'*/
/* @tartarus-resource acquire=h_open release=h_close ok=RES_OK */
res_t h_open(int name, box_t **out); /*@nothing that one function hands out is what the other takes back*/
res_t h_close(one_t f); /*@nothing that one function hands out is what the other takes back*/
/* @tartarus-resource acquire=i_open release=i_drop,i_close ok=RES_OK */
res_t i_open(one_t *out, int *count); /*@nothing that one function hands out is what the other takes back*/
res_t i_drop(two_t h);
res_t i_close(unsigned int h);
/* @tartarus-resource acquire=j_get release=j_put key=page ok=RES_OK */
res_t j_get(box_t *b, one_t page);
res_t j_put(box_t *b, one_t n); /*@it has no parameter 'page'*/
void k_start(box_t *b);
void k_stop(box_t *b); /*@k_stop() takes something back that k_start() hands out, but no*/
void l_stop(box_t *b);
int m_map(box_t *b);
void m_unmap(int m); /*@m_unmap() takes something back that m_map() hands out, but no*/
void n_unpack(box_t *b);
void o_store_release(box_t *b, int v);
/* @tartarus-resource keeps=p_store:f */
void p_store(box_t *b, one_t g); /*@p_store() has no parameter f*/
/* @tartarus-resource acquire=q_enter release=q_leave lock=b ok=0 */
int q_enter(box_t *b);
res_t q_leave(box_t *b); /*@it returns an enumeration, so ok= takes a name and not 0*/
#endif
`
	want := map[int]string{}
	var text []string
	for i, line := range strings.Split(header, "\n") {
		line, mark, ok := strings.Cut(line, " /*@")
		if ok {
			want[i+1] = strings.TrimSuffix(mark, "*/")
		}
		text = append(text, line)
	}
	pairs, err := contract.ParseResourcePairs(strings.Join(text, "\n"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	for name, body := range map[string]string{"res.h": strings.Join(text, "\n"), "probe.c": "#include \"res.h\"\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for tier, std := range map[string]string{contract.CompliancePortable: "c89", contract.ComplianceC17Strict: "c17", contract.ComplianceC23Strict: "c23"} {
		args := []string{"tartarus-lint", "--mode=pure", "--env=hosted", "--memory=no_alloc", "--slice-dir=/workspace/src",
			"--slice-name=res", "--slice-mode=greenfield", "--compliance=" + tier, "--public-header=res.h"}
		for _, p := range pairs {
			args = append(args, "--resource-pair="+p.String())
		}
		out, stderr, runErr := runTool(t, 5*time.Minute, image, dir, append(args, "/workspace/src/probe.c", "--", "-std="+std)...)
		ds, err := diag.ParseTartarusLintJSON("L1-tartarus-lint", out)
		if err != nil {
			t.Fatalf("lint %v parse %v: %s", runErr, err, stderr)
		}
		got := map[int]string{}
		for _, d := range ds {
			if d.RuleID != "T-L1-RESOURCE-UNDECLARED" {
				continue
			}
			if got[d.Line] != "" || want[d.Line] == "" || !strings.Contains(d.Message, want[d.Line]) {
				t.Errorf("%s: res.h:%d, marked %q: %s", tier, d.Line, want[d.Line], d.Message)
			}
			got[d.Line] = d.Message
		}
		for line, mark := range want {
			if got[line] == "" {
				t.Errorf("%s: res.h:%d: no finding %q", tier, line, mark)
			}
		}
	}
}
