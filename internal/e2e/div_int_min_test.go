package e2e

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

const divIntMin = "T-L1-DIV-INT-MIN"

// divTier has the standard of each tier, and its examples.
var divTier = map[string]struct {
	std      string
	examples []string
}{
	contract.CompliancePortable:     {"c89", nil},
	contract.ComplianceC89LP64:      {"c89", nil},
	contract.ComplianceC99Strict:    {"c99", []string{divC99}},
	contract.ComplianceC11Strict:    {"c11", []string{divC99, divC11, divAtomic, divSameType}},
	contract.ComplianceC17Strict:    {"c17", []string{divC99, divC11, divAtomic, divSameType}},
	contract.ComplianceC23Strict:    {"c23", []string{divC99, divC11, divAtomic, divC23, divSameType}},
	contract.ComplianceGNU99Linux:   {"gnu99", []string{divC99, divGNU}},
	contract.ComplianceGNU11Linux:   {"gnu11", []string{divC99, divC11, divAtomic, divGNU, divSameType}},
	contract.ComplianceGNU17Linux:   {"gnu17", []string{divC99, divC11, divAtomic, divGNU, divSameType}},
	contract.ComplianceGNU11Kernel:  {"gnu11", []string{divC99, divC11, divAtomic, divGNU, divKernel}},
	contract.ComplianceCxx17Strict:  {"c++17", []string{divCxx, divObjects, divCalls, divPlain, divDay}},
	contract.ComplianceCxx20Strict:  {"c++20", []string{divCxx, divObjects, divCalls, divPlain, divDay, divCxx20}},
	contract.ComplianceCxx23Strict:  {"c++23", []string{divCxx, divObjects, divCalls, divPlain, divDay, divCxx20, divCxx23}},
	contract.ComplianceGnuxx17Linux: {"gnu++17", []string{divCxx, divObjects, divCalls, divPlain, divDay}},
	contract.ComplianceGnuxx20Linux: {"gnu++20", []string{divCxx, divObjects, divCalls, divPlain, divDay, divCxx20}},
	contract.ComplianceGnuxx23Linux: {"gnu++23", []string{divCxx, divObjects, divCalls, divPlain, divDay, divCxx20, divCxx23}},
}

// A function whose name starts with w can overflow at the smallest value, one
// that starts with r cannot. A mark at the end of a line says otherwise: w or r
// for the line itself, p for wrong in the tier portable alone, whose int can
// have 16 bits, and s for wrong where a long can have 32 bits (portable and the
// strict tiers).
var (
	divFunction = regexp.MustCompile(`\b([wr])\d*_\w+\(`)
	divMark     = regexp.MustCompile(`/\*@([wrps])\*/`)
)

// TestDivIntMin wants T-L1-DIV-INT-MIN for each wrong line and for no other one,
// in every tier (CP 9.19).
func TestDivIntMin(t *testing.T) {
	t.Parallel()
	_, image, _ := requireE2E(t)
	for _, compliance := range contract.ComplianceNames {
		tier, ok := divTier[compliance]
		if !ok {
			t.Errorf("the tier %s has no examples", compliance)
			continue
		}
		for i, source := range append([]string{divEvery, divFacts}, tier.examples...) {
			t.Run(fmt.Sprintf("%s/%d", compliance, i), func(t *testing.T) {
				t.Parallel()
				release := acquireProcessSlot(t)
				defer release()
				divFindings(t, image, compliance, tier.std, source)
			})
		}
	}
}

func divFindings(t *testing.T, image, compliance, std, source string) {
	t.Helper()
	found := map[int]bool{}
	for _, d := range lintProbe(t, image, compliance, std, "pure", "", source) {
		if d.RuleID == divIntMin {
			found[d.Line] = true
		}
	}
	short := compliance == contract.CompliancePortable
	asked := 0
	for i, line := range strings.Split(source, "\n") {
		kind := ""
		if name := divFunction.FindStringSubmatch(line); name != nil {
			kind = name[1]
		}
		if mark := divMark.FindStringSubmatch(line); mark != nil {
			kind = mark[1]
		}
		wrong := kind == "w" || (kind == "p" && short) || (kind == "s" && (short || strings.HasSuffix(compliance, "_strict")))
		if kind != "" {
			asked++
		}
		if wrong != found[i+1] {
			t.Errorf("found is %t, want %t:\n%s", found[i+1], wrong, line)
		}
	}
	if asked == 0 {
		t.Fatal("no example was compared")
	}
}

// TestDivIntMinEnds: a large function has a verdict too. One is an interpreter of
// 400 cases around three numbers, the other a chain of 40 locals, each of which
// comes from the one before in four ways.
func TestDivIntMinEnds(t *testing.T) {
	t.Parallel()
	_, image, _ := requireE2E(t)
	cases := []string{
		"if (c > 1) { b = a %% c; } break;", "a = other(); break;", "a = b; break;", "b = (a < c) ? a : 5; break;",
		"if (b > 0) { a = a / b; } break;", "c = code[i]; break;", "b = c; break;", "if (a > -9) { a = -a; } break;",
	}
	machine := func(last string) string {
		var out strings.Builder
		out.WriteString("int other(void);\nint run(const int *code, unsigned int k)\n{\n    unsigned int i;\n    int a = 1;\n    int b = 1;\n    int c = 1;\n    for (i = 0U; i < k; ++i) {\n        switch (code[i]) {\n")
		for i := range 400 {
			fmt.Fprintf(&out, "        case %d: "+cases[i%len(cases)]+"\n", i)
		}
		out.WriteString("        default: " + last + " break;\n        }\n    }\n    return a;\n}\n")
		return out.String()
	}
	chain := func(guard string) string {
		var out strings.Builder
		out.WriteString("int far(int n, int d)\n{\n    int v0 = d;\n")
		for i := 1; i < 40; i++ {
			fmt.Fprintf(&out, "    int v%[1]d = (v%[2]d > %[1]d) ? (v%[2]d / 2) : ((v%[2]d < -%[1]d) ? 3 : v%[2]d);\n", i, i-1)
		}
		out.WriteString("    return (v39 " + guard + " 0) ? (n / v39) : 0;\n}\n")
		return out.String()
	}
	for _, one := range []struct {
		name, source string
		want         bool
	}{
		{"machine, right", machine(""), false},
		{"machine, wrong", machine("if (b != 0) { a = a / b; }"), true},
		{"chain, right", chain(">"), false},
		{"chain, wrong", chain("!="), true},
	} {
		release := acquireProcessSlot(t)
		ds := lintProbe(t, image, contract.CompliancePortable, "c99", "pure", "", one.source)
		release()
		if got := slices.ContainsFunc(ds, func(d diag.Diagnostic) bool { return d.RuleID == divIntMin }); got != one.want {
			t.Errorf("%s: finding %v, want %v", one.name, got, one.want)
		}
	}
}

// divEvery has what every tier has: guards in all their usual forms, narrow types, the places a division can stand in, helpers that never come back, and plain C of every day.
const divEvery = `#include <stdlib.h>
#include <limits.h>
#include "tartarus.h"
#include <stddef.h>
#include <string.h>
#define MIN32 (-2147483647 - 1)
#define QUOT(a, b) ((a) / (b))
typedef struct { t_i32 num; t_i32 den; t_i32 arr[4]; } pair_t;
typedef union { t_i32 whole; t_u8 raw[4]; } mix_t;
static t_i32 g_num; static t_i32 g_den; static const t_i32 kDiv[4] = { 1, 2, 4, 8 }; static const t_i32 kBad[4] = { 1, -1, 4, 8 };
void unknown(void); void unknown_ptr(t_i32 *p); t_i32 other(void);
t_i32 w_div(t_i32 n, t_i32 d) { return (d != 0) ? (n / d) : 0; }
t_i32 w_rem(t_i32 n, t_i32 d) { return (d != 0) ? (n % d) : 0; }
t_i32 w_div_set(t_i32 n, t_i32 d) { if (d != 0) { n /= d; } return n; }
t_i32 w_rem_set(t_i32 n, t_i32 d) { if (d != 0) { n %= d; } return n; }
t_i32 w_div_minus(t_i32 n) { return n / -1; }
t_i32 w_rem_minus(t_i32 n) { return n % -1; }
t_i32 w_div_macro(t_i32 n, t_i32 d) { return (d != 0) ? QUOT(n, d) : 0; }
t_i32 w_min_const(t_i32 d) { return (d != 0) ? (MIN32 / d) : 0; }
t_i32 w_neg(t_i32 n) { return -n; }
t_i32 w_neg_abs(t_i32 n) { return (n < 0) ? -n : n; }
t_i32 w_neg_if(t_i32 n) { if (n < 0) { n = -n; } return n; }
t_i32 w_neg_not(t_i32 n) { return ~n + 1; }
t_i32 w_neg_not2(t_i32 n) { return 1 + ~n; }
t_i32 w_neg_mul(t_i32 n) { return n * -1; }
t_i32 w_neg_mul2(t_i32 n) { return -1 * n; }
t_i32 w_neg_mul_set(t_i32 n) { n *= -1; return n; }
t_i32 w_neg_sign(t_i32 n) { const t_i32 sign = (n < 0) ? -1 : 1; return n * sign; }
t_i32 w_zero_cast(t_i32 n) { return (t_i32)0 - n; }
t_i32 w_long(long n, long d) { return (d != 0L) ? (t_i32)(n / d) : 0; }
t_i32 w_abs(t_i32 n) { return abs(n); }
long w_labs(long n) { return labs(n); }
t_i32 w_abs_min(void) { return abs(MIN32); }
t_i32 w_stddiv(t_i32 n, t_i32 d) { div_t q; if (d == 0) { return 0; } q = div(n, d); return q.quot; }
t_i32 w_ldiv(long n, long d) { ldiv_t q; if (d == 0L) { return 0; } q = ldiv(n, d); return (t_i32)q.rem; }
t_i32 w_wrong_guard(t_i32 n, t_i32 d) { if (d >= -1) { return n / d; } return 0; }
t_i32 w_wrong_guard2(t_i32 n, t_i32 d) { if (n > 0) { return 0; } return (d != 0) ? (n / d) : 0; }
t_i32 w_guard_or(t_i32 n, t_i32 d, t_i32 k) { if ((d > 0) || (k > 0)) { return n / d; } return 0; }
t_i32 w_guard_late(t_i32 n, t_i32 d) { t_i32 q = 0; if (d != 0) { q = n / d; } if (d == -1) { return 0; } return q; }
t_i32 w_guard_lost(t_i32 n, t_i32 d) { if (d > 0) { d = other(); if (d != 0) { return n / d; } } return 0; }
t_i32 w_guard_half(t_i32 n, t_i32 d, t_i32 k) { if (k > 0) { if (d <= 0) { return 0; } } return (d != 0) ? (n / d) : 0; }
t_i32 w_guard_pair(t_i32 n, t_i32 d) { if ((d == -1) || (n == MIN32)) { return n / d; } return 0; }
t_i32 w_guard_other(t_i32 n, t_i32 d, t_i32 e) { if (e != -1) { return (d != 0) ? (n / d) : 0; } return 0; }
t_i32 w_guard_jump(t_i32 n, t_i32 d, t_i32 k) { if (k != 0) { goto work; } if (d > 0) { work: return (d != 0) ? (n / d) : 0; } return 0; }
t_i32 w_member(pair_t *p) { return (p->den != 0) ? (p->num / p->den) : 0; }
t_i32 w_member_lost(pair_t *p) { if (p->den > 0) { unknown(); if (p->den != 0) { return p->num / p->den; } } return 0; }
t_i32 w_member_other(pair_t *p, pair_t *q) { if (p->den > 0) { q->den = other(); if (p->den != 0) { return p->num / p->den; } } return 0; }
t_i32 w_deref_alias(t_i32 *p, t_i32 *q, t_i32 n) { if (*p > 0) { *q = other(); return (*p != 0) ? (n / *p) : 0; } return 0; }
t_i32 w_address(t_i32 n, t_i32 d) { if (d > 0) { unknown_ptr(&d); return (d != 0) ? (n / d) : 0; } return 0; }
t_i32 w_address_kept(t_i32 n, t_i32 d) { t_i32 *p = &d; if (d > 0) { *p = other(); return (d != 0) ? (n / d) : 0; } return 0; }
t_i32 w_global(void) { if (g_den > 0) { unknown(); return (g_den != 0) ? (g_num / g_den) : 0; } return 0; }
t_i32 w_index(t_i32 n, const t_i32 *a, t_u32 i) { if (a[i] > 0) { ++i; return (a[i] != 0) ? (n / a[i]) : 0; } return 0; }
t_i32 w_element(t_i32 n, t_i32 *a, t_u32 i, t_u32 k) { if (a[i] > 0) { a[k] = other(); return (a[i] != 0) ? (n / a[i]) : 0; } return 0; }
t_i32 w_volatile(t_i32 n, volatile t_i32 *d) { if (*d > 0) { return n / *d; } return 0; }
t_i32 w_volatile_local(t_i32 n) { volatile t_i32 d = other(); if (d > 0) { return n / d; } return 0; }
t_i32 w_union(t_i32 n, mix_t *u) { if (u->whole > 0) { u->raw[3] = 255U; return (u->whole != 0) ? (n / u->whole) : 0; } return 0; }
t_i32 w_table(t_i32 n, t_u32 i) { return n / kBad[i & 3U]; }
t_i32 w_loop(t_i32 n, t_i32 d) { t_i32 i; t_i32 s = 0; for (i = 0; i < 9; ++i) { --d; if (d != 0) { s = n / d; } } return s; }
t_i32 w_loop_count(t_i32 n) { t_i32 i; t_i32 s = 0; for (i = -3; i < 3; ++i) { if (i != 0) { s = n / i; } } return s; }
t_i32 w_loop_neg(t_i32 k) { t_i32 i; t_i32 s = 0; for (i = 0; i > k; --i) { s = -i; } return s; }
t_i32 w_switch(t_i32 n, t_i32 d) { switch (d) { case 0: return 0; case 1: return n; default: return n / d; } }
t_i32 w_switch_case(t_i32 n, t_i32 d) { switch (d) { case -1: return n / d; default: return 0; } }
static t_i32 quot(t_i32 n, t_i32 d) { return (d != 0) ? (n / d) : 0; } /*@w*/
t_i32 r_quot_caller(t_i32 n, t_i32 d) { return quot(n, d); }
static t_bool not_zero(t_i32 d) { return (d != 0) ? T_TRUE : T_FALSE; }
t_i32 w_helper(t_i32 n, t_i32 d) { return (not_zero(d) == T_TRUE) ? (n / d) : 0; }
static t_i32 cap(t_i32 d) { return (d > 9) ? 9 : d; }
t_i32 w_helper_cap(t_i32 n, t_i32 d) { const t_i32 e = cap(d); return (e != 0) ? (n / e) : 0; }
t_i32 w_unsigned_cast(t_u32 a, t_i32 d) { return (d != 0) ? ((t_i32)a / d) : 0; }
t_i32 w_not(t_i32 d, t_i32 n) { if (!(d > 0)) { return (d != 0) ? (n / d) : 0; } return 0; }
t_i32 w_comma(t_i32 n, t_i32 d) { t_i32 q; q = (d > 0) ? 1 : 0, q = (d != 0) ? (n / d) : 0; return q; }
t_i32 w_strcmp(const t_u8 *a, t_i32 (*order)(const t_u8 *a)) { return -order(a); }
t_i32 w_nested(t_i32 n, t_i32 d, t_i32 e) { return ((d != 0) && (e > 0)) ? ((n / d) / e) : 0; }
t_i32 w_cond(t_i32 n, t_i32 d) { if ((d != 0) && ((n / d) > 3)) { return 1; } return 0; }
t_i32 w_after_loop(t_i32 n, const t_i32 *a) { t_u32 i; t_i32 d = 1; for (i = 0U; i < 4U; ++i) { if (a[i] < 0) { d = a[i]; } } return n / d; }
t_i32 r_div(t_i32 n, t_i32 d) { return (d > 0) ? (n / d) : 0; }
t_i32 r_div_one(t_i32 n, t_i32 d) { return (d >= 1) ? (n / d) : 0; }
t_i32 r_div_below(t_i32 n, t_i32 d) { return (d < -1) ? (n / d) : 0; }
t_i32 r_div_not(t_i32 n, t_i32 d) { return ((d != 0) && (d != -1)) ? (n / d) : 0; }
t_i32 r_num_above(t_i32 n, t_i32 d) { return ((d != 0) && (n > MIN32)) ? (n / d) : 0; }
t_i32 r_num_not(t_i32 n, t_i32 d) { return ((d != 0) && (n != MIN32)) ? (n % d) : 0; }
t_i32 r_num_above2(t_i32 n, t_i32 d) { return ((d != 0) && (n >= -2147483647)) ? (n / d) : 0; }
t_i32 r_num_limit(t_i32 n, t_i32 d) { return ((d != 0) && (n != INT_MIN)) ? (n / d) : 0; } /*@p*/
t_i32 r_pair(t_i32 n, t_i32 d) { if ((d == 0) || ((d == -1) && (n == MIN32))) { return 0; } return n / d; }
t_i32 r_pair2(t_i32 n, t_i32 d) { if (d == 0) { return 0; } if ((n == MIN32) && (d == -1)) { return n; } return n % d; }
t_i32 r_pair_hint(t_i32 n, t_i32 d) { if ((d == -1) && (n < -2147483647)) { return 0; } return (d != 0) ? (n / d) : 0; }
t_i32 r_pair_swap(t_i32 n, t_i32 d) { if ((-1 == d) && (MIN32 == n)) { return 0; } return (0 != d) ? (n / d) : 0; }
t_i32 r_pair_flag(t_i32 n, t_i32 d) { const t_bool bad = ((d == 0) || ((d == -1) && (n == MIN32))) ? T_TRUE : T_FALSE; return (bad == T_TRUE) ? 0 : (n / d); }
t_i32 r_pair_flag2(t_i32 n, t_i32 d) { t_bool ok = T_FALSE; t_i32 q = 0; if (d > 0) { ok = T_TRUE; } if (ok == T_TRUE) { q = n / d; } return q; }
t_i32 r_pair_loop(const t_i32 *a, t_u32 k, t_i32 d) { t_u32 i; t_i32 s = 0; for (i = 0U; i < k; ++i) { if ((d == 0) || ((d == -1) && (a[i] == MIN32))) { continue; } s ^= a[i] / d; } return s; }
t_i32 r_minus_one(t_i32 n, t_i32 d) { if (d == -1) { return (n == MIN32) ? 0 : -n; } return (d != 0) ? (n / d) : 0; }
t_i32 r_const(t_i32 n) { return n / 7; }
t_i32 r_const_neg(t_i32 n) { return n / -7; }
t_i32 r_const_rem(t_i32 n) { return n % 10; }
t_u32 r_unsigned(t_u32 n, t_u32 d) { return (d != 0U) ? (n / d) : 0U; }
t_u32 r_unsigned_mixed(t_i32 n, t_u32 d) { return (d != 0U) ? ((t_u32)n / d) : 0U; }
t_u32 r_unsigned_neg(t_u32 n) { return 0U - n; }
t_u32 r_unsigned_neg2(t_u32 n) { return ~n + 1U; }
t_i32 r_neg(t_i32 n) { return (n > MIN32) ? -n : 0; }
t_i32 r_neg_not(t_i32 n) { return (n != MIN32) ? -n : 0; }
t_i32 r_neg_positive(t_i32 n) { return (n > 0) ? -n : n; }
t_u32 r_neg_size(t_i32 n) { return (n < 0) ? ((t_u32)(-(n + 1)) + 1U) : (t_u32)n; }
t_i32 r_neg_loop(void) { t_i32 i; t_i32 s = 0; for (i = 0; i < 100; ++i) { s = -i; } return s; }
t_i32 r_neg_const(void) { return -5; }
t_i32 r_neg_rem(t_i32 n) { return -(n % 10); }
t_i32 r_neg_div(t_i32 n) { return -(n / 2); }
t_i32 r_neg_mask(t_i32 n) { return -(n & 0x7F); }
t_i32 r_neg_bool(t_i32 n, t_i32 d) { return -(t_i32)(n > d); }
t_i32 r_neg_half(t_u32 u) { return -(t_i32)(u >> 1); }
t_i32 r_neg_high(t_u32 v) { return ((v >> 31) == 0U) ? (t_i32)v : (-(t_i32)(0xFFFFFFFFU - v) - 1); }
t_i32 r_neg_size_check(t_u32 v) { return (v <= 0x7FFFFFFFU) ? -(t_i32)v : 0; }
t_i32 r_neg_u16(t_u16 v) { return -(t_i32)v; }
t_i32 r_neg_i16(t_i16 v) { return -(t_i32)v; }
t_i32 r_neg_clamp(t_i32 n) { if (n < -100) { n = -100; } return -n; }
t_i32 r_neg_sign(t_i32 n) { const t_i32 sign = (n < 0) ? -1 : 1; return (n % 7) * sign; }
t_i32 r_product(t_i32 n, t_i32 d) { return n * d; }
t_i32 r_abs(t_i32 n) { return (n != MIN32) ? abs(n) : 0; } /*@p*/
t_i32 r_abs_result(t_i32 n, t_i32 d) { if (d == MIN32) { return 0; } d = abs(d); return (d != 0) ? (n / d) : 0; } /*@p*/
long r_labs(long n) { return (n > LONG_MIN) ? labs(n) : 0L; }
t_i32 r_long(long n, long d) { if ((d == 0L) || ((d == -1L) && (n == LONG_MIN))) { return 0; } return (t_i32)(n / d); }
t_i32 r_stddiv(t_i32 n, t_i32 d) { div_t q; if (d <= 0) { return 0; } q = div(n, d); return q.quot; } /*@p*/
t_i32 r_assert(t_i32 n, t_i32 d) { t_assert(d > 0); return n / d; }
t_i32 r_assert_pair(t_i32 n, t_i32 d) { t_assert(((d != 0) && ((d != -1) || (n != MIN32))) ? T_TRUE : T_FALSE); return n / d; }
t_i32 r_hot_assert(t_i32 n) { t_hot_assert((n > MIN32) ? T_TRUE : T_FALSE); return -n; }
t_i32 r_member(pair_t *p) { if (p->den <= 0) { return 0; } return p->num / p->den; }
t_i32 r_member_store(pair_t *p) { if (p->den <= 0) { return 0; } p->num = 5; p->arr[1] = 0; return p->num / p->den; }
t_i32 r_member_local(pair_t p) { if (p.den <= 0) { return 0; } unknown(); return p.num / p.den; }
t_i32 r_member_assert(pair_t *p, t_i32 k) { if (p->den <= 0) { return 0; } t_assert(k > 0); return p->num / p->den; }
t_i32 r_element(t_i32 n, const t_i32 *a, t_u32 i) { return (a[i] > 0) ? (n / a[i]) : 0; }
t_i32 r_first(t_i32 n, const t_i32 *a) { return (*a > 0) ? (n / a[0]) : 0; }
t_i32 r_global(void) { return (g_den > 0) ? (g_num / g_den) : 0; }
t_i32 r_table(t_i32 n, t_u32 i) { return n / kDiv[i & 3U]; }
t_i32 r_switch(t_i32 n, t_i32 d) { switch (d) { case 0: return 0; case -1: return 0; default: return n / d; } }
t_i32 r_switch_case(t_i32 n, t_i32 d) { switch (d) { case 1: case 2: return n / d; default: return 0; } }
t_i32 r_enum(t_i32 n) { enum { BY = 10 }; return n / BY; }
t_i32 r_power(t_i32 n, t_u32 k) { const t_i32 s = (t_i32)(1U << (k & 31U)); return n / s; }
t_i32 r_mask(t_i32 n, t_u32 k) { const t_i32 m = (t_i32)((1U << (k & 15U)) - 1U); return n % (m + 1); }
t_i32 r_shift_room(t_u32 m, t_u32 k) { t_u32 v; if ((k > 31U) || (m >= (0x80000000U >> k))) { return 0; } v = m << k; return -(t_i32)v; }
t_i32 r_while(t_i32 n) { t_i32 d = 9; while (d > 0) { n = n / d; --d; } return n; }
t_i32 r_while_post(t_i32 n, t_i32 d) { while (d-- > 1) { n = n / d; } return n; }
t_i32 r_for_down(t_i32 n, t_i32 k) { t_i32 i; for (i = k; i > 0; i /= 2) { n = n / i; } return n; }
static t_bool can_divide(t_i32 n, t_i32 d) { return ((d == 0) || ((d == -1) && (n == MIN32))) ? T_FALSE : T_TRUE; }
t_i32 r_helper(t_i32 n, t_i32 d) { return (can_divide(n, d) == T_TRUE) ? (n / d) : 0; }
t_i32 r_helper_not(t_i32 n, t_i32 d) { if (can_divide(n, d) != T_TRUE) { return 0; } return n / d; }
static t_i32 at_least_one(t_i32 d) { if (d < 1) { return 1; } return d; }
t_i32 r_helper_clamp(t_i32 n, t_i32 d) { return n / at_least_one(d); }
static void need_positive(t_i32 d) { t_assert(d > 0); }
t_i32 r_helper_need(t_i32 n, t_i32 d) { need_positive(d); return n / d; }
t_i32 r_sizeof(t_i32 n) { return n / (t_i32)sizeof(pair_t); }
t_i32 r_result(t_i32 n) { t_i32 d = other(); if (d <= 0) { d = 1; } return n / d; }
t_i32 r_result_set(t_i32 n) { t_i32 d; if ((d = other()) > 0) { return n / d; } return 0; }
t_i32 r_ternary(t_i32 n, t_i32 d) { const t_i32 e = (d > 0) ? d : 1; return n / e; }
t_i32 r_ternary_in(t_i32 n, t_i32 d) { return n / ((d > 0) ? d : 1); }
t_i32 r_bits(t_i32 n, t_i32 d) { return n / (d | 1) * 0; } /*@w*/
t_i32 r_sub(t_i32 n, t_i32 a, t_i32 b) { return ((a - b) > 0) ? (n / (a - b)) : 0; }
t_i32 r_sizeof_plain(t_i32 n, t_i32 d) { return (t_i32)sizeof(n / d); }
t_i32 r_dead(t_i32 n, t_i32 d) { if ((d > 0) && (d < 0)) { return n / d; } return 0; }
t_i32 r_cast_guard(t_i32 n, t_i32 d) { if ((t_u32)d < 5U) { return (d != 0) ? (n / d) : 0; } return 0; }
t_i32 r_mean(const t_i32 *a, t_i32 k) { t_i32 i; t_i32 s = 0; if (k <= 0) { return 0; } for (i = 0; i < k; ++i) { s ^= a[i]; } return s / k; }
double r_double(double a, double b) { return -a / b; }
t_i32 w_abs_ret(t_i32 n) { return (n < 0) ? -n : n; }
t_i32 w_abs_set(t_i32 n) { t_i32 q = 0; q = (n < 0) ? -n : n; return q; }
t_i32 w_abs_init(t_i32 n) { const t_i32 q = (n < 0) ? -n : n; return q; }
t_i32 w_abs_set_if(t_i32 n, t_i32 d) { t_i32 q = 0; q = (n < 0) ? -n : n; if (d == 0) { q = 0; } return q; }
t_i32 w_abs_set_if2(t_i32 n, t_i32 d) { t_i32 q = 0; q = (n < 0) ? -n : n; if (d == 0) { d = 0; } return q; }
t_i32 w_neg_if_miss(t_i32 n, t_i32 d) { t_i32 q = 0; if (n < 0) { q = -n; } if (d == 0) { q = 0; } return q; }
t_i32 w_addr_init(t_i32 n, t_i32 d) { t_i32 *p = &d; if (d > 0) { *p = other(); return (d != 0) ? (n / d) : 0; } return 0; }
static t_bool ok_div(t_i32 n, t_i32 d) { return ((n != 0) && (d > 0)) ? T_TRUE : T_FALSE; }
t_i32 r_helper_ok(t_i32 n, t_i32 d) { return (ok_div(n, d) == T_TRUE) ? (n / d) : 0; }
t_i32 r_switch_enum(t_i32 n, t_i32 d) { enum { BAD = -1 }; switch (d) { case 0: return 0; case BAD: return 0; default: return n / d; } }
t_i32 r_goto(t_i32 n, t_i32 d) { if (d == -1) { goto minus; } if (n < -2147483647) { goto minus; } return (d != 0) ? (n / d) : 0; minus: return 0; }
t_i32 r_loop(t_i32 n) { t_i32 i; t_i32 s = 0; for (i = 1; i < 10; ++i) { s ^= n / i; } return s; }
t_i32 r_sub_rev1(t_i32 a, t_i32 b) { const t_i32 d = a & 0xFF; return (b > 0) ? -d : d; }
static t_i32 g_div[4] = { 1, 2, 4, 8 };
t_i32 w_table_rev1(t_i32 n, t_u32 i) { return n / g_div[i & 3U]; }
t_i32 r_int_i32(t_i32 n, t_i32 d) { return ((d != 0) && (n > -2147483647)) ? (n / d) : 0; }
t_i32 w_i16_neg(t_i16 a) { const t_i16 b = (t_i16)-a; return (t_i32)b; } /*@p*/
t_i32 w_i16_div(t_i16 a, t_i16 b) { const t_i16 q = (t_i16)((b != 0) ? (a / b) : 0); return (t_i32)q; } /*@p*/
t_i32 w_i16_rem(t_i16 a, t_i16 b) { t_i16 q = a; if (b != 0) { q %= b; } return (t_i32)q; } /*@p*/
t_i32 w_i16_lit(t_i16 a) { const t_i16 q = (t_i16)(a / -1); return (t_i32)q; } /*@p*/
t_i32 r_i16_wide(t_i16 a, t_i16 b) { return (b != 0) ? ((t_i32)a / (t_i32)b) : 0; }
t_i32 r_i16_wide_neg(t_i16 a) { return -(t_i32)a; }
t_i32 r_i16_guard(t_i16 a) { return (a > -32767) ? (t_i32)(-a) : 0; }
t_i32 r_i16_long(t_i16 a) { return (t_i32)(a / -1L); }
t_i32 r_i8(t_i8 a, t_i8 b) { return (b != 0) ? (t_i32)(a / b) : 0; }
t_i32 r_i8_neg(t_i8 a) { return (t_i32)(-a); }
t_i32 w_i8_set(t_i8 a, t_i32 d) { t_i32 q = (t_i32)a; if (d != 0) { q = q * 16777216; q = q / d; } return q; }
t_i32 w_int(int n, int d) { return (d != 0) ? (t_i32)(n / d) : 0; }
t_i32 r_int(int n, int d) { return ((d != 0) && (n != INT_MIN)) ? (t_i32)(n / d) : 0; }
t_i32 r_int_max(int n) { return (n >= -INT_MAX) ? (t_i32)(-n) : 0; }
long w_long_neg(long n) { return -n; }
long r_long_neg(long n) { return (n > LONG_MIN) ? -n : 0L; }
long r_long_neg2(long n) { return (n >= -LONG_MAX) ? -n : 0L; }
long w_long_from(t_i32 n) { return -(long)n; } /*@s*/
long w_long_guard(long n) { return (n != INT_MIN) ? -n : 0L; }
ptrdiff_t w_ptrdiff(ptrdiff_t n) { return -n; }
ptrdiff_t r_pointers(const t_u8 *a, const t_u8 *b) { const ptrdiff_t n = b - a; return (n > 0) ? -n : 0; }
t_i32 r_u16(t_u16 a) { return -(t_i32)a; }
t_i32 r_char(char a) { return -(t_i32)a; }
t_i32 r_mixed(t_i32 n, t_u32 d) { return (d != 0U) ? (t_i32)((t_u32)n / d) : 0; }
t_i32 w_mixed_i16(t_i32 n, t_i16 d) { return (d != 0) ? (n / d) : 0; }
t_i32 r_mixed_u16(t_i32 n, t_u16 d) { return (d != 0U) ? (n / d) : 0; }
t_i32 r_ratio(t_i32 n) { return n / (t_i32)(sizeof(t_u32) * 4U); }
extern t_i32 use(t_i32 v);
t_i32 r_short_init(t_i16 a, t_i16 b) { t_i32 q = 0; if (b != 0) { const t_i32 r = a / b; q = r; } return q; }
t_i32 r_short_set(t_i16 a, t_i16 b) { t_i32 q = 0; if (b != 0) { q = a % b; } return q; }
t_i32 r_short_sum(t_i16 a, t_i16 b, t_i32 n) { return (b != 0) ? (n + (a / b)) : n; }
t_i32 r_short_add(t_i16 a, t_i16 b, t_i32 n) { t_i32 q = n; if (b != 0) { q ^= 1; q -= (a / b); } return q; }
t_i32 r_short_cast(t_i16 a, t_i16 b) { return (b != 0) ? (t_i32)(a / b) : 0; }
t_i32 r_short_times(t_i16 a) { t_i32 q = 0; q = a * -1; return q; }
t_i32 w_short_return(t_i16 a, t_i16 b) { return (b != 0) ? (a / b) : 0; } /*@p*/
t_i32 w_short_arg(t_i16 a, t_i16 b) { return (b != 0) ? use(a / b) : 0; } /*@p*/
t_i32 w_short_neg(t_i16 a) { t_i32 q = 0; q = -a; return q; } /*@p*/
t_i32 w_short_cmp(t_i16 a, t_i16 b, t_i32 n) { t_i32 q = 0; if (b != 0) { if ((a / b) > n) { q = 1; } } return q; } /*@p*/
t_i16 w_short_same(t_i16 a) { return (t_i16)(a * -1); } /*@p*/
t_i32 r_const_places(void) { return (-2147483647 - 1) / -1; }
t_i32 r_const_neg_places(void) { const t_i32 m = -2147483647 - 1; return -m; }
long w_zero_long(long l) { return 0L - l; }
t_i32 w_zero_hex(t_i32 n) { return 0x0 - n; }
t_i32 w_zero_enum(t_i32 n) { enum { NOTHING = 0 }; return NOTHING - n; }
t_i32 r_rows(const t_i32 *a, t_i32 n) { return a[0] > 0 ? n / a[0U] : 0; }
t_i32 r_rows_lead(const t_i32 *a, t_i32 n) { return *a > 0 ? n / a[0U] : 0; }
t_i32 r_rows_two(const t_i32 *a, t_i32 n) { return a[2U] > 0 ? n / a[2] : 0; }
t_i32 w_rows_two(const t_i32 *a, t_i32 n) { return a[2U] > 0 && a[1] != 0 ? n / a[1] : 0; }
t_i32 w_rows_write(t_i32 *a, t_i32 n) { if (a[0] > 0) { a[0U] = -1; return n / a[0]; } return 0; }
t_i32 w_post_inc(t_i32 n, t_i32 d) { if (d == -1) { return n / d++; } return 0; }
t_i32 w_post_dec(t_i32 n, t_i32 d) { if (d == -1) { return n / d--; } return 0; }
t_i32 r_post_dec(t_i32 n, t_i32 d) { if (d > 0) { return n / d--; } return 0; }
t_i32 w_pre_dec(t_i32 n, t_i32 d) { if (d >= 0 && d != 1) { return n / --d; } return 0; }
t_i32 r_pre_dec(t_i32 n, t_i32 d) { if (d > 1) { return n / --d; } return 0; }
t_i32 w_post_copy(t_i32 n, t_i32 d) { if (d == -1) { const t_i32 by = d++; return n / by; } return 0; }
static t_bool mended(t_i32 d) { if (d < 0) { d = 5; } return (t_bool)(d > 0); }
t_i32 w_mended(t_i32 n, t_i32 d) { return mended(d) ? n / d : 0; }
t_i32 w_quotient_one(t_i32 m, t_i32 d) { if (d < 0 && d >= -5) { const t_i32 q = 1 / d; return q != 0 ? m / q : 0; } return 0; }
t_i32 r_quotient_two(t_i32 m, t_i32 d) { if (d < -1 && d >= -5) { const t_i32 q = 9 / d; return q < -1 ? m / q : 0; } return 0; }
void note(void);
t_i32 r_fail(t_i32 n, t_i32 d) { if (!(((d != 0) && (d != -1)) ? T_TRUE : T_FALSE)) { t_assert_fail(0x1UL); } return n / d; }
t_i32 r_fail_neg(t_i32 n) { if (n < -5) { t_assert_fail(0x1UL); } return -n; }
static void die_loop(void) { for (;;) { } }
static void die_note(void) { note(); for (;;) { note(); } }
static void die_assert(void) { t_assert(T_FALSE); }
static void die_fail(void) { note(); t_assert_fail(3UL); }
static void die_twice(void) { note(); die_fail(); }
static void die_either(t_i32 x) { if (x > 3) { die_loop(); } else { t_assert_fail(3UL); } }
static void maybe(t_i32 x) { if (x > 3) { die_loop(); } }
static void maybe_loop(t_i32 x) { t_i32 k = x; while (k > 3) { note(); k = other(); } }
static void again(t_i32 x) { if (x > 3) { again(x - 1); } }
t_i32 r_die_loop(t_i32 n, t_i32 d) { if ((d == 0) || (d == -1)) { die_loop(); } return n / d; }
t_i32 r_die_note(t_i32 n, t_i32 d) { if ((d == 0) || (d == -1)) { die_note(); } return n / d; }
t_i32 r_die_assert(t_i32 n, t_i32 d) { if ((d == 0) || (d == -1)) { die_assert(); } return n / d; }
t_i32 r_die_fail(t_i32 n, t_i32 d) { if ((d == 0) || (d == -1)) { die_fail(); } return n / d; }
t_i32 r_die_twice(t_i32 n, t_i32 d) { if ((d == 0) || (d == -1)) { die_twice(); } return n / d; }
t_i32 r_die_either(t_i32 n, t_i32 d) { if ((d == 0) || (d == -1)) { die_either(n); } return n / d; }
t_i32 w_maybe(t_i32 n, t_i32 d) { if ((d == 0) || (d == -1)) { maybe(n); } return n / d; }
t_i32 w_maybe_loop(t_i32 n, t_i32 d) { if ((d == 0) || (d == -1)) { maybe_loop(n); } return n / d; }
t_i32 w_again(t_i32 n, t_i32 d) { if ((d == 0) || (d == -1)) { again(n); } return n / d; }
t_i32 w_note(t_i32 n, t_i32 d) { if ((d == 0) || (d == -1)) { note(); } return n / d; }
t_i32 w_fail_other(t_i32 n, t_i32 d) { if (n == 4) { t_assert_fail(1UL); } return n / d; }
static void need(t_bool ok) { if (ok == T_FALSE) { die_note(); } }
static void need_above(t_i32 d, t_i32 low) { if (d <= low) { note(); t_assert_fail(9UL); } }
static void while_one(void) { while (1) { note(); } }
static void do_true(void) { do { note(); } while (T_TRUE); }
static void while_break(void) { while (1) { if (other() > 3) { break; } } }
t_i32 r_need(t_i32 n, t_i32 d) { need((d > 0) ? T_TRUE : T_FALSE); return n / d; }
t_i32 w_need(t_i32 n, t_i32 d) { need((d < 0) ? T_TRUE : T_FALSE); return n / d; }
t_i32 r_need_above(t_i32 n, t_i32 d) { need_above(d, 0); return n / d; }
t_i32 w_need_above(t_i32 n, t_i32 d) { need_above(d, -5); return n / d; }
t_i32 r_while_one(t_i32 n, t_i32 d) { if (d <= 0) { while_one(); } return n / d; }
t_i32 r_do_true(t_i32 n, t_i32 d) { if (d <= 0) { do_true(); } return n / d; }
t_i32 w_while_break(t_i32 n, t_i32 d) { if (d <= 0) { while_break(); } return n / d; }
static void pong(t_i32 k);
static void ping(t_i32 k) { if (k > 0) { pong(k - 1); } }
static void pong(t_i32 k) { ping(k); }
t_i32 w_die_pong(t_i32 n, t_i32 d) { ping(1); if (d == -1) { pong(1); } return n / d; }
extern const t_i32 K;
struct one { signed int b : 1; signed int c : 4; unsigned int u : 3; t_i32 v; };
union two { t_u32 u; t_i32 i; t_u8 b[4]; };
static t_i32 g;
static t_i32 count(void) { static t_i32 calls = 5; const t_i32 was = calls; calls -= 3; return was; }
t_i32 w_static_local(t_i32 n) { static t_i32 d = 5; const t_i32 q = n / d; d -= 3; return q; }
t_i32 w_static_call(t_i32 n) { return n / count(); }
t_i32 w_extern_const(t_i32 n) { return n / K; }
t_i32 w_bit_one(t_i32 n) { struct one s; memset(&s, 0, sizeof(s)); s.b = other(); return (s.b != 0) ? (n / s.b) : 0; }
t_i32 w_bit_cut(t_i32 n) { struct one s; memset(&s, 0, sizeof(s)); s.c = 15; return n / s.c; }
t_i32 r_bit_unsigned(t_i32 n, t_u32 d) { struct one s; memset(&s, 0, sizeof(s)); s.u = d & 7U; return (s.u != 0U) ? (n / s.u) : 0; }
t_i32 w_union_day1(t_i32 n) { union two x; x.i = 5; x.u = 0xFFFFFFFFU; return n / x.i; }
t_i32 w_union_bytes(t_i32 n, t_u8 k) { union two x; x.i = 5; x.b[0] = k; return n / x.i; }
t_i32 r_union(t_i32 n) { union two x; x.i = 5; return n / x.i; }
t_i32 w_struct_copy(t_i32 n, struct one s, const struct one *o) { if (s.v <= 0) { return 0; } s = *o; return n / s.v; }
t_i32 r_struct_copy(t_i32 n, struct one s, struct one *o) { if (s.v <= 0) { return 0; } *o = s; return n / s.v; }
t_i32 w_memset(t_i32 n) { t_i32 d = 5; memset(&d, 255, sizeof(d)); return n / d; }
t_i32 w_pointer_alias(t_i32 n, t_i32 *d, t_i32 *e) { if (*d <= 0) { return 0; } *e = -1; return n / *d; }
t_i32 w_array_alias(t_i32 n, t_i32 *a, t_i32 i, t_i32 j) { if (a[i] <= 0) { return 0; } a[j] = -1; return n / a[i]; }
t_i32 r_array_same(t_i32 n, t_i32 *a, t_i32 i) { if (a[i] <= 0) { return 0; } return n / a[i]; }
t_i32 w_index_moves(t_i32 n, const t_i32 *a, t_i32 i) { if (a[i] <= 0) { return 0; } ++i; return n / a[i]; }
t_i32 w_pointer_moves(t_i32 n, const t_i32 *a) { if (*a <= 0) { return 0; } ++a; return n / *a; }
t_i32 w_comma_day1(t_i32 n, t_i32 d) { return n / (note(), d); }
t_i32 r_comma(t_i32 n, t_i32 d) { return (d > 0) ? (n / (note(), d)) : 0; }
t_i32 w_goto(t_i32 n, t_i32 d) { t_i32 e = d; if (e > 0) { goto out; } e = -1; out: return n / e; }
t_i32 w_fall(t_i32 n, t_i32 k) { t_i32 d = 1; switch (k) { case 1: d = -1; case 2: return n / d; default: break; } return 0; }
t_i32 r_switch_day1(t_i32 n, t_i32 k) { t_i32 d; switch (k) { case 1: d = 2; break; case 2: d = 3; break; default: d = 4; break; } return n / d; }
t_i32 w_loop_down(t_i32 n) { t_i32 i, q = 0; for (i = 3; i > -3; i -= 2) { q = n / i; } return q; }
t_i32 r_loop_down(t_i32 n) { t_i32 i, q = 0; for (i = 3; i > 0; --i) { q = n / i; } return q; }
t_i32 w_global_two(t_i32 n) { if (g <= 0) { return 0; } note(); return n / g; }
t_i32 r_global_copy(t_i32 n) { const t_i32 d = g; if (d <= 0) { return 0; } note(); return n / d; }
t_i32 w_char(t_i32 n) { const signed char c = (signed char)other(); return (c != 0) ? (n / c) : 0; }
t_i32 r_uchar(t_i32 n) { const unsigned char c = (unsigned char)other(); return (c != 0U) ? (n / c) : 0; }
t_i32 w_strlen_sub(t_i32 n, const char *s) { return n / ((t_i32)strlen(s) - 3); }
t_i32 w_ptrdiff_day1(t_i32 n, const char *a, const char *b) { return n / (t_i32)(b - a); }
t_i32 r_sizeof_day1(t_i32 n) { return n / (t_i32)sizeof(struct one); }
`

// divFacts has what what a write or a call ends, and conditions on a copy.
const divFacts = `#include "tartarus.h"
#include <stdlib.h>
t_i32 other(void); void unknown(void);
t_i32 w_copy_then_change(t_i32 n, t_i32 d) { const t_i32 e = d; d = 3; return (e != 0) ? (n / (e + d - d)) : 0; }
t_i32 w_copy_then_change2(t_i32 n, t_i32 d) { const t_i32 e = d; d = 3; return n / e; }
t_i32 r_copy_const(t_i32 n, t_i32 d) { const t_i32 e = d; if (d <= 0) { return 0; } return n / e; }
t_i32 w_copy_memory(t_i32 n, const t_i32 *p) { const t_i32 e = *p; unknown(); return (*p > 0) ? (n / e) : 0; }
t_i32 w_loop_const(t_i32 n, const t_i32 *a, t_i32 b) { t_u32 i; t_i32 s = 0; for (i = 0U; i < 4U; ++i) { const t_i32 e = a[i]; if (i == 0U) { if ((e - b) <= 0) { return 0; } } if ((e - b) != 0) { s = n / (e - b); } } return s; }
t_i32 r_loop_const(t_i32 n, const t_i32 *a, t_i32 b) { t_u32 i; t_i32 s = 0; for (i = 0U; i < 4U; ++i) { const t_i32 e = a[i]; if ((e - b) > 0) { s = n / (e - b); } } return s; }
t_i32 w_loop_fresh(t_i32 n) { t_u32 i; t_i32 s = 0; for (i = 0U; i < 4U; ++i) { t_i32 d; d = other(); if (i == 0U) { if (d <= 0) { return 0; } } if (d != 0) { s = n / d; } } return s; }
t_i32 w_call_twice(t_i32 n) { return (other() > 0) ? (n / other()) : 0; }
t_i32 r_const_address(t_i32 n, t_i32 d, void (*see)(const t_i32 *p)) { const t_i32 e = (d > 0) ? d : 1; see(&e); return n / e; }
t_i32 w_static(t_i32 n) { static t_i32 d = 1; const t_i32 q = (d != 0) ? (n / d) : 0; d = other(); return q; }
t_i32 w_static_guard(t_i32 n) { static t_i32 d = 1; if (d > 0) { unknown(); return (d != 0) ? (n / d) : 0; } return 0; }
t_i32 w_param_index(t_i32 n, t_i32 *a, t_u32 i) { if (a[i + 1U] > 0) { i = i + 1U; return (a[i + 1U] != 0) ? (n / a[i + 1U]) : 0; } return 0; }
t_i32 w_struct_copy(t_i32 n, div_t q, div_t r) { if (q.quot > 0) { q = r; return (q.quot != 0) ? (n / q.quot) : 0; } return 0; }
t_i32 w_self(t_i32 n, t_i32 d) { if (d > 0) { d = d - 9; if (d != 0) { return n / d; } } return 0; }
t_i32 r_self(t_i32 n, t_i32 d) { if (d > 9) { d = d - 9; return n / d; } return 0; }
t_i32 w_recursion(t_i32 n, t_i32 d) { if (n == 5) { return w_recursion(n - 1, d); } return (d != 0) ? (n / d) : 0; }
static t_i32 back(t_i32 d) { t_i32 e = d; if (d > 0) { d = other(); } if (d > 0) { e = 1; } return e; }
t_i32 w_param_changed(t_i32 n, t_i32 d) { const t_i32 e = back(d); return ((d != 0) && (e == 1)) ? (n / d) : 0; }
static t_i32 g_d; static t_bool g_ok(t_i32 d) { g_d = other(); return (d > 0) ? T_TRUE : T_FALSE; }
t_i32 w_global_arg(t_i32 n) { return ((g_ok(g_d) == T_TRUE) && (g_d != 0)) ? (n / g_d) : 0; }
t_i32 r_quiet(t_i32 n, const t_i32 *p, t_i32 k) { if (*p <= 0) { return 0; } return n / *p + (abs(k % 5) * 0); }
t_i32 r_copy_unsigned(t_i32 n, t_i32 d) { const t_u32 ud = (t_u32)d; if ((ud == 0U) || (ud == 0xFFFFFFFFU)) { return 0; } return n / d; }
t_i32 r_copy_plain(t_i32 n, t_i32 d) { t_u32 ud = (t_u32)d; if ((ud == 0U) || (ud == 0xFFFFFFFFU)) { return 0; } return n / d; }
t_i32 r_copy_same(t_i32 n, t_i32 d) { const t_i32 e = d; if (e <= 0) { return 0; } return n / d; }
t_i32 r_copy_other(t_i32 n, t_i32 d) { const t_i32 e = d; if (d <= 0) { return 0; } return n / e; }
t_i32 r_copy_next(t_i32 n, t_i32 d) { const t_i32 next = d + 1; if (next <= 1) { return 0; } return n / d; }
t_i32 r_copy_twice(t_i32 n, t_i32 d) { const t_i32 e = d; const t_i32 g = e; if (g <= 0) { return 0; } return n / d; }
t_i32 r_copy_loop(t_i32 n, t_u32 k) { t_u32 i; t_i32 s = 0; for (i = 0U; i < k; ++i) { const t_i32 d = other(); const t_i32 e = d; if (e > 0) { s ^= n / d; } } return s; }
t_i32 w_copy_half(t_i32 n, t_i32 d) { const t_u32 ud = (t_u32)d; if (ud == 0U) { return 0; } return n / d; }
t_i32 w_copy_late(t_i32 n, t_i32 d) { const t_u32 ud = (t_u32)d; d = other(); if ((ud == 0U) || (ud == 0xFFFFFFFFU)) { return 0; } return (d != 0) ? (n / d) : 0; }
t_i32 w_copy_after(t_i32 n, t_i32 d) { const t_i32 e = d; if (e <= 0) { return 0; } d = other(); return (d != 0) ? (n / d) : 0; }
t_i32 w_copy_changed(t_i32 n, t_i32 d) { t_i32 e = d; e = other(); if (e <= 0) { return 0; } return (d != 0) ? (n / d) : 0; }
t_i32 w_copy_counted(t_i32 n, t_i32 d) { t_i32 e = d; ++e; if (e <= 0) { return 0; } return (d != 0) ? (n / d) : 0; }
t_i32 w_copy_pointer(t_i32 n, t_i32 d) { t_i32 e = d; t_i32 *p = &e; *p = other(); if (e <= 0) { return 0; } return (d != 0) ? (n / d) : 0; }
t_i32 w_copy_shown(t_i32 n, t_i32 d) { const t_i32 e = d; t_i32 *p = &d; *p = other(); if (e <= 0) { return 0; } return (d != 0) ? (n / d) : 0; }
t_i32 w_copy_member(t_i32 n, t_i32 *p) { const t_i32 e = *p; *p = other(); if (e <= 0) { return 0; } return (*p != 0) ? (n / *p) : 0; }
t_i32 w_copy_loop(t_i32 n, t_u32 k) { t_u32 i; t_i32 s = 0; t_i32 last = 0; for (i = 0U; i < k; ++i) { const t_i32 d = other(); const t_i32 e = last; last = d; if ((e > 0) && (d != 0)) { s ^= n / d; } } return s; }
t_i32 r_copy_narrow(t_i32 n, t_i32 d) { const t_u8 low = (t_u8)d; if (low == 1U) { return (d != 0) ? (n / d) : 0; } return 0; }
t_i32 w_copy_low(t_i32 n, t_i32 d) { const t_u8 low = (t_u8)d; if (low != 0U) { return n / d; } return 0; }
t_i32 w_copy_volatile(t_i32 n, t_i32 d) { const volatile t_i32 e = d; if (e <= 0) { return 0; } return (d != 0) ? (n / d) : 0; }
t_i32 w_copy_self(t_i32 n, t_i32 d) { const t_i32 e = e; if (e <= 0) { return 0; } return (d != 0) ? (n / d) : 0; }
t_i32 w_copy_from_volatile(t_i32 n, volatile t_i32 d) { const t_i32 e = d; if (e <= 0) { return 0; } return (d != 0) ? (n / d) : 0; }
static t_i32 g;
t_u32 t_nondet_u32(void) { g = -1; return 7U; }
t_i32 w_foreign_first(t_i32 n) { g = 1; if (g > 0) { (void)t_nondet_u32(); return (g != 0) ? (n / g) : 0; } return 0; }
t_i32 r_copy_u8_eq1(t_i32 n, t_i32 d) { const t_u8 low = (t_u8)d; if (low == 1U) { return n / d; } return 0; }
t_i32 r_copy_u8_both(t_i32 n, t_i32 d) { const t_u8 low = (t_u8)d; return ((low != 0U) && (low != 255U)) ? (n / d) : 0; }
t_i32 r_copy_u32_lt(t_i32 n, t_i32 d) { const t_u32 ud = (t_u32)d; if (ud < 0xFFFFFFFFU) { return (d != 0) ? (n / d) : 0; } return 0; }
t_i32 r_copy_s8_ne(t_i32 n, t_i32 d) { const t_i8 c = (t_i8)d; if (c != -1) { return (d != 0) ? (n / d) : 0; } return 0; }
t_i32 w_copy_s8_eq(t_i32 n, t_i32 d) { const t_i8 c = (t_i8)d; if (c == -1) { return n / d; } return 0; }
t_i32 w_copy_u32_gt0(t_i32 n, t_i32 d) { const t_u32 ud = (t_u32)d; if (ud > 0U) { return n / d; } return 0; }
/* quotients */
t_i32 r_quot_neg2(t_i32 n) { return -(n / -2); }
t_i32 w_quot_neg1(t_i32 n) { return -(n / 1); }
t_i32 r_quot_signs(t_i32 n, t_i32 d) { return (((d > 1) || (d < -1)) ? -(n / d) : 0); }
t_i32 w_quot_any(t_i32 n, t_i32 d) { return (d > 0) ? -(n / d) : 0; }
t_i32 w_quot_small(t_i32 n, t_i32 d) { const t_i32 q = ((d == -2) || (d == -3)) ? (d / -2) : 5; return (q != 0) ? (n / -q) : 0; }
t_i32 w_quot_by(t_i32 n, t_i32 d) { return ((d >= 2) && (d <= 3)) ? (n / (d / -2)) : 0; }
t_i32 r_quot_by(t_i32 n, t_i32 d) { return ((d >= 4) && (d <= 9)) ? (n / (d / -2)) : 0; }
/* or */
t_i32 r_or_low(t_i32 n) { return -(n | 1); }
t_i32 w_or_none(t_i32 n) { return -(n | 0); }
t_i32 w_or_sign(t_i32 n) { return -(n | (-2147483647 - 1)); }
t_i32 w_or_ones(t_i32 n, t_i32 d) { return n / (d | 1); }
t_i32 w_or_two(t_i32 n, t_i32 d) { return n / (d | -2); }
t_i32 w_or_both(t_i32 n, t_i32 d) { return ((n < 0) && (d < 0)) ? -(n | d) : 0; }
/* a - b after a comparison */
t_i32 r_span(t_i32 n, t_i32 a, t_i32 b) { if ((a < 0) || (b <= a)) { return 0; } return n / (b - a); }
t_i32 r_span_len(t_i32 n, t_i32 a, t_i32 b) { t_i32 len; if (a >= b) { return 0; } len = b - a; return n / len; }
t_i32 w_span_ne(t_i32 n, t_i32 a, t_i32 b) { if (b == a) { return 0; } return n / (b - a); }
t_i32 w_span_turned(t_i32 n, t_i32 a, t_i32 b) { if (b <= a) { return 0; } return n / (a - b); }
t_i32 r_span_turned(t_i32 n, t_i32 a, t_i32 b) { if (b < a) { return 0; } return -(b - a); }
t_i32 w_span_moved(t_i32 n, t_i32 a, t_i32 b) { if (b <= a) { return 0; } a = other(); return (b != a) ? (n / (b - a)) : 0; }
t_i32 w_span_unsigned(t_i32 n, t_i32 a, t_i32 b) { if ((t_u32)b <= (t_u32)a) { return 0; } return n / (b - a); }
t_i32 w_span_long(t_i32 n, t_u32 a, t_u32 b) { if (b <= a) { return 0; } return n / (t_i32)(b - a); }
/* copies */
t_i32 r_copy_later(t_i32 n) { t_i32 saved = n; if (n < -5) { return 0; } return -saved; }
t_i32 r_copy_staged(t_i32 n) { t_i32 seen; seen = n; if (seen < 0) { return 0; } return -n; }
t_i32 r_copy_staged2(t_i32 n) { t_i32 seen; seen = n; if (n < 0) { return 0; } return -seen; }
t_i32 w_copy_twice(t_i32 n, t_i32 m) { t_i32 seen; seen = n; if (m > 0) { seen = m; } if (seen < 0) { return 0; } return -n; }
t_i32 w_copy_moved(t_i32 n) { t_i32 seen; seen = n; n = other(); if (seen < 0) { return 0; } return -n; }
t_i32 w_copy_step(t_i32 n) { t_i32 seen; seen = n; seen++; if (seen < 0) { return 0; } return -n; }
t_i32 w_copy_plus(t_i32 n) { t_i32 seen; seen = n; seen += 1; if (seen < 0) { return 0; } return -n; }
static void put(t_i32 *p) { *p = other(); }
t_i32 w_copy_shown_fix(t_i32 n) { t_i32 seen; seen = n; put(&seen); if (seen < 0) { return 0; } return -n; }
t_i32 w_copy_init(t_i32 n) { t_i32 seen = 5; seen = n; if (seen > 4) { return 0; } return -n; }
t_i32 w_copy_branch(t_i32 n, t_i32 k) { t_i32 seen = 5; if (k > 0) { seen = n; } if (seen < 0) { return 0; } return -n; }
t_i32 w_copy_static(t_i32 n, t_i32 k) { static t_i32 seen; if (k > 0) { seen = n; } if (seen < 0) { return 0; } return -n; }
t_i32 w_copy_self_fix(t_i32 n) { t_i32 a = n, b; b = a; a = other(); if (b < 0) { return 0; } return -a; }
/* two elements */
t_i32 r_slots(t_i32 n, t_i32 d) { t_i32 a[2]; a[0] = d; if (a[0] <= 0) { return 0; } a[1] = n; return n / a[0]; }
t_i32 w_slots_same(t_i32 n, t_i32 d) { t_i32 a[2]; a[0] = d; a[1] = 1; if (a[0] <= 0) { return 0; } a[0] = n; return (a[0] != 0) ? (n / a[0]) : a[1]; }
t_i32 w_slots_any(t_i32 n, t_i32 d, t_u32 i) { t_i32 a[2]; a[0] = d; a[1] = 1; if (a[0] <= 0) { return 0; } a[i & 1U] = n; return (a[0] != 0) ? (n / a[0]) : a[1]; }
t_i32 r_slots_param(t_i32 *a, t_i32 n) { if (a[0] <= 0) { return 0; } a[1] = n; return n / a[0]; }
t_i32 w_slots_other(t_i32 *a, t_i32 *b, t_i32 n) { if (a[0] <= 0) { return 0; } b[1] = n; return (a[0] != 0) ? (n / a[0]) : 0; }
t_i32 w_slots_next(t_i32 *a, t_i32 n) { if (a[0] <= 0) { return 0; } a++; a[1] = n; return (a[0] != 0) ? (n / a[0]) : 0; }
t_i32 r_slots_star(t_i32 *a, t_i32 n) { if (*a <= 0) { return 0; } a[1] = n; return n / *a; }
t_i32 w_slots_star(t_i32 *a, t_i32 n) { if (a[1] <= 0) { return 0; } a++; *a = n; return (a[0] != 0) ? (n / a[0]) : 0; }
t_i32 w_slots_two(t_i32 a[2][2], t_i32 n) { if (a[0][1] <= 0) { return 0; } (*a)[1] = n; return (a[0][1] != 0) ? (n / a[0][1]) : 0; }
/* a truth behind a cast */
t_i32 r_flag_cast(t_i32 n, t_i32 d) { const t_bool ok = (t_bool)(d > 0); return (ok != T_FALSE) ? (n / d) : 0; }
t_i32 r_flag_cast2(t_i32 n) { t_u8 bad = (t_u8)(n < -7); return (bad != 0U) ? 0 : -n; }
t_i32 w_flag_cast(t_i32 n, t_i32 d) { const t_bool ok = (t_bool)(d != 0); return (ok != T_FALSE) ? (n / d) : 0; }
t_i32 w_flag_cast2(t_i32 n) { t_u8 bad = (t_u8)(n < -7); return (bad != 0U) ? -n : 0; }
t_i32 w_copy_loop_fix(t_i32 n) { t_i32 seen, i, s = 0; for (i = 0; i < 3; i++) { const t_i32 k = other(); if ((i > 0) && (seen > 0)) { s += (k != 0) ? (n / k) : 0; } seen = k; } return s; }
t_i32 r_copy_loop_fix(t_i32 n, t_i32 d) { t_i32 seen, i, s = 0; for (i = 0; i < 3; i++) { seen = d; if (seen > 0) { s ^= n / d; } } return s; }
t_i32 w_lit_type(t_i32 n, t_i32 b) { if ((b - 1U) > 5U) { return n / (b - 1); } return 0; }
t_i32 w_lit_and(t_i32 n, t_i32 b) { if ((b | 0U) > 5U) { return ((b | 0) != 0) ? (n / (b | 0)) : 0; } return 0; }
t_i32 w_slots_first(t_i32 *a, t_i32 n) { if (a[0] <= 0) { return 0; } *a = n; return (a[0] != 0) ? (n / a[0]) : 0; }
t_i32 w_slots_cast(t_i32 *a, t_i32 n) { if (a[1] <= 0) { return 0; } ((t_i32 *)(a + 1))[0] = n; return (a[1] != 0) ? (n / a[1]) : 0; }
t_i32 w_slots_bytes(t_i32 *a, t_i32 n) { t_u8 *b = (t_u8 *)a; if (a[1] <= 0) { return 0; } b[4] = 0U; b[7] = 255U; return (a[1] != 0) ? (n / a[1]) : 0; }
`

// divC99 has what C99 brought, a label that only C takes, and constant structs with a gap.
const divC99 = `#include <stdlib.h>
#include <inttypes.h>
#include <stdbool.h>
#include <limits.h>
#include "tartarus.h"
typedef struct { int32_t v : 9; int32_t w; } bits_t;
t_i32 other(void);
int64_t w_i64(int64_t n, int64_t d) { return (d != 0) ? (n / d) : 0; }
int64_t w_i64_rem(int64_t n, int64_t d) { return (d != 0) ? (n % d) : 0; }
int64_t r_i64(int64_t n, int64_t d) { if ((d == 0) || ((d == -1) && (n == INT64_MIN))) { return 0; } return n / d; }
int64_t r_i64_from(int32_t n) { return -(int64_t)n; }
int64_t r_i64_div(int32_t n, int32_t d) { return (d != 0) ? ((int64_t)n / (int64_t)d) : 0; }
int64_t w_i64_late(int32_t n) { return (int64_t)(-n); }
long long w_llabs(long long n) { return llabs(n); }
long long r_llabs(long long n) { return (n > LLONG_MIN) ? llabs(n) : 0LL; }
long long r_llabs_wide(int32_t n) { return llabs((long long)n); }
intmax_t w_imaxabs(intmax_t n) { return imaxabs(n); }
intmax_t r_imaxabs(intmax_t n) { return (n != INTMAX_MIN) ? imaxabs(n) : 0; }
long long w_lldiv(long long n, long long d) { return (d != 0) ? lldiv(n, d).quot : 0; }
intmax_t w_imaxdiv(intmax_t n, intmax_t d) { return (d != 0) ? imaxdiv(n, d).rem : 0; }
intmax_t r_imaxdiv(intmax_t n, intmax_t d) { return (d > 0) ? imaxdiv(n, d).rem : 0; }
int32_t r_bit_field(bits_t b) { return -b.v; }
int32_t w_bit_field(bits_t b) { return -b.w; }
int32_t w_for_decl(int32_t n) { int32_t s = 0; for (int32_t d = -2; d < 3; ++d) { if (d != 0) { s = n / d; } } return s; }
int32_t r_for_decl(int32_t n) { int32_t s = 0; for (int32_t d = 1; d < 3; ++d) { s = n / d; } return s; }
int32_t r_bool(int32_t n, bool k) { return -(int32_t)k * (n % 5); }
int32_t w_vla(int32_t n, int32_t d) { return (d != 0) ? (int32_t)sizeof(char[(n / d) + 1]) : 0; } /*@v*/
int32_t r_array(int32_t n, int32_t k) { const int32_t by[] = { [3] = 5, [0] = 1, [1] = 2, [2] = 9 }; return n / by[k & 3]; }
int32_t w_array_hole(int32_t n, int32_t k) { const int32_t by[4] = { -1, [3] = 5 }; const int32_t d = by[k & 3]; return (d != 0) ? (n / d) : 0; }
int32_t w_compound(int32_t n) { const bits_t b = (bits_t){ 1, other() }; return (b.w != 0) ? (n / b.w) : 0; }
inline static int32_t w_inline(int32_t n, int32_t d) { return (d != 0) ? (n / d) : 0; }
int32_t r_inline(int32_t n) { return w_inline(n, 3); } /*@r*/
t_i32 w_label_wraps(t_i32 n, t_u32 k) { switch (k) { case -1: return -n; default: return 0; } }
t_i32 w_label_wraps2(t_i32 n, t_u32 d) { switch (d) { case -1: return n / (t_i32)d; default: return 0; } }
t_i32 r_label_wraps(t_i32 n, t_u32 d) { switch (d) { case -1: return 0; default: return (d != 0U) ? (n / (t_i32)d) : 0; } }
t_i32 w_label_long(t_i32 n, t_i32 d) { switch (d) { case 4294967295U: return n / d; default: return 0; } }
struct gap { t_i32 x; unsigned int : 4; t_i32 y; t_i32 z; };
static const struct gap k_gap = {5, -1, 7};
static const struct gap k_gaps[2] = {{5, 3, -1}, {5, 4, 7}};
t_i32 w_gap(t_i32 n) { return n / k_gap.y; }
t_i32 r_gap(t_i32 n) { return n / k_gap.z; }
t_i32 w_gaps(t_i32 n, t_u32 i) { return n / k_gaps[i % 2U].z; }
t_i32 r_gaps(t_i32 n, t_u32 i) { return n / k_gaps[i % 2U].y; }
`

// divC11 has what C11 brought.
const divC11 = `#include <stdatomic.h>
#include <stdnoreturn.h>
#include <stdlib.h>
#include "tartarus.h"
_Noreturn void stop(void);
#define ABS(x) _Generic((x), long: labs, default: abs)(x)
t_i32 w_generic(t_i32 n) { return ABS(n); }
t_i32 r_generic(t_i32 n) { return (n > -100) ? ABS(n) : 0; }
t_i32 w_atomic(t_i32 n, _Atomic t_i32 *d) { return (*d > 0) ? (n / *d) : 0; }
t_i32 r_atomic(t_i32 n, _Atomic t_i32 *d) { const t_i32 e = atomic_load(d); return (e > 0) ? (n / e) : 0; }
t_i32 r_noreturn(t_i32 n, t_i32 d) { if (d <= 0) { stop(); } return n / d; }
static void check(t_bool ok) { if (ok == T_FALSE) { stop(); } }
t_i32 r_noreturn_helper(t_i32 n, t_i32 d) { check((d > 0) ? T_TRUE : T_FALSE); return n / d; }
t_i32 r_exit(t_i32 n, t_i32 d) { if (d <= 0) { exit(1); } return n / d; }
`

// divAtomic has what an atomic number.
const divAtomic = `#include "tartarus.h"
#include <stdint.h>
typedef int mode_t32 __attribute__((mode(SI)));
t_i32 w_atomic_val(t_i32 n, _Atomic t_i32 *d) { const t_i32 e = *d; return (e != 0) ? (n / e) : 0; }
t_i32 w_atomic_n(_Atomic t_i32 *n, t_i32 d) { return (d != 0) ? (*n / d) : 0; }
t_i32 w_atomic_set(_Atomic t_i32 *n, t_i32 d) { if (d != 0) { *n /= d; } return 0; }
t_i32 w_atomic_neg(_Atomic t_i32 *n) { return -*n; }
t_i32 w_mode(mode_t32 n, mode_t32 d) { return (d != 0) ? (n / d) : 0; }
t_i32 w_atomic_twice(t_i32 n, _Atomic t_i32 *d) { return (*d > 0) ? (n / *d) : 0; }
t_i32 w_atomic_local(t_i32 n) { _Atomic t_i32 d = 5; d = n; return (d > 0) ? (n / d) : 0; }
t_i32 w_atomic_times(_Atomic t_i32 *n) { *n *= -1; return 0; }
t_i32 r_atomic_unsigned(_Atomic t_u32 *n, t_u32 d) { if (d != 0U) { *n /= d; } return 0; }
t_i32 r_atomic_by(_Atomic t_i32 *n) { *n /= 7; return 0; }
t_i32 r_atomic_wide(t_i32 a, _Atomic int64_t *b) { return (*b != 0) ? (t_i32)(a / *b) : 0; }
`

// divC23 has what C23 brought.
const divC23 = `#include <stdlib.h>
#include <stddef.h>
#include "tartarus.h"
t_i32 w_auto(t_i32 n, t_i32 d) { auto e = d; return (e != 0) ? (n / e) : 0; }
t_i32 r_auto(t_i32 n, t_i32 d) { auto e = (d > 0) ? d : 1; return n / e; }
t_i32 w_typeof(t_i32 n) { typeof(n) m = n; return -m; }
t_i32 r_constexpr(t_i32 n) { constexpr t_i32 by = 7; return n / by; }
t_i32 w_constexpr(t_i32 n) { constexpr t_i32 by = -1; return n / by; }
t_i32 w_bit_int(_BitInt(32) n) { return (t_i32)-n; }
t_i32 w_bit_int8(_BitInt(8) n) { return (t_i32)(-n); }
t_i32 r_bit_int8(_BitInt(8) n) { return -(t_i32)n; }
t_i32 r_unreachable(t_i32 n, t_i32 d) { if (d <= 0) { unreachable(); } return n / d; }
t_i32 r_nullptr(t_i32 n, const t_i32 *d) { if (d == nullptr) { return 0; } return (*d > 0) ? (n / *d) : 0; }
_BitInt(8) w_bitint(_BitInt(8) n, _BitInt(8) d) { return n / d; }
_BitInt(8) w_bitint_minus(_BitInt(8) n) { return -n; }
_BitInt(8) r_bitint(_BitInt(8) n, _BitInt(8) d) { return (d > 0) ? (n / d) : n; }
constexpr t_i32 five = 5;
t_i32 r_constexpr_day4(t_i32 n) { return n / five; }
t_i32 w_typeof_day4(t_i32 n, t_i32 d) { typeof(d) e = d; return n / e; }
t_i32 w_auto_day4(t_i32 n, t_i32 d) { auto e = d; return n / e; }
`

// divKernel has what only the kernel tier says: a pointer to one type may lead to an object of another.
const divKernel = `#include "tartarus.h"
typedef struct { t_i32 den; t_i16 low; } two_t;
t_i32 w_other_size(t_i32 n, t_i32 *d, t_i16 *s) { if (*d > 0) { *s = -1; return (*d != 0) ? (n / *d) : 0; } return 0; }
t_i32 w_other_member(t_i32 n, t_i32 *d, two_t *p) { if (*d > 0) { p->low = -1; return (*d != 0) ? (n / *d) : 0; } return 0; }
t_i32 r_other_field(t_i32 n, two_t *p, two_t *q) { if (p->den > 0) { q->low = -1; return n / p->den; } return 0; }
t_i32 r_other_local(t_i32 n, t_i32 d, t_i16 *s) { if (d > 0) { *s = -1; return n / d; } return 0; }
`

// divSameType has what every other tier with C11 says: it may not.
const divSameType = `#include "tartarus.h"
t_i32 r_other_size(t_i32 n, t_i32 *d, t_i16 *s) { if (*d > 0) { *s = -1; return n / *d; } return 0; }
`

// divGNU has what GNU C adds: statement expressions, assembly, ranges, functions that the linker can replace, cleanup.
const divGNU = `#include "tartarus.h"
#include <limits.h>
#include <setjmp.h>
#define abs_of(x) ({ typeof(x) x_ = (x); (x_ < 0) ? -x_ : x_; })
#define div_of(a, b) ({ const typeof(a) a_ = (a); const typeof(b) b_ = (b); (b_ > 0) ? (a_ / b_) : 0; })
t_i32 w_block(t_i32 n) { return abs_of(n); }
t_i32 r_block(t_i32 n, t_i32 d) { return div_of(n, d); }
t_i32 r_block_guard(t_i32 n) { return (n > -5) ? abs_of(n) : 0; }
t_i32 w_block_value(t_i32 n, t_i32 d) { const t_i32 e = ({ const t_i32 f = d; f; }); return (e != 0) ? (n / e) : 0; }
t_i32 r_block_value(t_i32 n, t_i32 d) { const t_i32 e = ({ const t_i32 f = (d > 0) ? d : 2; f; }); return n / e; }
t_i32 r_elvis(t_i32 n, t_u16 d) { return n / (t_i32)(d ?: 1U); }
t_i32 w_elvis(t_i32 n, t_i32 d) { return n / (d ?: 1); }
t_i32 r_range(t_i32 n, t_i32 d) { switch (d) { case 1 ... 9: return n / d; default: return 0; } }
t_i32 w_range(t_i32 n, t_i32 d) { switch (d) { case -9 ... -1: return n / d; default: return 0; } }
t_i32 w_asm(t_i32 n, t_i32 d) { if (d > 0) { __asm__("" : "+r"(d)); return (d != 0) ? (n / d) : 0; } return 0; }
t_i32 r_asm(t_i32 n, t_i32 d) { t_i32 k = 0; if (d > 0) { __asm__("" : "+r"(k)); return n / d; } return k; }
t_i32 w_asm_out(t_i32 n, t_i32 d) { t_i32 e = 5; __asm__("" : "=r"(e) : "r"(d)); return (e != 0) ? (n / e) : 0; }
t_i32 r_asm_in(t_i32 n, t_i32 d) { if (d > 0) { __asm__("" : : "r"(d)); return n / d; } return 0; }
t_i32 w_asm_goto_out(t_i32 n, t_i32 d) { if (d > 0) { asm goto("" : "+r"(d) : : : skip); return (d != 0) ? (n / d) : 0; } skip: return 0; }
t_i32 w_asm_goto_after(t_i32 n, t_i32 d) { (void)(d > 0); asm goto("" : : : : skip); return (d != 0) ? (n / d) : 0; skip: return n; }
t_i32 w_goto_any(t_i32 n, t_i32 d, t_i32 k) { static const void *const to[2] = { &&one, &&two }; (void)(d > 0); goto *to[k & 1]; one: return (d != 0) ? (n / d) : 0; two: return n; }
t_i32 w_asm_goto(t_i32 n, t_i32 d) { asm goto("" : : : : skip); return (d != 0) ? (n / d) : 0; skip: return 0; }
t_i32 r_expect(t_i32 n, t_i32 d) { if (__builtin_expect(d > 0, 1)) { return n / d; } return 0; }
t_i32 w_expect(t_i32 n, t_i32 d) { if (__builtin_expect(d != 0, 1)) { return n / d; } return 0; }
t_i32 w_builtin(t_i32 n) { return __builtin_abs(n); }
t_i32 r_builtin(t_i32 n) { return (n > -9) ? __builtin_abs(n) : 0; }
t_i32 w_computed(t_i32 n, t_i32 d, t_u32 k) { static const void *const to[2] = { &&one, &&two }; goto *to[k & 1U]; one: return 0; two: return (d != 0) ? (n / d) : 0; }
t_i32 r_unreachable(t_i32 n, t_i32 d) { if (d <= 0) { __builtin_unreachable(); } return n / d; }
t_i32 w_i128(__int128 n) { return (t_i32)-n; }
t_i32 r_i128(long n) { return (t_i32)-(__int128)n; }
t_i32 w_cleanup(t_i32 n, t_i32 d) { __extension__ const t_i32 e = d; return (e != 0) ? __extension__(n / e) : 0; }
t_i32 r_asm_m(t_i32 n, t_i32 d) { if (d > 0) { __asm__("" : : "m"(d)); return n / d; } return 0; }
static t_i32 pass_m(t_i32 d) { __asm__("" : : "m"(d)); return d; }
t_i32 r_asm_m_helper(t_i32 n, t_i32 d) { if (d > 0) { const t_i32 e = pass_m(d); return n / e; } return 0; }
t_i32 w_asm_m_out(t_i32 n, t_i32 d) { if (d > 0) { __asm__("" : "=m"(d)); return (d != 0) ? (n / d) : 0; } return 0; }
t_i32 w_asm_address(t_i32 n, t_i32 d) { if (d > 0) { __asm__("" : : "r"(&d) : "memory"); return (d != 0) ? (n / d) : 0; } return 0; }
t_i32 w_asm_side_effect(t_i32 n, t_i32 d) { if (d > -1) { t_i32 e; __asm__("" : "=r"(e) : "0"(--d)); return (d != 0) ? (n / d) : 0; } return 0; }
t_i32 r_asm_tied(t_i32 n, t_i32 d) { if (d > 0) { t_i32 e; __asm__("" : "=r"(e) : "0"(d)); return n / d + (e & 0); } return 0; }
t_i32 r_asm_mem(t_i32 n, t_i32 d) { if (d > 0) { __asm__("" : : "r"(d) : "memory"); return n / d; } return 0; }
t_i32 r_asm_m_read(t_i32 n, t_i32 d) { if (d > 0) { __asm__("" : : "m"(d)); return n / d; } return 0; }
t_i32 w_asm_plus(t_i32 n, t_i32 d) { if (d > 0) { __asm__("" : "+m"(d)); return (d != 0) ? (n / d) : 0; } return 0; }
int r_band(int n) { switch (n) { case INT_MIN ... -1: return 0; default: return -n; } }
int w_band_short(int n) { switch (n) { case INT_MIN + 1 ... -1: return 0; default: return -n; } }
int r_band_div(int n, int d) { switch (d) { case -3 ... 0: return 0; default: return n / d; } }
int w_band_div(int n, int d) { switch (d) { case -9 ... -2: return 0; case 0: return 0; default: return n / d; } }
int r_band_two(int n) { switch (n) { case -4 ... -1: return 0; case INT_MIN ... -5: return 0; default: return -n; } }
int r_bits(unsigned bits) { return -__builtin_popcount(bits); }
int r_bits_clz(unsigned long bits) { return bits ? -__builtin_clzl(bits) : 0; }
int w_bits_div(int n, unsigned bits) { return n / (__builtin_popcount(bits) - 1); }
int w_bits_ffs(int n, int v) { return n / (__builtin_ffs(v) - 1); }
typedef unsigned __int128 u128;
typedef __int128 i128;
int w_label128(int n, u128 u) { switch (u) { case ((u128)1 << 65) - 1: return n / (int)u; default: return 0; } }
int w_label128_big(int n, u128 u) { switch (u) { case ~(u128)0: return n / (int)u; default: return 0; } }
int w_equal128(int n, u128 u) { if (u == ~(u128)0) { return n / (int)u; } return 0; }
int w_equal128_mid(int n, u128 u) { if (u == ((u128)1 << 122) - 1) { return n / (int)u; } return 0; }
int w_label128_minus(int n, i128 u) { switch (u) { case -1: return n / (int)u; default: return 0; } }
int r_label128(int n, i128 u) { switch (u) { case 7: return n / (int)u; default: return 0; } }
t_i32 w_range_edge(t_i32 n, t_i32 d) { switch (d) { case -2147483647 - 1 ... -2: return 0; default: return n / d; } }
t_i32 r_range_edge(t_i32 n, t_i32 d) { switch (d) { case -2147483647 - 1 ... -1: return 0; default: return d != 0 ? n / d : 0; } }
__attribute__((weak)) t_bool weak_ok(t_i32 d) { return (d > 0) ? T_TRUE : T_FALSE; }
__attribute__((weak)) void weak_die(void) { for (;;) { } }
t_bool pragma_ok(t_i32 d);
#pragma weak pragma_ok
t_bool pragma_ok(t_i32 d) { return (d > 0) ? T_TRUE : T_FALSE; }
static t_i32 g;
static jmp_buf where;
static void jump(void) { longjmp(where, 1); }
t_i32 w_weak_ok(t_i32 n, t_i32 d) { return weak_ok(d) ? (n / d) : 0; }
t_i32 w_weak_die(t_i32 n, t_i32 d) { if (d == -1) { weak_die(); } return n / d; }
t_i32 w_pragma_ok(t_i32 n, t_i32 d) { return pragma_ok(d) ? (n / d) : 0; }
t_i32 w_setjmp(t_i32 n) { g = 5; if (setjmp(where) == 0) { g = -1; longjmp(where, 1); } return n / g; }
t_i32 w_setjmp_help(t_i32 n) { g = 5; if (setjmp(where) == 0) { g = -1; jump(); } return n / g; }
t_i32 r_jump(t_i32 n, t_i32 d) { if ((d == 0) || (d == -1)) { jump(); } return n / d; }
static void wipe(const t_i32 *v) { g = *v; }
static void minus(t_i32 *const *v) { **v = -1; }
t_i32 w_cleanup_cleanup(t_i32 n, t_i32 v) { { __attribute__((cleanup(wipe))) t_i32 a = v; if (g <= 0) { return 0; } a = n; } return n / g; }
t_i32 w_cleanup_local(t_i32 n, t_i32 d) { t_i32 e = d; { __attribute__((cleanup(minus))) t_i32 *a = &e; if (e <= 0) { return 0; } } return n / e; }
t_i32 w_asm_out_day3(t_i32 n, t_i32 d) { t_i32 e = d; if (e <= 0) { return 0; } __asm__("" : "+r"(e)); return n / e; }
t_i32 w_asm_only(t_i32 n) { t_i32 e = 5; __asm__("" : "=r"(e)); return n / e; }
t_i32 w_stmt_expr(t_i32 n, t_i32 d) { return n / ({ t_i32 k = d; k; }); }
t_i32 r_stmt_expr(t_i32 n, t_i32 d) { return n / ({ t_i32 k = d; if (k <= 0) { k = 1; } k; }); }
t_i32 w_overflow(t_i32 n, t_i32 a, t_i32 b) { t_i32 d = 5; (void)__builtin_add_overflow(a, b, &d); return n / d; }
t_i32 w_elvis_day3(t_i32 n, t_i32 d) { return n / (d ?: 1); }
t_i32 r_elvis_day3(t_i32 n, t_u8 d) { return n / (d ?: 1); }
`

// divCxx has what C++ brings.
const divCxx = `#include <algorithm>
#include <array>
#include <cinttypes>
#include <cstdint>
#include <cstdlib>
#include <functional>
#include <limits>
#include <numeric>
#include <optional>
#include <utility>
#include <vector>
#include "tartarus.h"
#include <type_traits>
#include <map>
#include <tuple>
using i32 = std::int32_t;
i32 other();
i32 w_std_abs(i32 n) { return std::abs(n); }
i32 r_std_abs(i32 n) { return (n > std::numeric_limits<i32>::min()) ? std::abs(n) : 0; }
long w_std_abs_long(long n) { return std::abs(n); }
long r_std_abs_long(long n) { return (n != std::numeric_limits<long>::min()) ? std::abs(n) : 0L; }
double r_std_abs_double(double n) { return std::abs(n); }
i32 w_std_div(i32 n, i32 d) { return (d != 0) ? std::div(n, d).quot : 0; }
i32 r_std_div(i32 n, i32 d) { return (d > 0) ? std::div(n, d).quot : 0; }
std::intmax_t w_std_imaxabs(std::intmax_t n) { return std::imaxabs(n); }
struct num { i32 v; }; constexpr num operator/(num a, num b) { return (b.v != 0) ? num{ a.v / b.v } : num{ 0 }; } /*@w*/
i32 r_operator_use(i32 n, i32 d) { return (num{ n } / num{ d }).v; }
struct safe { i32 v; }; constexpr safe operator/(safe a, safe b) { return (b.v > 0) ? safe{ a.v / b.v } : safe{ 0 }; } /*@r*/
i32 r_operator_safe(i32 n, i32 d) { return (safe{ n } / safe{ d }).v; }
struct minus { i32 v; constexpr minus operator-() const { return minus{ -v }; } }; /*@w*/
template <typename T> constexpr T quotient(T a, T b) { return (b != 0) ? (a / b) : T{}; } /*@w*/
i32 r_template_use(i32 n, i32 d) { return quotient(n, d) + static_cast<i32>(quotient(static_cast<unsigned>(n), 3U)); }
template <typename T> constexpr T part(T a, T b) { return (b != 0) ? (a / b) : T{}; } /*@r*/
unsigned r_template_unsigned(unsigned n, unsigned d) { return part(n, d); }
template <i32 D> constexpr i32 by(i32 n) { return n / D; } /*@w*/
i32 r_template_value(i32 n) { return by<-1>(n) + by<4>(n); }
template <i32 D> constexpr i32 over(i32 n) { return n / D; } /*@r*/
i32 r_template_value2(i32 n) { return over<9>(n) + over<4>(n); }
i32 w_lambda(i32 n, i32 d) { const auto f = [](i32 a, i32 b) { return (b != 0) ? (a / b) : 0; }; return f(n, d); }
i32 r_lambda(i32 n, i32 d) { const auto f = [](i32 a, i32 b) { return (b > 0) ? (a / b) : 0; }; return f(n, d); }
i32 w_lambda_ref(i32 n, i32 d) { const auto f = [&d]() { d = other(); }; if (d > 0) { f(); return (d != 0) ? (n / d) : 0; } return 0; }
i32 w_reference(i32 n, i32 d) { i32 &r = d; if (d > 0) { r = other(); return (d != 0) ? (n / d) : 0; } return 0; }
i32 r_reference(i32 n, const i32 &d) { return (d > 0) ? (n / d) : 0; }
i32 w_swap(i32 n, i32 d) { if (d > 0) { std::swap(n, d); return (d != 0) ? (n / d) : 0; } return 0; }
i32 r_max(i32 n, i32 d) { return n / std::max(d, 1); }
i32 w_max(i32 n, i32 d) { return n / std::max(d, -1); }
i32 r_clamp(i32 n) { return -std::clamp(n, -100, 100); }
i32 w_min(i32 n) { return -std::min(n, 5); }
i32 w_gcd(i32 a, i32 b) { return std::gcd(a, b); }
i32 r_gcd(i32 a, i32 b) { return ((a > 0) && (b > 0)) ? std::gcd(a, b) : 1; }
unsigned r_gcd_unsigned(unsigned a, unsigned b) { return std::gcd(a, b); }
i32 w_divides(i32 n, i32 d) { return (d != 0) ? std::divides<i32>{}(n, d) : 0; }
i32 w_modulus(i32 n, i32 d) { return (d != 0) ? std::modulus<i32>{}(n, d) : 0; }
i32 w_negate(i32 n) { return std::negate<i32>{}(n); }
i32 r_divides(i32 n, i32 d) { return (d > 0) ? std::divides<i32>{}(n, d) : 0; }
i32 w_divides_any(i32 n, i32 d) { return (d != 0) ? std::divides<>{}(n, d) : 0; }
i32 w_try(i32 n, i32 d) { try { if (d <= 0) { return 0; } d = other(); throw 1; } catch (int) { return (d != 0) ? (n / d) : 0; } }
i32 r_throw(i32 n, i32 d) { if (d <= 0) { throw 1; } return n / d; }
static i32 checked(i32 d) { if (d <= 0) { throw 1; } return d; }
i32 r_throw_helper(i32 n, i32 d) { return n / checked(d); }
i32 r_throw_helper2(i32 n, i32 d) { checked(d); return n / d; }
struct pair { i32 a; i32 b; };
i32 w_binding(pair p) { const auto [a, b] = p; return (b != 0) ? (a / b) : 0; }
i32 w_range_for(i32 n, const std::vector<i32> &v) { i32 s = 0; for (const i32 d : v) { if (d != 0) { s = n / d; } } return s; }
i32 r_range_for(i32 n, const std::vector<i32> &v) { i32 s = 0; for (const i32 d : v) { if (d > 0) { s = n / d; } } return s; }
i32 r_size(i32 n, const std::array<i32, 4> &v) { return n / static_cast<i32>(v.size()); }
class ratio { public: ratio(i32 n, i32 d) : n_(n), d_((d != 0) ? d : 1), q_(n / ((d != 0) ? d : 1)) {} i32 w_get() const { return n_ / d_ + q_; } private: i32 n_; i32 d_; i32 q_; }; /*@w2*/
class held { public: explicit held(i32 n) : n_(n) {} i32 get(i32 d) const { return (d > 0) ? (n_ / d) : 0; } i32 r_get(i32 d) const { return get(d); } private: i32 n_; };
struct init { i32 n = 5; i32 m = -other(); }; /*@w*/
static i32 g_start = -other(); /*@w*/
i32 w_default(i32 n = -other()); /*@w*/
constexpr i32 kStep = 4; i32 r_constexpr(i32 n) { return n / kStep; }
i32 r_limits(i32 n, i32 d) { if ((d == 0) || ((d == -1) && (n == std::numeric_limits<i32>::min()))) { return 0; } return n / d; }
i32 r_if_init(i32 n) { if (const i32 d = other(); d > 0) { return n / d; } return 0; }
i32 w_if_init(i32 n) { if (const i32 d = other(); d != 0) { return n / d; } return 0; }
i32 r_optional(i32 n, std::optional<i32> d) { const i32 e = d.value_or(1); return (e > 0) ? (n / e) : 0; }
i32 w_optional(i32 n, std::optional<i32> d) { return (*d != 0) ? (n / *d) : 0; }
enum class step : i32 { back = -1, on = 1 };
i32 w_enum(i32 n, step s) { return (static_cast<i32>(s) != 0) ? (n / static_cast<i32>(s)) : 0; }
i32 r_enum(i32 n) { return n / static_cast<i32>(step::on); }
i32 r_unevaluated(i32 n, i32 d) { using t = decltype(n / d); return static_cast<t>(noexcept(n / d)); }
template <typename T> T w_if_constexpr(T n) { if constexpr (std::is_signed_v<T>) { return -n; } else { return n; } }
i32 r_if_constexpr_use(i32 n) { return w_if_constexpr(n); } /*@r*/
template <typename T> T size_of(T n) { if constexpr (std::is_signed_v<T>) { return -n; } else { return n; } } /*@r*/
unsigned r_if_constexpr_unsigned(unsigned n) { return size_of(n); }
t_i32 other();
t_i32 w_default_const(t_i32 n, const t_i32 d = 5) { return n / d; }
t_i32 w_ref_init(t_i32 n, t_i32 d) { t_i32 &r = d; if (d > 0) { r = other(); return (d != 0) ? (n / d) : 0; } return 0; }
t_i32 r_default_const(t_i32 n, const t_i32 d = 5) { return (d > 0) ? (n / d) : 0; }
struct S { const t_i32 k = 3; t_i32 r_member(t_i32 n) const { return (k > 0) ? (n / k) : 0; }
 t_i32 w_member(t_i32 n) const { return (k != 0) ? (n / k) : 0; } };
using i32 = t_i32;
i32 w_loop_reference(i32 n, const std::vector<i32> &v) { i32 s = 0; bool first = true; for (const i32 &d : v) { if (first) { if (d <= 0) { return 0; } first = false; } if (d != 0) { s = n / d; } } return s; }
i32 w_loop_reference2(i32 n, const i32 (&v)[4]) { i32 s = 0; bool first = true; for (const i32 &d : v) { if (first) { if (d <= 0) { return 0; } first = false; } if (d != 0) { s = n / d; } } return s; }
i32 r_loop_reference(i32 n, const std::vector<i32> &v) { i32 s = 0; for (const i32 &d : v) { if (d > 0) { s = n / d; } } return s; }
i32 w_consteval_if(i32 n, i32 d) { if (n > 5) { return 0; } return (d != 0) ? (n / d) : 0; }
i32 w_conditional_place(i32 n, i32 d, bool k) { i32 e = 1; if (d > 0) { (k ? d : e) = other(); return (d != 0) ? (n / d) : 0; } return e; }
struct box { i32 d; void set() { d = other(); } i32 w_get_stalecxx(i32 n) { if (d > 0) { set(); return (d != 0) ? (n / d) : 0; } return 0; } i32 r_get(i32 n) const { return (d > 0) ? (n / d) : 0; } };
i32 w_member_call(i32 n, box b) { if (b.d > 0) { b.set(); return (b.d != 0) ? (n / b.d) : 0; } return 0; }
i32 w_increment_reference(i32 n, i32 d) { i32 &r = ++d; if (d > 0) { r = other(); return (d != 0) ? (n / d) : 0; } return 0; }
i32 r_new(i32 n, i32 d) { if (d <= 0) { return 0; } auto *p = new i32(5); const i32 q = n / d + *p; delete p; return q; }
i32 r_typeid(i32 n, i32 d) { return static_cast<i32>(sizeof(decltype(n % d))) + static_cast<i32>(noexcept(n / d)); }
t_i32 w_cap_init(t_i32 n, t_i32 d) { if (d > 0) { auto f = [x = (d = -1)]() { (void)x; }; (void)f; return (d != 0) ? (n / d) : 0; } return 0; }
t_i32 w_bool_copy(t_i32 n, t_i32 d) { const bool b = d; if (b) { return n / d; } return 0; }
t_i32 w_cap_copy(t_i32 n, t_i32 d) { const t_i32 e = d; auto f = [&d]() { d = other(); }; f(); if (e > 0) { return (d != 0) ? (n / d) : 0; } return 0; }
t_i32 w_cap_all(t_i32 n, t_i32 d) { const t_i32 e = d; auto f = [&]() { d = other(); }; f(); if (e > 0) { return (d != 0) ? (n / d) : 0; } return 0; }
t_i32 w_cap_init_copy(t_i32 n, t_i32 d) { const t_i32 e = d; auto f = [x = (d = -1)]() { return x; }; (void)f; if (e > 0) { return (d != 0) ? (n / d) : 0; } return 0; }
t_i32 w_cap_count(t_i32 n, t_i32 d) { const t_i32 e = d; auto f = [x = --d]() { return x; }; (void)f; if (e > 0) { return (d != 0) ? (n / d) : 0; } return 0; }
struct Reading { int value; int other; };
struct Bits { int low : 3; int rest; };
int other();
void show(const Reading &r); void take(int &x);
Reading next();
std::pair<int, int> both();
int r_bind(Reading p) { auto [x, y] = p; return x > 0 ? -x : y; }
int w_bind(Reading p) { auto [x, y] = p; return x != 0 ? -x : y; }
int w_bind_other(Reading p) { auto [x, y] = p; return y > 0 ? -x : y; }
int r_bind_const(int n) { const auto [x, y] = next(); return x > 0 ? n / x : y; }
int w_bind_set(Reading p, int n) { auto [x, y] = p; if (x > 0) { x = other(); return x != 0 ? n / x : y; } return 0; }
int r_bind_set(Reading p, int n) { auto [x, y] = p; if (x > 0) { y = other(); return n / x + y; } return 0; }
int w_bind_ref(Reading &p, int n) { auto &[x, y] = p; if (x > 0) { p.value = other(); return x != 0 ? n / x : y; } return 0; }
int r_bind_ref(Reading &p, int n) { auto &[x, y] = p; if (x > 0) { return n / x; } return y; }
int w_bind_shown(Reading p, int n) { auto [x, y] = p; if (x > 0) { take(x); return x != 0 ? n / x : y; } return 0; }
int w_bind_copy(Reading p, int n) { auto [x, y] = p; const int e = x; x = 5; if (x > 0) { return e != 0 ? n / e : y; } return 0; }
int w_bind_copy2(Reading p, int n) { auto [x, y] = p; const int e = x; x = other(); if (e > 0) { return x != 0 ? n / x : y; } return 0; }
int w_bind_loop(int n) { int s = 0; for (int i = 0; i < 3; ++i) { auto [x, y] = next(); if (i > 0) { s += x != 0 ? n / x : y; } if (x < 0) { return 0; } } return s; }
int r_bind_pair(int n) { auto [x, y] = both(); return x > 0 ? n / x : y; }
int w_bind_pair(int n) { auto [x, y] = both(); return x != 0 ? n / x : y; }
int w_bind_pair_loop(int n) { int s = 0; for (int i = 0; i < 3; ++i) { auto [x, y] = both(); if (i > 0) { s += x != 0 ? n / x : y; } if (x < 0) { return 0; } } return s; }
int r_bind_map(const std::map<int, int> &m, int n) { int s = 0; for (const auto &[k, v] : m) { if (v > 0) { s ^= n / v; } s ^= k; } return s; }
int w_bind_map(const std::map<int, int> &m, int n) { int s = 0; for (const auto &[k, v] : m) { if (k > 0) { s ^= v != 0 ? n / v : 0; } } return s; }
int w_bind_map_kept(const std::map<int, int> &m, int n) { int s = 0; bool ok = false; for (const auto &[k, v] : m) { if (ok) { s ^= v != 0 ? n / v : 0; } ok = v > 0 && k > 0; if (!ok) { return s; } } return s; }
int r_bind_array(int n) { int a[2] = {other(), other()}; auto [x, y] = a; return x > 0 ? n / x : y; }
int w_bind_array(int n) { int a[2] = {other(), other()}; auto &[x, y] = a; if (x > 0) { a[0] = other(); return x != 0 ? n / x : y; } return 0; }
int r_bind_bits(Bits b) { auto [x, y] = b; return y != 0 ? -x : 0; }
int w_bind_tie(int n) { int x = 1, y = 1; std::tie(x, y) = both(); return x != 0 ? n / x : y; }
long long r_gcd_wide(int n) { return std::gcd(n, 60LL); }
int w_gcd_fixcxx(int n) { return std::gcd(n, 60); }
long long w_gcd_long(long long n) { return std::gcd(n, 60); }
long long r_lcm_wide(int n, long long m) { return m > 0 ? std::lcm(n, m) : 0; }
int w_caught(int n) { try { (void)other(); } catch (int e) { if (e < 0) { return 0; } e = n; return -e; } return 0; }
int w_caught_first(int n) { int s = 0; try { (void)other(); } catch (int e) { if (n < 0) { s = e != 0 ? n / e : 0; } e = n; s += e; } return s; }
`

// divObjects has what the objects of C++ bring: members that are references, and a constructor that tells others where its object is.
const divObjects = `#include <array>
#include <tuple>
#include <utility>
#include <optional>
#include <string>
#include <vector>
int other();
struct Lent { int &r; int b; };
struct Two { int a; int b; };
int w_tuple_ref(int n, std::pair<int, int> &p) { auto &[x, y] = p; if (x > 0) { p.first = -1; return x != 0 ? n / x : y; } return 0; }
int w_tuple_move(int n, std::pair<int, int> &p) { auto &&[x, y] = p; if (x > 0) { p.first = other(); return x != 0 ? n / x : y; } return 0; }
int w_tuple_array(int n, std::array<int, 2> &p) { auto &[x, y] = p; if (x > 0) { p[0] = -1; return x != 0 ? n / x : y; } return 0; }
int w_tuple_three(int n, std::tuple<int, int, int> &p) { auto &[x, y, z] = p; if (x > 0) { std::get<0>(p) = -1; return x != 0 ? n / x : y + z; } return 0; }
int w_tuple_set(int n, std::pair<int, int> p) { auto [x, y] = p; if (x > 0) { x = other(); return x != 0 ? n / x : y; } return 0; }
int w_lent_bound(int n, int d) { Lent s{d, 0}; auto [x, y] = s; if (x > 0) { d = -1; return x != 0 ? n / x : y; } return 0; }
int w_lent_member(int n, int d) { Lent s{d, 0}; if (s.r > 0) { d = -1; return s.r != 0 ? n / s.r : s.b; } return 0; }
int w_lent_back(int n, int d) { Lent s{d, 0}; if (d > 0) { s.r = -1; return d != 0 ? n / d : s.b; } return 0; }
int w_lent_field(int n) { Two q{5, 5}; Lent s{q.b, 0}; if (s.r > 0) { q.b = other(); return s.r != 0 ? n / s.r : s.b; } return 0; }
int w_lent_field_back(int n) { Two q{5, 5}; Lent s{q.b, 0}; if (q.b > 0) { s.r = other(); return q.b != 0 ? n / q.b : s.b; } return 0; }
int r_lent(int n, int d) { Lent s{d, 0}; if (s.r > 0) { return n / s.r; } return s.b; }
int r_row_types(const int *a, int n) { if (a[0] > 0) { return n / a[0U]; } return *a > 0 ? n / a[0UL] : 0; }
struct Keep { int &r; int b; Two &t;
    int w_this_param(int n, int &d) { if (r > 0) { d = -1; return r != 0 ? n / r : b; } return 0; }
    int w_this_field(int n) { if (r > 0) { b = -1; return r != 0 ? n / r : 0; } return 0; }
    int w_this_back(int n) { if (b > 0) { r = -1; return b != 0 ? n / b : 0; } return 0; }
    int w_this_deep(int n, Two &q) { if (t.a > 0) { q.a = -1; return t.a != 0 ? n / t.a : 0; } return 0; }
    int r_this_deep(int n, Two &q) { if (t.a > 0) { q.b = -1; return n / t.a; } return 0; }
    int r_this(int n) { if (r > 0) { return n / r; } return b; }
};
int w_lent_loop(int n, const int *a, int c) { int out = 0; for (int i = 0; i < c; ++i) { int d = a[i]; Lent s{d, 0}; if (out > 0) { out = s.r != 0 ? n / s.r : 0; } if (s.r > 0) { out = 1; } else { out = 0; } } return out; }
int w_lent_loop_kept(int n, int d, int e) { int out = 0; bool good = false; for (int i = 0; i < 2; ++i) { Lent s{i == 0 ? d : e, 0}; if (i == 0) { good = s.r > 0; } else if (good) { out = s.r != 0 ? n / s.r : 0; } } return out; }
int w_lent_arrow(int n, Lent *s, int &d) { if (s->r > 0) { d = -1; return s->r != 0 ? n / s->r : 0; } return 0; }
int w_lent_arrow_call(int n, Lent *s) { if (s->r > 0) { other(); return s->r != 0 ? n / s->r : 0; } return 0; }
int w_lent_table(int n, int d) { Lent s[2] = {{d, 0}, {d, 1}}; if (s[0].r > 0) { s[1].r = -1; return s[0].r != 0 ? n / s[0].r : 0; } return 0; }
int r_lent_table(int n, int d) { Lent s[2] = {{d, 0}, {d, 1}}; if (s[0].r > 0) { return n / s[0].r; } return 0; }
int w_lent_const(int n, int d) { const Lent s{d, 0}; if (s.r > 0) { d = -1; return s.r != 0 ? n / s.r : 0; } return 0; }
int w_lent_const_write(int n, int d) { const Lent s{d, 0}; if (s.r > 0) { s.r = other(); return s.r != 0 ? n / s.r : 0; } return 0; }
int w_rows_unsigned(int *a, int n) { if (a[0] > 0) { a[0U] = -1; return a[0] != 0 ? n / a[0] : 0; } return 0; }
int w_rows_other(int *a, int n) { if (a[0U] > 0) { return a[1U] != 0 ? n / a[1] : 0; } return 0; }
struct Base { int &r; };
struct Derived : Base { Derived(int &x) : Base{x} {} };
struct Self { int a; int &r; Self(int x) : a(x), r(a) {} };
struct SelfInit { int a; int &r = a; };
struct SelfPtr { int a; int *p = &a; };
struct Told { int a; static Told *last; Told(int x) : a(x) { last = this; } };
struct Body { int a; int *p; Body(int x) : a(x), p(nullptr) { p = &a; } };
struct Holds { Told t; int b; };
struct Heir : Told { int b; Heir(int x) : Told(x), b(x) {} };
struct Hidden { int a; Hidden(int x); };
struct Plain { int a; int b; Plain(int x, int y) : a(x), b(y) { if (b < 0) { b = 0; } } };
Told made(int x);
int w_base_loop(int n, const int *a, int c) { int out = 0; for (int i = 0; i < c; ++i) { int d = a[i]; Derived s(d); if (out > 0) { out = s.r != 0 ? n / s.r : 0; } if (s.r > 0) { out = 1; } else { out = 0; } } return out; }
int w_self(int n) { Self s(1); if (s.r > 0) { s.a = -1; return n / s.r; } return 0; }
int w_self_back(int n) { Self s(1); if (s.a > 0) { s.r = -1; return n / s.a; } return 0; }
int w_self_init(int n) { SelfInit s{1}; if (s.a > 0) { s.r = -1; return n / s.a; } return 0; }
int w_self_ptr(int n) { SelfPtr s{1}; if (s.a > 0) { *s.p = -1; return n / s.a; } return 0; }
int w_told(int n) { Told s(1); if (s.a > 0) { Told::last->a = -1; return n / s.a; } return 0; }
int w_told_call(int n, int d) { Told s(d); if (s.a > 0) { other(); return s.a != 0 ? n / s.a : 0; } return 0; }
int w_told_made(int n, int d) { Told s = made(d); if (s.a > 0) { other(); return s.a != 0 ? n / s.a : 0; } return 0; }
int w_body(int n) { Body s(1); if (s.a > 0) { *s.p = -1; return n / s.a; } return 0; }
int w_holds(int n) { Holds s{Told(1), 2}; if (s.t.a > 0) { Told::last->a = -1; return n / s.t.a; } return 0; }
int w_heir(int n) { Heir s(1); if (s.a > 0) { Told::last->a = -1; return n / s.a; } return 0; }
int w_hidden(int n, int d) { Hidden s(d); if (s.a > 0) { other(); return s.a != 0 ? n / s.a : 0; } return 0; }
int w_told_table(int n) { Told s[2] = {Told(1), Told(2)}; if (s[1].a > 0) { Told::last->a = -1; return n / s[1].a; } return 0; }
int r_plain(int n, int d) { Plain s(d, 1); if (s.a > 0) { other(); return n / s.a; } return 0; }
int r_pair(int n, int d) { std::pair<int, int> s(d, 1); if (s.first > 0) { other(); return n / s.first; } return 0; }
int r_pair_brace(int n, int d) { std::pair<int, int> s{d, 1}; if (s.first > 0) { other(); return n / s.first; } return 0; }
int r_pair_table(int n, int d, int e) { std::pair<int, int> s[2] = {{d, 1}, {e, 2}}; if (s[1].first > 0) { other(); return n / s[1].first; } return 0; }
int w_pair(int n, int d) { std::pair<int, int> s(d, 1); if (s.first > 0) { s.first = other(); return s.first != 0 ? n / s.first : 0; } return 0; }
void learn(void *who);
struct Teller { int a; int b; static Teller *last; Teller(int x) : a(x), b(0) { last = this; } };
struct Later { int a; Later(int x); };
inline Later::Later(int x) : a(x) { learn(this); }
struct ByCall { int a; ByCall(int x) : a(x) { tell(); } void tell(); };
struct ByLambda { int a; ByLambda(int x) : a(x) { const auto f = [this] { learn(&a); }; f(); } };
struct ByMember { int a; ByMember(int x) : a(x) { learn(&a); } };
struct Made { int a; template <class T> Made(T x) : a(static_cast<int>(x)) { learn(this); } };
template <class T> struct Box { T a; int b; Box(T x) : a(x), b(1) { learn(this); } };
template <class T> struct BoxMade { T a; template <class U> BoxMade(U x) : a(static_cast<T>(x)) { reg(x); } void reg(int); void reg(long); };
template <class T> struct Calm { T a; int b; Calm(T x) : a(x), b(1) { if (b > 1) { b = 0; } } };
template <class T> struct CalmMade { T a; template <class U> CalmMade(U x) : a(static_cast<T>(x)) {} };
struct Point { int x; int y; Point() : x(0), y(0) {} Point(int a, int b) : x(a), y(b) {} int sum() const { return x + y; } };
struct Line { Point from; Point to; int width = 1; };
Teller teller(int x);
Box<int> made_box(int x);
int w_later(int n, int d) { Later s(d); if (s.a > 0) { other(); return s.a != 0 ? n / s.a : 0; } return 0; }
int w_by_call(int n, int d) { ByCall s(d); if (s.a > 0) { other(); return s.a != 0 ? n / s.a : 0; } return 0; }
int w_by_lambda(int n, int d) { ByLambda s(d); if (s.a > 0) { other(); return s.a != 0 ? n / s.a : 0; } return 0; }
int w_by_member(int n, int d) { ByMember s(d); if (s.a > 0) { other(); return s.a != 0 ? n / s.a : 0; } return 0; }
int w_made(int n, int d) { Made s(d); if (s.a > 0) { other(); return s.a != 0 ? n / s.a : 0; } return 0; }
int w_box(int n, int d) { Box<int> s(d); if (s.a > 0) { other(); return s.a != 0 ? n / s.a : 0; } return 0; }
int w_box_made(int n, int d) { Box<int> s = made_box(d); if (s.a > 0) { other(); return s.a != 0 ? n / s.a : 0; } return 0; }
int w_box_template(int n, int d) { BoxMade<int> s(d); if (s.a > 0) { other(); return s.a != 0 ? n / s.a : 0; } return 0; }
int w_param(int n, Teller s) { if (s.a > 0) { Teller::last->a = -1; return n / s.a; } return 0; }
int w_binding(int n, int d) { auto [x, y] = teller(d); if (x > 0) { Teller::last->a = -1; return n / x + y; } return 0; }
int w_caught(int n) { try { other(); } catch (Teller s) { if (s.a > 0) { other(); return s.a != 0 ? n / s.a : 0; } } return 0; }
int w_pair_of(int n, int d) { std::pair<Teller, int> s(Teller(d), 1); if (s.first.a > 0) { other(); return s.first.a != 0 ? n / s.first.a : 0; } return 0; }
int r_calm(int n, int d) { Calm<int> s(d); if (s.a > 0) { other(); return n / s.a; } return 0; }
int r_calm_made(int n, int d) { CalmMade<int> s(d); if (s.a > 0) { other(); return n / s.a; } return 0; }
int r_point(int n, Point s) { if (s.x > 0) { other(); return n / s.x; } return 0; }
int r_point_none(int n, int d) { Point s; s.x = d; if (s.x > 0) { other(); return n / s.x; } return 0; }
int r_line(int n, int d) { Line s{Point(d, 1), Point(2, 3)}; if (s.from.x > 0) { other(); return n / s.from.x; } return 0; }
int r_line_width(int n) { Line s; s.width = other(); if (s.width > 0) { other(); return n / s.width; } return 0; }
int r_array(int n, int d) { std::array<int, 3> s{d, 1, 2}; const int x = s[0]; if (x > 0) { other(); return n / x; } return 0; }
int r_const_teller(int n, int d) { const Teller s(d); if (s.a > 0) { other(); return n / s.a; } return 0; }
int r_teller_no_call(int n, int d) { Teller s(d); if (s.a > 0) { return n / s.a; } return 0; }
int r_teller_field(int n, int d) { Teller s(d); if (s.a > 0) { s.b = -1; return n / s.a; } return 0; }
struct ByHand { int a; static ByHand *last; template <class T> ByHand(T x) : a(static_cast<int>(x)) {} };
template <> inline ByHand::ByHand(int x) : a(x) { ByHand::last = this; }
template <class T> struct BoxHand { T a; int b; BoxHand(T x) : a(x), b(1) {} };
template <> inline BoxHand<int>::BoxHand(int x) : a(x), b(2) { learn(this); }
template <class T> struct BoxPart { T a; BoxPart(T x) : a(x) {} };
template <class T> struct BoxPart<T *> { int a; BoxPart(T *x) : a(*x) { learn(this); } };
struct Quiet { int a; Quiet(int x); };
inline Quiet::Quiet(int x) : a(x) {}
struct Twice { int a; int b; Twice(int x, int y) : a(x), b(y) {} Twice(int x) : Twice(x, 1) {} };
struct TwiceTold { int a; int b; TwiceTold(int x, int y) : a(x), b(y) { learn(this); } TwiceTold(int x) : TwiceTold(x, 1) {} };
struct From : TwiceTold { using TwiceTold::TwiceTold; };
struct FromQuiet : Twice { using Twice::Twice; };
int w_by_hand(int n, int d) { ByHand s(d); if (s.a > 0) { ByHand::last->a = -1; return n / s.a; } return 0; }
int w_box_hand(int n, int d) { BoxHand<int> s(d); if (s.a > 0) { other(); return s.a != 0 ? n / s.a : 0; } return 0; }
int w_box_part(int n, int *d) { BoxPart<int *> s(d); if (s.a > 0) { other(); return s.a != 0 ? n / s.a : 0; } return 0; }
int w_twice(int n, int d) { TwiceTold s(d); if (s.a > 0) { other(); return s.a != 0 ? n / s.a : 0; } return 0; }
int w_from(int n, int d) { From s(d); if (s.a > 0) { other(); return s.a != 0 ? n / s.a : 0; } return 0; }
int r_box_hand(int n, long d) { BoxHand<long> s(d); if (s.a > 0) { other(); return static_cast<int>(n / s.a); } return 0; }
int r_box_part(int n, int d) { BoxPart<int> s(d); if (s.a > 0) { other(); return n / s.a; } return 0; }
int r_quiet(int n, int d) { Quiet s(d); if (s.a > 0) { other(); return n / s.a; } return 0; }
int r_twice(int n, int d) { Twice s(d); if (s.a > 0) { other(); return n / s.a; } return 0; }
int r_from(int n, int d) { FromQuiet s(d); if (s.a > 0) { other(); return n / s.a; } return 0; }
struct Root { int a; int b; };
struct Kid : Root { int c; int use(int n) const { return a > 0 ? n / a : 0; } int w_use(int n) { if (a > 0) { other(); return a != 0 ? n / a : 0; } return 0; } };
struct Grand : Kid { int d; };
struct Left { int l; };
struct Both : Left, Root { int e; };
int r_kid(int n, Kid s) { return s.a > 0 ? n / s.a : 0; }
int r_kid_call(int n, Kid s) { if (s.a > 0) { other(); return n / s.a; } return 0; }
int r_kid_field(int n, Kid s) { if (s.a > 0) { s.b = -1; s.c = -1; return n / s.a; } return 0; }
int r_grand(int n, const Grand *s) { return s->a > 0 ? n / s->a : 0; }
int r_grand_set(int n) { Grand s{}; s.a = 5; other(); return n / s.a; }
int r_both(int n, const Both &s) { return s.a > 0 ? n / s.a : 0; }
int w_kid(int n, Kid s) { if (s.a > 0) { s.a = -1; return n / s.a; } return 0; }
int w_kid_base(int n, Kid s) { Root &r = s; if (s.a > 0) { r.a = -1; return n / s.a; } return 0; }
int w_kid_whole(int n, Kid s, const Root &t) { if (s.a > 0) { static_cast<Root &>(s) = t; return s.a != 0 ? n / s.a : 0; } return 0; }
int w_kid_copy(int n, Kid s, const Kid &t) { if (s.a > 0) { s = t; return s.a != 0 ? n / s.a : 0; } return 0; }
int w_kid_loop(int n, const Kid *t, int c) { int out = 0; for (int i = 0; i < c; ++i) { Kid s = t[i]; if (out > 0) { out = s.a != 0 ? n / s.a : 0; } if (s.a > 0) { out = 1; } else { out = 0; } } return out; }
int w_both(int n, Both s) { if (s.a > 0 && s.l != 0) { return n / s.l; } return 0; }
struct None {};
struct Row : None { int x; int y; };
struct RowTwo : Root { int x; int y; };
constexpr Row kRow = {{}, 5, -1};
constexpr RowTwo kRowTwo[2] = {{{1, 2}, 3, -1}, {{1, 2}, 4, 6}};
struct Gap { int x; int : 4; int y; int z; };
constexpr Gap kGap = {5, -1, 7};
struct TwoRoots1 : Root {};
struct TwoRoots2 : Root {};
struct TwoRoots : TwoRoots1, TwoRoots2 {};
struct Shared1 : virtual Root {};
struct Shared2 : virtual Root {};
struct SharedBoth : Shared1, Shared2 {};
int w_row(int n) { return n / kRow.y; }
int r_row(int n) { return n / kRow.x; }
int w_row_table(int n, unsigned i) { return n / kRowTwo[i % 2U].y; }
int r_row_table(int n, unsigned i) { return n / kRowTwo[i % 2U].x; }
int w_gap(int n) { return n / kGap.y; }
int r_gap(int n) { return n / kGap.z; }
int w_two_roots(int n, TwoRoots s) { if (s.TwoRoots1::a > 0 && s.TwoRoots2::a != 0) { return n / s.TwoRoots2::a; } return 0; }
int r_two_roots(int n, TwoRoots s) { return s.TwoRoots2::a > 0 ? n / s.TwoRoots2::a : 0; }
int w_shared(int n, SharedBoth &s) { if (s.Shared1::a > 0) { s.Shared2::a = -1; return n / s.Shared1::a; } return 0; }
int w_kid_pointer(int n, Kid *s, Root *t) { if (s->a > 0) { t->a = -1; return n / s->a; } return 0; }
int w_kid_method(int n, Kid s) { struct In : Kid { void set() { a = -1; } } t; t.a = s.a; if (t.a > 0) { t.set(); return n / t.a; } return 0; }
`

// divCalls has what a call in C++ can run, and what ends with a scope: call operators, virtual members, exceptions, destructors.
const divCalls = `#include <functional>
#include "tartarus.h"
struct second { t_i32 operator()(t_i32 a, t_i32 b) const { return (a > 0) ? b : b; } };
struct checked { t_bool operator()(t_i32 a, t_i32 b) const { return ((a > 0) && (b > 0)) ? T_TRUE : T_FALSE; } };
struct index { t_i32 v; t_i32 operator[](t_i32 i) const { return (i > 0) ? i : 1; } t_i32 operator+(t_i32 d) const { return (d > 0) ? d : 1; } };
static t_i32 operator-(const index &a, t_i32 d) { return (d > 0) ? d : a.v; }
struct vop { virtual t_i32 operator()(t_i32 d) const { return (d > 0) ? d : 1; } virtual ~vop() {} };
template <typename T> static T keep(T d) { return (d > 0) ? d : 1; }
t_i32 w_second(t_i32 n, t_i32 d) { second f; return n / f(5, d); }
t_i32 r_first_known(t_i32 n, t_i32 d) { second f; return n / f(d, 5); }
t_i32 r_checked(t_i32 n, t_i32 d) { checked f; return f(1, d) ? (n / d) : 0; }
t_i32 w_checked_swapped(t_i32 n, t_i32 d, t_i32 e) { checked f; return f(e, 1) ? (n / d) : 0; }
t_i32 r_index(t_i32 n, t_i32 d, const index &a) { return n / a[d]; }
t_i32 r_plus(t_i32 n, t_i32 d, const index &a) { return n / (a + d); }
t_i32 w_minus(t_i32 n, t_i32 d, const index &a) { return n / (a - d); }
t_i32 w_virtual_call(t_i32 n, t_i32 d, const vop &f) { return n / f(d); }
t_i32 r_lambda(t_i32 n, t_i32 d) { const auto f = [](t_i32 a, t_i32 b) { return (a > 0) ? b : 1; }; return n / f(1, 5) + ((d > 0) ? (n / d) : 0); }
t_i32 w_lambda(t_i32 n, t_i32 d) { const auto f = [](t_i32 a, t_i32 b) { return (a > 0) ? b : b; }; return n / f(5, d); }
t_i32 r_template(t_i32 n, t_i32 d) { return n / keep(d); }
t_i32 w_function(t_i32 n, t_i32 d, const std::function<t_i32(t_i32)> &f) { return n / f(d); }
t_i32 w_pointer(t_i32 n, t_i32 d, t_i32 (*f)(t_i32)) { return n / f(d); }
t_i32 w_method_pointer(t_i32 n, t_i32 d, const vop &v, t_i32 (vop::*f)(t_i32) const) { return n / (v.*f)(d); }
struct base { virtual t_bool ok(t_i32 d) const { return (d > 0) ? T_TRUE : T_FALSE; } virtual t_i32 up(t_i32 d) const { return (d > 0) ? d : 1; } virtual void stop(void) const { for (;;) { } } virtual ~base() {} };
struct last final : base { t_bool ok(t_i32 d) const override { return (d > 0) ? T_TRUE : T_FALSE; } };
struct part : base { t_i32 up(t_i32 d) const final { return (d > 0) ? d : 1; } };
t_i32 w_virtual_ok(const base &b, t_i32 n, t_i32 d) { return b.ok(d) ? (n / d) : 0; }
t_i32 w_virtual_up(const base &b, t_i32 n, t_i32 d) { return n / b.up(d); }
t_i32 w_virtual_stop(const base *b, t_i32 n, t_i32 d) { if (d == -1) { b->stop(); } return n / d; }
t_i32 r_named_base(const base &b, t_i32 n, t_i32 d) { return b.base::ok(d) ? (n / d) : 0; }
t_i32 r_final_class(const last &b, t_i32 n, t_i32 d) { return b.ok(d) ? (n / d) : 0; }
t_i32 r_final_member(const part &b, t_i32 n, t_i32 d) { return n / b.up(d); }
t_i32 r_by_value(t_i32 n, t_i32 d) { base b; return b.ok(d) ? (n / d) : 0; }
struct vroot { t_i32 kept; virtual t_i32 up(t_i32 d) const { return (d > 0) ? d : 1; } virtual ~vroot() {}
explicit vroot(t_i32 d) : kept(100 / ((d > 0) ? d : 1)) {}
t_i32 w_through_this(t_i32 n, t_i32 d) const { return n / up(d); }
t_i32 r_named_this(t_i32 n, t_i32 d) const { return n / vroot::up(d); } };
struct vkid : vroot { using vroot::vroot; t_i32 up(t_i32 d) const override { return d; } };
struct vholds { vroot whole; const vroot &other; const vroot *far; };
t_i32 r_member_whole(const vholds &h, t_i32 n, t_i32 d) { return n / h.whole.up(d); }
t_i32 w_member_other(const vholds &h, t_i32 n, t_i32 d) { return n / h.other.up(d); }
t_i32 w_member_far(const vholds &h, t_i32 n, t_i32 d) { return n / h.far->up(d); }
t_i32 w_kid_as_root(t_i32 n, t_i32 d) { const vkid k(1); const vroot &b = k; return n / b.up(d); }
t_i32 w_kid_itself(t_i32 n, t_i32 d) { const vkid k(1); return n / k.up(d); }
t_i32 w_kid_cast(t_i32 n, t_i32 d) { const vkid k(1); return n / static_cast<const vroot &>(k).up(d); }
t_i32 w_kid_address(t_i32 n, t_i32 d) { const vkid k(1); const vroot *b = &k; return n / b->up(d); }
t_i32 w_kid_star(t_i32 n, t_i32 d) { const vkid k(1); return n / (*static_cast<const vroot *>(&k)).up(d); }
t_i32 r_kid_sliced(t_i32 n, t_i32 d) { const vkid k(1); const vroot b(k); return n / b.up(d); }
t_i32 r_temp(t_i32 n, t_i32 d) { return n / vroot(1).up(d); }
t_i32 w_temp_kid(t_i32 n, t_i32 d) { return n / vkid(1).up(d); }
t_i32 w_element(const vroot *all, t_i32 n, t_i32 d) { return n / all[1].up(d); }
void note(void);
static void die_throw(void) { throw 1; }
static void die_loop(void) { for (;;) { note(); } }
static void maybe_throw(t_i32 x) { if (x > 3) { throw 1; } }
struct box { t_i32 v; void die(void) const { throw v; } void maybe(void) const { if (v > 3) { throw v; } } virtual void fail(void) const { throw v; } virtual ~box() {} };
t_i32 r_fail(t_i32 n, t_i32 d) { if ((d == 0) || (d == -1)) { t_assert_fail(1UL); } return n / d; }
t_i32 r_die_throw(t_i32 n, t_i32 d) { if ((d == 0) || (d == -1)) { die_throw(); } return n / d; }
t_i32 r_die_loop(t_i32 n, t_i32 d) { if ((d == 0) || (d == -1)) { die_loop(); } return n / d; }
t_i32 r_member(t_i32 n, t_i32 d, const box &b) { if ((d == 0) || (d == -1)) { b.die(); } return n / d; }
t_i32 w_maybe(t_i32 n, t_i32 d) { if ((d == 0) || (d == -1)) { maybe_throw(n); } return n / d; }
t_i32 w_member(t_i32 n, t_i32 d, const box &b) { if ((d == 0) || (d == -1)) { b.maybe(); } return n / d; }
t_i32 w_virtual(t_i32 n, t_i32 d, const box &b) { if ((d == 0) || (d == -1)) { b.fail(); } return n / d; }
t_i32 w_caught(t_i32 n, t_i32 d) { try { if ((d == 0) || (d == -1)) { die_throw(); } } catch (int) { } return n / d; }
t_i32 w_caught_inside(t_i32 n, t_i32 d) { if ((d == 0) || (d == -1)) { try { die_throw(); } catch (int) { } } return n / d; }
static t_i32 g;
struct guard { t_i32 v; explicit guard(t_i32 n) : v(n) {} ~guard() { g = v; } };
struct plain { t_i32 v; explicit plain(t_i32 n) : v(n) {} ~plain() { note(); } };
struct still { t_i32 v; explicit still(t_i32 n) : v(n) {} ~still() {} };
struct holder { guard in; explicit holder(t_i32 n) : in(n) {} };
struct writer { t_i32 &to; explicit writer(t_i32 &n) : to(n) {} ~writer() { to = -1; } };
t_i32 w_scope(t_i32 n, t_i32 v) { { const guard a(v); if (g <= 0) { return 0; } } return n / g; }
t_i32 w_scope_member(t_i32 n, t_i32 v) { { const holder a(v); if (g <= 0) { return 0; } } return n / g; }
t_i32 w_scope_note(t_i32 n, t_i32 v) { { const plain a(v); if (g <= 0) { return 0; } } return n / g; }
t_i32 w_scope_local(t_i32 n, t_i32 d) { t_i32 e = d; { const writer a(e); if (e <= 0) { return 0; } } return n / e; }
t_i32 w_temporary(t_i32 n, t_i32 v) { if (g <= 0) { return 0; } (void)guard(v).v; return n / g; }
t_i32 r_scope_still(t_i32 n, t_i32 d) { t_i32 e = d; { const still a(1); if (e <= 0) { return 0; } } return n / e; }
t_i32 r_scope_guard(t_i32 n, t_i32 d) { t_i32 e = d; { const guard a(1); if (e <= 0) { return 0; } } return n / e; }
t_i32 r_after(t_i32 n, t_i32 v) { { const guard a(v); } if (g <= 0) { return 0; } return n / g; }
t_i32 w_temp_cond(t_i32 n, t_i32 v) { if ((guard(v).v > 0) && (g > 0)) { return n / g; } return 0; }
t_i32 w_temp_left(t_i32 n, t_i32 v) { if ((g > 0) && (guard(v).v > 0)) { return n / g; } return 0; }
t_i32 w_temp_while(t_i32 n, t_i32 v) { t_i32 k = 0; while ((g > 0) && (guard(v).v > 0)) { k = n / g; } return k; }
t_i32 r_temp_still(t_i32 n, t_i32 d) { t_i32 e = d; if ((still(1).v > 0) && (e > 0)) { return n / e; } return 0; }
t_i32 r_temp_local(t_i32 n, t_i32 d) { t_i32 e = d; if ((guard(1).v > 0) && (e > 0)) { return n / e; } return 0; }
static void helper(t_i32 v) { const guard a(v); note(); }
static t_i32 helper_still(t_i32 v) { const still a(v); return a.v; }
t_i32 w_in_helper(t_i32 n, t_i32 v) { if (g <= 0) { return 0; } helper(v); return n / g; }
t_i32 r_loop(t_i32 n, t_i32 d) { t_i32 k = 0; for (t_i32 i = 1; i < d; ++i) { const guard a(i); k = n / i; } return k + helper_still(d); }
struct stops { ~stops() { for (;;) { note(); } } };
t_i32 r_dtor_stops(t_i32 n, t_i32 d) { if ((d == 0) || (d == -1)) { const stops s; note(); } return n / d; }
t_i32 w_temp_gives(t_i32 n, t_i32 v) { g = (guard(v).v > 0) ? 5 : 7; return n / g; }
t_i32 r_temp_gives_still(t_i32 n, t_i32 v) { g = (still(v).v > 0) ? 5 : 7; return n / g; }
`

// divPlain has what C++ code of every day looks like: each of these guards has to pass.
const divPlain = `#include <algorithm>
#include <array>
#include <cassert>
#include <cstdint>
#include <cstdlib>
#include <limits>
#include <optional>
#include <stdexcept>
#include <string>
#include <string_view>
#include <utility>
#include <vector>
int other();
enum class Step : int { One = 1, Two = 2, Ten = 10 };
enum class Mode : unsigned char { Slow, Fast };
class Ratio {
  public:
    Ratio(int over, int under) : over_(over), under_(under) { if (under_ <= 0) { throw std::invalid_argument("under"); } }
    int r_value() const { return under_ > 0 ? over_ / under_ : 0; }
    int r_checked() const { if (under_ < 1) { return 0; } return over_ % under_; }
    int w_unchecked() const { return over_ / under_; }
    Ratio &operator/=(int by) { if (by > 0) { over_ /= by; } return *this; }
  protected:
    int over_;
    int under_;
};
class Scaled : public Ratio {
  public:
    using Ratio::Ratio;
    int r_scaled(int by) const { return under_ > 0 && by > 0 ? over_ / under_ / by : 0; }
    int r_set(int by) { if (by <= 0) { return 0; } step = by; return over_ / step; }
    static constexpr int kUnit = 100;
    int r_unit() const { return over_ / kUnit; }
    int r_unit_of() const { return over_ / this->kUnit; }
    int step = 1;
};
template <int N> int over(int n) { static_assert(N > 0); return n / N; }
template <class T> T split(T n, T by) { if (by <= T{0}) { return T{0}; } return n / by; }
template <class T> T w_bare(T n, T by) { return n / by; }
constexpr int half(int n) { return n / 2; }
constexpr std::array<int, 3> kSteps = {1, 5, 10};
inline constexpr int kBlock = 512;
int r_template(int n) { return over<7>(n); }
int r_split(int n, int d) { return split(n, d) + static_cast<int>(split<long>(n, d)); }
int w_bare_use(int n, int d) { return w_bare(n, d); } /*@r*/
int r_half(int n) { return half(n); }
int r_max(int n, int d) { return n / std::max(1, d); }
int r_max_turned(int n, int d) { return n / std::max(d, 1); }
int r_clamp(int n, int d) { return n / std::clamp(d, 1, 64); }
int r_class_enum(int n, Step s) { switch (s) { case Step::One: return n; case Step::Two: return n / static_cast<int>(s); default: return n / 10; } }
int r_mode(int n, Mode m) { return n / (static_cast<int>(m) + 1); }
int r_vector(const std::vector<int> &v) { long sum = 0; for (const int x : v) { sum += x; } const int count = static_cast<int>(v.size()); return count > 0 ? static_cast<int>(sum / count) : 0; }
int r_range(const std::vector<int> &v, int n) { int out = 0; for (const int d : v) { if (d > 0) { out += n / d; } } return out; }
int r_range_ref(const std::vector<int> &v, int n) { int out = 0; for (const auto &d : v) { if (d > 0) { out = std::max(out, n / d); } } return out; }
int r_index(const std::vector<int> &v, int n, std::size_t i) { const int d = v[i]; return d > 0 ? n / d : 0; }
int r_optional(std::optional<int> d, int n) { const int by = d.value_or(1); return by > 0 ? n / by : 0; }
int r_optional_if(std::optional<int> d, int n) { if (const auto by = d.value_or(0); by > 0) { return n / by; } return 0; }
int r_throw(int n, int d) { if (d == 0 || d == -1) { throw std::domain_error("d"); } return n / d; }
int r_lambda(int n, int d) { const auto f = [d](int x) { return d > 0 ? x / d : 0; }; return f(n); }
int r_lambda_param(int n, int d) { return [](int x, int y) { return y > 0 ? x / y : 0; }(n, d); }
int r_digits(int n) { int out = 0; while (n != 0) { n /= 10; ++out; } return out; }
int r_digit(char c, int n) { const int d = c - '0'; return d >= 1 && d <= 9 ? n / d : 0; }
int r_block(int n) { return n / kBlock + n % kBlock; }
int r_steps(int n, std::size_t i) { const int d = kSteps[i % 3U]; return d > 0 ? n / d : 0; }
int r_limits(int n) { return n == std::numeric_limits<int>::min() ? std::numeric_limits<int>::max() : -n; }
int r_limits_abs(int n) { return n == std::numeric_limits<int>::min() ? 0 : std::abs(n); }
int r_narrow(std::int16_t n, std::int16_t d) { return d != 0 ? n / d : 0; }
int r_wide(int n, int d) { return d != 0 ? static_cast<int>(static_cast<std::int64_t>(n) / d & 0xFF) : 0; }
int r_reference(int n, const int &d) { return d > 0 ? n / d : 0; }
int r_out(int n, int d, int &out) { if (d <= 0) { return 1; } out = n / d; return 0; }
int r_static(int n) { static const int kBy = 3; return n / kBy; }
int r_gcd(int a, int b) { a = a > 0 ? a : 1; b = b > 0 ? b : 1; while (b > 0) { const int t = a % b; a = b; b = t; } return a; }
int r_sort(std::array<int, 4> &v, int d) { if (d <= 0) { return 0; } std::sort(v.begin(), v.end(), [d](int a, int b) { return d > 0 && a / d < b / d; }); return v[0] / d; }
int r_swap(int n, int d) { int by = 1; std::swap(by, d); return by > 0 ? n / by : 0; }
int r_exchange(int n, int d) { const int by = std::exchange(d, 1); return by > 0 ? n / by : d; }
int r_text(std::string_view s, int n) { return s.empty() ? 0 : n % (static_cast<int>(s.size() & 0xFFU) + 1); }
int r_ratio(Scaled s, int n) { return s.step > 0 ? n / s.step : 0; }
int r_ratio_pointer(const Scaled *s, int n) { return s != nullptr && s->step > 0 ? n / s->step : 0; }
int r_try(int n, int d) { try { if (d <= 0) { throw 1; } return n / d; } catch (int) { return 0; } }
int r_ternary_chain(int n, int d) { return d < 0 ? 0 : d == 0 ? 1 : n / d; }
int r_auto(int n, int d) { const auto by = d > 0 ? d : 1; return n / by; }
int r_init_switch(int n, int d) { switch (const int by = d & 3; by) { case 0: return n; default: return n / by; } }
`

// divDay has what more C++ code of every day has, right and wrong: copies of plain structs, choices, commas.
const divDay = `#include <algorithm>
#include <chrono>
#include <numeric>
#include <optional>
#include <utility>
#include <variant>
#include <vector>
#include "tartarus.h"
void note(void);
t_i32 other(void);
static t_i32 g;
struct box { t_i32 v; mutable t_i32 m; void touch(void) const { m = -1; } void set(t_i32 k) { v = k; } t_i32 get(void) const { return v; } };
struct pal { t_i32 v; t_i32 w_pal(t_i32 n, pal &o) { if (v <= 0) { return 0; } o.v = -1; return n / v; } };
struct own { t_i32 v; t_i32 r_own(t_i32 n) const { return (v > 0) ? (n / v) : 0; } };
struct num { t_i32 v; operator t_i32() const { return v; } };
static t_i32 dflt(t_i32 d = -1) { return d; }
static void put(t_i32 &d) { d = -1; }
template <t_i32 N> static t_i32 w_fixed(t_i32 n) { return n / N; }
template <t_i32 N> static t_i32 r_fixed(t_i32 n) { return n / N; }
t_i32 w_alias_ref(t_i32 n, const t_i32 &d, t_i32 &e) { if (d <= 0) { return 0; } e = -1; return n / d; }
t_i32 w_ref_call(t_i32 n, const t_i32 &d) { if (d <= 0) { return 0; } note(); return n / d; }
t_i32 r_ref(t_i32 n, const t_i32 &d) { return (d > 0) ? (n / d) : 0; }
t_i32 w_put(t_i32 n, t_i32 d) { if (d <= 0) { return 0; } put(d); return n / d; }
t_i32 w_default(t_i32 n) { return n / dflt(); }
t_i32 r_default(t_i32 n) { return n / dflt(3); }
t_i32 w_mutable(t_i32 n) { const box b{1, 5}; b.touch(); return n / b.m; }
t_i32 w_set(t_i32 n, t_i32 k) { box b{1, 5}; b.set(k); return n / b.v; }
t_i32 w_assign_object(t_i32 n, t_i32 d, const box &o) { box b{d, 0}; if (b.v <= 0) { return 0; } b = o; return n / b.v; }
t_i32 r_get(t_i32 n, box b) { const t_i32 d = b.get(); return (d > 0) ? (n / d) : 0; }
t_i32 w_num(t_i32 n, num x) { return n / x; }
t_i32 w_lambda_ref(t_i32 n, t_i32 d) { const auto f = [&d, n]() { if (d <= 0) { return 0; } note(); return n / d; }; const auto h = [&d]() { d = -1; }; h(); return f(); }
t_i32 w_lambda_writes(t_i32 n, t_i32 d) { const auto h = [&d]() { d = -1; }; if (d <= 0) { return 0; } h(); return n / d; }
t_i32 r_lambda_value(t_i32 n, t_i32 d) { const auto f = [d, n]() { return (d > 0) ? (n / d) : 0; }; return f(); }
t_i32 w_lambda_mutable(t_i32 n) { auto f = [d = 5, n]() mutable { const t_i32 q = n / d; d -= 3; return q; }; return f() + f() + f(); }
t_i32 r_use_w(t_i32 n) { return w_fixed<-1>(n); }
t_i32 r_use_r(t_i32 n) { return r_fixed<7>(n); }
t_i32 w_range(t_i32 n, const std::vector<t_i32> &a) { t_i32 q = 0; for (const t_i32 x : a) { q += n / x; } return q; }
t_i32 r_range(t_i32 n, const std::vector<t_i32> &a) { t_i32 q = 0; for (const t_i32 x : a) { if (x > 0) { q = n / x; } } return q; }
t_i32 w_optional(t_i32 n, const std::optional<t_i32> &d) { return d ? (n / *d) : 0; }
t_i32 w_value_or(t_i32 n, const std::optional<t_i32> &d) { return n / d.value_or(1); }
t_i32 w_swap(t_i32 n, t_i32 d, t_i32 e) { if (d <= 0) { return 0; } std::swap(d, e); return n / d; }
t_i32 w_exchange(t_i32 n, t_i32 d, t_i32 e) { if (d <= 0) { return 0; } (void)std::exchange(d, e); return n / d; }
t_i32 r_max(t_i32 n, t_i32 d) { const t_i32 e = (d > 1) ? d : 1; return n / e; }
t_i32 w_try(t_i32 n, t_i32 d) { t_i32 e = 1; try { e = d; note(); e = 1; } catch (...) { return n / e; } return n / e; }
t_i32 w_static_member(t_i32 n) { struct in { static t_i32 zero(void) { return g; } }; return n / in::zero(); }
t_i32 w_gcd(t_i32 n) { return std::gcd(n, 6); }
struct flat { t_i32 v; t_i32 w; };
struct loud { t_i32 v; loud &operator=(const loud &o) { v = o.v - 1; return *this; } };
struct self { t_i32 v; t_i32 &r = v; };
static flat kept;
t_i32 r_copy_out(t_i32 n, flat s, flat *o) { if (s.v <= 0) { return 0; } *o = s; note(); return n / s.v; }
t_i32 r_copy_made(t_i32 n, flat s) { if (s.v <= 0) { return 0; } const flat c = s; note(); return (c.w > 3) ? (n / s.v) : 0; }
t_i32 r_copy_global(t_i32 n) { if (kept.v <= 0) { return 0; } const flat c = kept; const t_i32 q = n / kept.v; return q + c.w; }
t_i32 r_copy_value(t_i32 n, flat s, flat o) { flat c{1, 2}; c = s; o = c; if (o.v <= 0) { return 0; } note(); return n / o.v; }
t_i32 w_copy_in(t_i32 n, flat s, const flat *o) { if (s.v <= 0) { return 0; } s = *o; return n / s.v; }
t_i32 w_copy_over(t_i32 n, flat *s, flat o) { if (s->v <= 0) { return 0; } *s = o; return n / s->v; }
t_i32 w_copy_alias(t_i32 n, const flat *s, flat *t, flat o) { if (s->v <= 0) { return 0; } *t = o; return n / s->v; }
t_i32 w_copy_kept(t_i32 n, flat o) { if (kept.v <= 0) { return 0; } kept = o; return n / kept.v; }
t_i32 w_copy_moved(t_i32 n, flat s, flat o) { if (s.v <= 0) { return 0; } s = static_cast<flat &&>(o); return n / s.v; }
t_i32 w_copy_chain(t_i32 n, flat s, flat o) { flat c{1, 2}; if (s.v <= 0) { return 0; } c = s = o; return n / s.v; }
t_i32 w_copy_result(t_i32 n, flat s, flat o) { t_i32 &r = (s = o).v; if (s.v <= 0) { return 0; } r = -1; return n / s.v; }
t_i32 w_copy_result_pointer(t_i32 n, flat s, flat o) { flat *r = &(s = o); if (s.v <= 0) { return 0; } r->v = -1; return n / s.v; }
t_i32 w_copy_loud(t_i32 n, loud s, const loud &o) { if (s.v <= 0) { return 0; } s = o; return n / s.v; }
t_i32 w_copy_self(t_i32 n, t_i32 d) { self a{1}; const self b = a; if (a.v <= 0) { return 0; } b.r = d; return n / a.v; }
t_i32 r_choose(t_i32 n, t_i32 a, t_i32 b) { const t_i32 m = (a > b) ? a : b; if (a <= 0) { return 0; } note(); return (n / a) + m; }
t_i32 r_comma_read(t_i32 n, t_i32 d) { const t_i32 m = (note(), d); if (d <= 0) { return 0; } note(); return (n / d) + m; }
t_i32 w_choose_write(t_i32 n, t_i32 a, t_i32 b, t_bool c) { if ((a <= 0) || (b <= 0)) { return 0; } (c ? a : b) = -1; return n / a; }
t_i32 w_comma_write(t_i32 n, t_i32 a) { if (a <= 0) { return 0; } (note(), a) = -1; return n / a; }
t_i32 w_comma_step(t_i32 n, t_i32 a) { if (a <= 0) { return 0; } (note(), a) -= 2; return n / a; }
t_i32 w_choose_step(t_i32 n, t_i32 a, t_i32 b, t_bool c) { if ((a <= 0) || (b <= 0)) { return 0; } --(c ? a : b); --(c ? a : b); return n / a; }
t_i32 w_choose_ref(t_i32 n, t_i32 a, t_i32 b, t_bool c) { t_i32 &r = c ? a : b; if ((a <= 0) || (b <= 0)) { return 0; } r = -1; return n / a; }
struct child : flat { t_i32 z; };
struct inner { flat in; child kid; t_i32 k; };
t_i32 w_copy_base(t_i32 n, child s, const flat &o) { if (s.v <= 0) { return 0; } static_cast<flat &>(s) = o; return n / s.v; }
t_i32 w_copy_base_member(t_i32 n, inner s, const flat &o) { if (s.kid.v <= 0) { return 0; } static_cast<flat &>(s.kid) = o; return n / s.kid.v; }
t_i32 w_copy_member(t_i32 n, inner s, const flat &o) { if (s.in.v <= 0) { return 0; } s.in = o; return n / s.in.v; }
t_i32 w_copy_whole(t_i32 n, inner s, const inner &o) { if (s.in.v <= 0) { return 0; } s = o; return n / s.in.v; }
t_i32 w_copy_named(t_i32 n, child s, const flat &o) { if (s.v <= 0) { return 0; } s.flat::operator=(o); return n / s.v; }
t_i32 w_copy_cast(t_i32 n, flat s, const flat &o) { if (s.v <= 0) { return 0; } static_cast<flat &>(s) = o; return n / s.v; }
t_i32 w_copy_const_cast(t_i32 n, flat s, const flat &o) { if (s.v <= 0) { return 0; } const_cast<flat &>(s) = o; return n / s.v; }
t_i32 w_copy_bits(t_i32 n, t_i32 d, const flat &o) { t_i32 a[2] = {d, 1}; if (a[0] <= 0) { return 0; } reinterpret_cast<flat &>(a) = o; return n / a[0]; }
t_i32 w_copy_array(t_i32 n, flat a, const flat &o, t_i32 i) { flat s[2] = {a, a}; if (s[0].v <= 0) { return 0; } s[i] = o; return n / s[0].v; }
t_i32 w_copy_ref(t_i32 n, flat s, const flat &o) { flat &r = s; if (s.v <= 0) { return 0; } r = o; return n / s.v; }
t_i32 w_copy_pointer_base(t_i32 n, child s, const flat &o) { flat *p = &s; if (s.v <= 0) { return 0; } *p = o; return n / s.v; }
t_i32 w_copy_scalar_cast(t_i32 n, t_i32 d) { if (d <= 0) { return 0; } static_cast<t_i32 &>(d) = -1; return n / d; }
t_i32 w_copy_choice(t_i32 n, flat s, flat t, const flat &o, t_bool c) { if (s.v <= 0) { return 0; } (c ? s : t) = o; return n / s.v; }
t_i32 w_copy_comma(t_i32 n, flat s, const flat &o) { if (s.v <= 0) { return 0; } (note(), s) = o; return n / s.v; }
t_i32 w_copy_this_moved(t_i32 n, flat s) { if (s.v <= 0) { return 0; } s = flat{-1, 2}; return n / s.v; }
struct lends : flat { using flat::operator=; t_i32 z; };
t_i32 w_copy_using(t_i32 n, lends s, const flat &o) { if (s.v <= 0) { return 0; } s = o; return n / s.v; }
t_i32 r_copy_using(t_i32 n, lends s, const flat &o) { if (s.z <= 0) { return 0; } s = o; if (s.v <= 0) { return 0; } note(); return n / s.v; }
t_i32 w_cast_step(t_i32 n, t_i32 d) { if (d <= 0) { return 0; } static_cast<t_i32 &>(d) -= 2; return n / d; }
t_i32 w_cast_minus(t_i32 n, t_i32 d) { if (d < 0) { return 0; } --const_cast<t_i32 &>(d); return n / d; }
t_i32 w_cast_member(t_i32 n, flat s) { if (s.v <= 0) { return 0; } static_cast<flat &>(s).v = -1; return n / s.v; }
t_i32 w_cast_base_member(t_i32 n, child s) { if (s.v <= 0) { return 0; } static_cast<flat &>(s).v = -1; return n / s.v; }
t_i32 r_cast_value(t_i32 n, t_i32 d) { return (d > 0) ? (n / static_cast<t_i32>(d)) : 0; }
`

// divCxx20 has what C++20 brought.
const divCxx20 = `#include <bit>
#include <coroutine>
#include <exception>
#include "tartarus.h"
struct Reading { int value; int other; };
int other();
int w_bind_lambda(Reading p, int n) { auto [x, y] = p; auto f = [&x] { x = other(); }; if (x > 0) { f(); return x != 0 ? n / x : y; } return 0; }
int w_bind_lambda_all(Reading p, int n) { auto [x, y] = p; auto f = [&] { x = other(); }; if (x > 0) { f(); return x != 0 ? n / x : y; } return 0; }
int r_bind_lambda_copy(Reading p, int n) { auto [x, y] = p; auto f = [x] { return x; }; if (x > 0) { return n / x + f(); } return y; }
int r_popcount(unsigned v) { return -std::popcount(v); }
struct task { struct promise_type { task get_return_object() { return {}; } std::suspend_always initial_suspend() noexcept { return {}; } std::suspend_always final_suspend() noexcept { return {}; } void return_void() {} std::suspend_always yield_value(int) { return {}; } void unhandled_exception() {} }; };
static task forever(void) { for (;;) { co_yield 1; } }
static task later(t_i32 d) { if (d == -1) { throw 1; } co_return; }
t_i32 w_coroutine(t_i32 n, t_i32 d) { if (d == -1) { forever(); } return n / d; }
t_i32 w_coroutine_later(t_i32 n, t_i32 d) { later(d); return n / d; }
void note(void);
static t_i32 g;
struct flow { struct promise_type { t_i32 out = 0; flow get_return_object() { return {}; } std::suspend_always initial_suspend() noexcept { return {}; } std::suspend_always final_suspend() noexcept { return {}; } void return_void() {} std::suspend_always yield_value(t_i32 v) { out = v; return {}; } void unhandled_exception() {} }; };
flow w_yield(t_i32 n) { if (g > 0) { co_yield 1; co_yield n / g; } }
flow r_yield(t_i32 n, t_i32 d) { if (d > 0) { co_yield 1; co_yield n / d; } }
flow w_await(t_i32 n) { if (g > 0) { co_await std::suspend_always{}; co_yield n / g; } }
`

// divCxx23 has what C++23 brought.
const divCxx23 = `#include "tartarus.h"
t_i32 w_if_consteval(t_i32 n, t_i32 d) { const bool k = d > 0; k; if consteval { return 0; } return (d != 0) ? (n / d) : 0; }
constexpr t_i32 w_if_consteval2(t_i32 n, t_i32 d) { d > 0; if consteval { return (d != 0) ? (n / d) : 0; } else { return 0; } }
struct pick { static t_i32 operator()(t_i32 a, t_i32 b) { return (b == 0) ? a : a; } };
struct clamp { static t_i32 operator()(t_i32 a, t_i32 b) { return (a > 0) ? a : (b == 0) ? 1 : 1; } };
struct cell { static t_i32 operator[](t_i32 a, t_i32 b) { return (b == 0) ? a : a; } };
struct good { static t_i32 operator()(t_i32 a) { return (a > 0) ? a : 1; } };
struct same { t_i32 operator()(this const same &, t_i32 a, t_i32 b) { return (b == 0) ? a : a; } };
t_i32 w_static_op(t_i32 n, t_i32 d) { return n / pick{}(d, 100); }
t_i32 r_static_op(t_i32 n, t_i32 d) { return n / clamp{}(5, d); }
t_i32 r_static_one(t_i32 n, t_i32 d) { return n / good{}(d); }
t_i32 w_static_cell(t_i32 n, t_i32 d) { cell c; return n / c[d, 100]; }
t_i32 r_static_cell(t_i32 n, t_i32 d) { cell c; return (d > 0) ? (n / c[d, -1]) : 0; }
t_i32 w_static_lambda(t_i32 n, t_i32 d) { auto f = [](t_i32 a, t_i32 b) static { return (b == 0) ? a : a; }; return n / f(d, 100); }
t_i32 r_static_lambda(t_i32 n, t_i32 d) { auto f = [](t_i32 a, t_i32 b) static { return (b == 0) ? a : a; }; return (d > 0) ? (n / f(d, -1)) : 0; }
t_i32 w_static_written(t_i32 n, t_i32 d) { pick p; return n / p.operator()(d, 100); }
t_i32 w_static_named(t_i32 n, t_i32 d) { return n / pick::operator()(d, 100); }
t_i32 w_this_op(t_i32 n, t_i32 d) { same s; return n / s(d, 100); }
t_i32 r_this_op(t_i32 n, t_i32 d) { same s; return (d > 0) ? (n / s(d, -1)) : 0; }
`
