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

// inputSlice is a small slice and what L5-cbmc has to say of its functions.
type inputSlice struct {
	tier   string // "" is Tier 0
	header string // what stands in the public header
	files  map[string]string
	test   string
	when   map[string]map[string]string
	deps   []string
	unwind int
	shared bool     // hosted and concurrent
	proofs []string // of the files, those that are formal harnesses
	fails  []string // findings of a written proof
	// every, values and nothing name the exported functions of each group, the
	// last two with a part of the reason ("" is any).
	every           []string
	values, nothing map[string]string
	duties          []string // function: condition
	finds           []string // file:line, a part of the message
}

// inputSlices are the ways in which the line of the report could say more than
// was proved, or a correct function could fail (CP 9.13l).
var inputSlices = map[string]inputSlice{
	// A static function of the same name in another file is another function.
	"twin": {
		header: "/* The entry. */\nt_u32 twin_at(t_u32 i);\n",
		files: map[string]string{
			"twin_even.h": "#ifndef TWIN_EVEN_H\n#define TWIN_EVEN_H\n#include \"tartarus.h\"\n/* An even number. */\nt_u32 twin_even(t_u32 i);\n#endif /* TWIN_EVEN_H */\n",
			"a_even.c": `#include "twin_even.h"
static t_u32 twin_at(t_u32 i) { t_assert(i < 4U); return i * 2U; }
t_u32 twin_even(t_u32 i) { return twin_at(i & 3U); }
`,
			"twin.c": `#include "twin.h"
#include "twin_even.h"
static const t_u32 twin_table[4] = { 2U, 3U, 5U, 7U };
t_u32 twin_at(t_u32 i) { return twin_table[i] + twin_even(1U); }
`},
		test:    "twin_at(3U) == 9U",
		nothing: map[string]string{"twin_at": "it fails"},
		finds:   []string{"twin.c:4 twin_at fails for i = "},
	},
	// What fails before the assertion is not the caller's.
	"early": {
		header: "t_u32 early_at(t_u32 i);\nt_u32 early_part(t_u32 n);\nt_u32 early_known(t_u32 i);\n",
		files: map[string]string{"early.c": `#include "early.h"
static const t_u32 early_table[4] = { 2U, 3U, 5U, 7U };
t_u32 early_at(t_u32 i)
{
    t_u32 v = early_table[i];
    t_assert(i < 4U);
    return v;
}
t_u32 early_part(t_u32 n)
{
    t_u32 q = 100U / n;
    t_assert(n != 0U);
    return q;
}
t_u32 early_known(t_u32 i)
{
    t_u32 r = 0U;
    t_assert(i < 4U);
    r = early_table[i];
    return r;
}
`},
		test:    "(early_at(3U) == 7U) && (early_part(50U) == 2U) && (early_known(0U) == 2U)",
		every:   []string{"early_known"},
		nothing: map[string]string{"early_at": "it fails", "early_part": "it fails"},
		duties:  []string{"early_known: i < 4U"},
		finds:   []string{"early.c:5 early_at fails for i = ", "early.c:11 early_part fails for n = 0"},
	},
	// The state of the slice is any state, or the report says which one.
	"state": {
		header: "t_u32 state_const(void);\nt_u32 state_plain(void);\nt_u32 state_port(void);\nt_u32 state_twice(void);\nt_u32 state_any(void);\n",
		files: map[string]string{"state.c": `#include "state.h"
typedef struct { const t_u32 cap; t_u32 at; } state_turn_t;
static state_turn_t state_now = { 4U, 0U };
static t_u32 state_at = 0U;
static const volatile t_u32 state_in = 0U;
static const t_u32 state_table[4] = { 2U, 3U, 5U, 7U };
t_u32 state_const(void)
{
    t_u32 r = state_table[state_now.at];
    state_now.at = state_now.at + 1U;
    return r;
}
t_u32 state_plain(void)
{
    t_u32 r = state_table[state_at];
    state_at = state_at + 1U;
    return r;
}
t_u32 state_port(void) { return state_table[state_in]; }
t_u32 state_twice(void) { return (state_in < 4U) ? state_table[state_in] : 0U; }
t_u32 state_any(void) { return state_table[state_at & 3U]; }
`},
		test:  "(state_const() == 2U) && (state_plain() == 2U) && (state_port() == 2U) && (state_twice() == 2U) && (state_any() == 3U)",
		every: []string{"state_any"},
		values: map[string]string{
			"state_const": "state_now, which has a const member", "state_plain": "only in the state that the program starts with",
			"state_port": "state_in, which another thread or a device can change", "state_twice": "state_in, which another thread or a device can change"},
	},
	// What the prover has to be asked for, and an object that the slice has too.
	"quiet": {
		header: "extern t_u32 quiet_len;\nt_u32 quiet_whole(double v);\nt_u32 quiet_part(double v);\nt_u8 quiet_low(t_u32 v);\nt_u32 quiet_take(t_u32 *out);\n",
		files: map[string]string{"quiet.c": `#include "quiet.h"
t_u32 quiet_len = 0U;
static const t_u32 quiet_table[4] = { 2U, 3U, 5U, 7U };
t_u32 quiet_whole(double v) { return (t_u32)v; }
t_u32 quiet_part(double v) { return ((v >= 0.0) && (v <= 9.0)) ? (t_u32)v + quiet_low(300U) : 0U; }
t_u8 quiet_low(t_u32 v) { return (t_u8)v; }
t_u32 quiet_take(t_u32 *out)
{
    t_u32 r = 0U;
    if ((out != NULL) && (quiet_len < 4U)) {
        *out = 9U;
        r = quiet_table[quiet_len];
    }
    return r;
}
`},
		test:    "(quiet_whole(2.5) == 2U) && (quiet_part(2.5) == 46U) && (quiet_low(3U) == 3U) && (quiet_take(NULL) == 0U)",
		every:   []string{"quiet_part", "quiet_low"},
		values:  map[string]string{"quiet_take": "out may be the address of quiet_len, which the slice uses itself"},
		nothing: map[string]string{"quiet_whole": "it fails"},
		finds:   []string{"quiet.c:4 quiet_whole fails for v = "},
	},
	// A macro of the header does not send the call to another function.
	"mask": {
		tier:   contract.ComplianceC99Strict,
		header: "t_u32 mask_at(t_u32 i);\nt_u32 mask_safe(t_u32 i);\n#define mask_at(i) mask_safe(i)\n",
		files: map[string]string{"mask.c": `#include "mask.h"
static const t_u32 mask_table[4] = { 2U, 3U, 5U, 7U };
t_u32 mask_safe(t_u32 i) { return i & 3U; }
t_u32 (mask_at)(t_u32 i) { return mask_table[i]; }
`},
		test:    "(mask_at)(3U) == 7U",
		every:   []string{"mask_safe"},
		nothing: map[string]string{"mask_at": "it fails"},
		finds:   []string{"mask.c:4 mask_at fails for i = "},
	},
	// Work that assembly does is not proved by a proof of its C model.
	"tally": {
		header: "t_u32 tally_last(t_u32 n);\n",
		files: map[string]string{"tally.c": `#include "tally.h"
#include "t_atomic.h"
t_u32 tally_last(t_u32 n)
{
    t_atomic_u32 w;
    t_atomic_u32_init(&w, 0U);
    (void)t_atomic_u32_exchange_acqrel(&w, n);
    return t_atomic_u32_load_acquire(&w);
}
`},
		test:   "tally_last(3U) == 3U",
		deps:   []string{"t_atomic"},
		values: map[string]string{"tally_last": "whose body is assembly"},
	},
	// The public header may only include another one.
	"hide": {
		header: "#include \"hide_api.h\"\n",
		files: map[string]string{
			"hide_api.h": "#ifndef HIDE_API_H\n#define HIDE_API_H\n#include \"tartarus.h\"\n/* The entry. */\nt_u32 hide_at(t_u32 i);\n#endif /* HIDE_API_H */\n",
			"hide.c":     "#include \"hide.h\"\nstatic const t_u32 hide_table[4] = { 2U, 3U, 5U, 7U };\nt_u32 hide_at(t_u32 i) { return hide_table[i]; }\n"},
		test:    "hide_at(3U) == 7U",
		nothing: map[string]string{"hide_at": "it fails"},
		finds:   []string{"hide.c:3 hide_at fails for i = "},
	},
	// One text, two numbers.
	"both": {
		header: "t_u32 both_at(t_u32 i);\nt_u32 both_one(t_u32 i);\n",
		files: map[string]string{
			"both_pair.c": `#include "both.h"
static const t_u32 both_cap = 4U;
static const t_u32 both_table[4] = { 2U, 3U, 5U, 7U };
t_u32 both_at(t_u32 i) { t_assert(i < both_cap); return both_table[i]; }
t_u32 both_one(t_u32 i) { return both_table[i & 3U]; }
`,
			"both_native.c": `#include "both.h"
static const t_u32 both_cap = 2U;
static const t_u32 both_table[2] = { 2U, 3U };
t_u32 both_at(t_u32 i) { t_assert(i < both_cap); return both_table[i]; }
t_u32 both_one(t_u32 i) { return both_table[i]; }
`},
		when:    map[string]map[string]string{"both_pair.c": {"u64_backend": "pair"}, "both_native.c": {"u64_backend": "native"}},
		test:    "(both_at(1U) == 3U) && (both_one(1U) == 3U)",
		every:   []string{"both_at"},
		nothing: map[string]string{"both_one": "(backend both_native.c)"},
		duties:  []string{"both_at: i < both_cap", "both_at: i < both_cap, which is i < ((t_u32)"},
		finds:   []string{"both_native.c:5 both_native.c: both_one fails for i = "},
	},
	// Usual ways to write a bound, and an assertion that fails in itself.
	"size": {
		header: "typedef struct { t_u8 b[4]; } size_key_t;\nt_u32 size_at(t_u32 i);\nt_u32 size_low(size_key_t k);\nt_u32 size_ratio(t_u32 n);\n",
		files: map[string]string{"size.c": `#include "size.h"
static const t_u32 size_table[4] = { 2U, 3U, 5U, 7U };
t_u32 size_at(t_u32 i)
{
    t_assert(i < (t_u32)(sizeof(size_table) / sizeof(size_table[0])));
    return size_table[i];
}
t_u32 size_low(size_key_t k) { t_assert(k.b[0] < 4U); return size_table[k.b[0]]; }
t_u32 size_ratio(t_u32 n) { t_assert((100U / n) > 4U); return 100U / n; }
`},
		test:    "(size_at(3U) == 7U) && (size_ratio(5U) == 20U)",
		every:   []string{"size_at", "size_low"},
		nothing: map[string]string{"size_ratio": "it fails"},
		duties:  []string{"size_at: i < (t_u32)(sizeof(size_table) / sizeof(size_table[0]))", "size_low: k.b[0] < 4U"},
		finds:   []string{"size.c:9 size_ratio fails for n = 0"},
	},
	// An object that is written in part and then read has a state of its own.
	"pile": {
		header: "typedef struct { t_u32 last; t_u32 at; t_u32 item[4]; } pile_t;\nvoid pile_init(pile_t *p);\nvoid pile_push(pile_t *p, t_u32 v);\nvoid pile_two(t_u8 *out);\nvoid pile_count(pile_t *p, t_u32 v);\n",
		files: map[string]string{"pile.c": `#include "pile.h"
static const pile_t pile_empty = { 0U, 0U, { 0U, 0U, 0U, 0U } };
static void pile_put(t_u8 *at) { at[0] = 1U; at[1] = 2U; }
void pile_init(pile_t *p) { t_assert(p != NULL); *p = pile_empty; }
void pile_push(pile_t *p, t_u32 v)
{
    t_assert(p != NULL);
    p->last = v;
    p->item[p->at] = v;
    p->at = (p->at + 1U) & 3U;
}
void pile_two(t_u8 *out) { t_assert(out != NULL); out[0] = 0U; pile_put(&out[0]); }
void pile_count(pile_t *p, t_u32 v) { t_assert(p != NULL); p->at = v; p->item[p->at] = v; }
`},
		test:    "test_pile() == T_TRUE",
		every:   []string{"pile_init"},
		values:  map[string]string{"pile_push": "may be none that a caller has", "pile_two": "points to more than one object, or is kept"},
		nothing: map[string]string{"pile_count": "it fails"},
		duties:  []string{"pile_init: p != NULL"},
		finds:   []string{"pile.c:13 pile_count fails for p = an object, v = "},
	},
	// What is a duty, and what is not.
	"late": {
		header: "enum { LATE_MAX = 4 };\nt_u32 late_work(t_u32 n);\nt_u32 late_global(t_u32 n);\nt_u32 late_call(t_u32 n);\nt_u32 late_other(t_u32 n);\nt_u32 late_changed(t_u32 n);\nt_u32 late_enum(t_u32 n);\nt_u32 late_never(t_u32 n);\n",
		files: map[string]string{"late.c": `#include "late.h"
static t_u32 late_cap = 4U;
static t_bool late_small(t_u32 n) { return (n < 4U) ? T_TRUE : T_FALSE; }
t_u32 late_work(t_u32 n) { t_u32 r; r = n & 1U; t_assert(n < 4U); return r; }
t_u32 late_global(t_u32 n) { t_assert(n < late_cap); return n; }
t_u32 late_call(t_u32 n) { t_assert(late_small(n) == T_TRUE); return n; }
t_u32 late_other(t_u32 n) { t_u32 cap = late_work(3U) + 3U; t_assert(n < cap); return n; }
t_u32 late_changed(t_u32 n) { n &= 7U; t_assert(n < 4U); return n; }
t_u32 late_enum(t_u32 n) { t_assert(n < (t_u32)LATE_MAX); return n; }
t_u32 late_never(t_u32 n) { t_assert(n < 4U); t_assert(n > 8U); return 100U / n; }
`},
		test:  "(late_work(3U) == 1U) && (late_global(3U) == 3U) && (late_call(3U) == 3U) && (late_other(3U) == 3U) && (late_changed(3U) == 3U) && (late_enum(3U) == 3U)",
		every: []string{"late_enum"},
		nothing: map[string]string{"late_work": "it fails", "late_global": "it fails", "late_call": "it fails", "late_other": "it fails",
			"late_changed": "it fails", "late_never": "its duties allow no input at all"},
		duties: []string{"late_enum: n < (t_u32)LATE_MAX"},
		finds:  []string{"late.c:4 late_work", "late.c:5 late_global", "late.c:6 late_call", "late.c:7 late_other", "late.c:8 late_changed"},
	},
	// A duty of a function that it calls is no duty of its caller; loops, recursion,
	// functions of a board and tables of functions.
	"step": {
		unwind: 6,
		header: "t_u32 step_word(t_u32 n);\nt_u32 step_inner(t_u32 i);\nt_u32 step_outer(t_u32 i);\nt_u32 step_spin(t_u32 n);\nt_u32 step_hook(t_u32 n);\nt_u32 step_ops(t_u32 op, t_u32 v);\nt_u32 step_bad(t_u32 op, t_u32 v);\n",
		files: map[string]string{"step.c": `#include "step.h"
static t_u32 step_same(t_u32 v) { return v; }
static t_u32 step_low(t_u32 v) { return v & 1U; }
static t_u32 (* const step_table[2])(t_u32) = { step_same, step_low };
t_u32 step_inner(t_u32 i) { t_assert(i < 4U); return i; }
t_u32 step_outer(t_u32 i) { return step_inner(i); }
t_u32 step_spin(t_u32 n) { while (n != 0U) { } return n; }
t_u32 step_hook(t_u32 n) { return step_word(n) & 1U; }
t_u32 step_ops(t_u32 op, t_u32 v) { return (op < 2U) ? step_table[op](v) : 0U; }
t_u32 step_bad(t_u32 op, t_u32 v) { return step_table[op](v); }
`},
		test:   "(step_inner(0U) == 0U) && (step_outer(0U) == 0U) && (step_spin(0U) == 0U) && (step_hook(0U) == 0U) && (step_ops(1U, 3U) == 1U) && (step_bad(0U, 0U) == 0U)",
		every:  []string{"step_inner", "step_ops"},
		values: map[string]string{"step_spin": "a loop at step.c:7 needs more steps", "step_hook": "it calls step_word, which has no body in C"},
		nothing: map[string]string{
			"step_word": "no C source of the slice defines it", "step_outer": "it fails", "step_bad": "it fails"},
		duties: []string{"step_inner: i < 4U"},
		finds:  []string{"step.c:5 step_outer fails for i = ", "step.c:10 step_bad fails for op = "},
	},
	// An object of the slice whose address a function gives away, and one that
	// stays at home.
	"alias": {
		header: "t_u32 *alias_ref(void);\nvoid alias_lend(t_u32 **out);\nt_u32 alias_take(t_u32 *out);\nvoid alias_real(double *out);\n",
		files: map[string]string{"alias.c": `#include "alias.h"
static t_u32 alias_at = 0U;
static double alias_home = 0.5;
static const t_u32 alias_table[4] = { 2U, 3U, 5U, 7U };
t_u32 *alias_ref(void) { return &alias_at; }
void alias_lend(t_u32 **out) { if (out != NULL) { *out = &alias_at; } }
t_u32 alias_take(t_u32 *out)
{
    t_u32 r = 0U;
    if ((out != NULL) && (alias_at < 4U)) {
        *out = 9U;
        r = alias_table[alias_at];
    }
    return r;
}
void alias_real(double *out) { if (out != NULL) { *out = alias_home; } }
`},
		test:   "(alias_take(NULL) == 0U) && (*alias_ref() == 0U)",
		every:  []string{"alias_ref", "alias_lend", "alias_real"},
		values: map[string]string{"alias_take": "out may be the address of alias_at, which the slice uses itself"},
	},
	// The address of an object that stands in a variable of the header.
	"near": {
		header: "typedef struct { t_u32 at; } near_t;\nextern near_t *const near_now;\nt_u32 near_take(t_u32 *out);\n",
		files: map[string]string{"near.c": `#include "near.h"
static const t_u32 near_table[4] = { 2U, 3U, 5U, 7U };
static near_t near_home = { 0U };
near_t *const near_now = &near_home;
t_u32 near_take(t_u32 *out)
{
    t_u32 r = 0U;
    if ((out != NULL) && (near_home.at < 4U)) {
        *out = 9U;
        r = near_table[near_home.at];
    }
    return r;
}
`},
		test:   "(near_take(NULL) == 0U) && (near_now->at == 0U)",
		values: map[string]string{"near_take": "out may be the address of near_home, which the slice uses itself"},
	},
	// A call of <threads.h> hides no failure: the locks succeed, and what fails
	// after another one is in the reason.
	"tine": {
		tier:   contract.ComplianceC11Strict,
		shared: true,
		header: "t_u32 tine_look(t_u32 i);\nt_u32 tine_held(t_u32 i);\nt_u32 tine_good(t_u32 i);\nt_u32 tine_turn(t_u32 i);\n",
		files: map[string]string{"tine.c": `#include <threads.h>
#include "tine.h"
static const t_u32 tine_table[4] = { 2U, 3U, 5U, 7U };
static mtx_t tine_lock;
t_u32 tine_look(t_u32 i)
{
    t_u32 r = tine_table[i];
    (void)mtx_unlock(&tine_lock);
    return r;
}
t_u32 tine_held(t_u32 i)
{
    t_u32 r = 0U;
    if (mtx_lock(&tine_lock) == thrd_success) {
        r = tine_table[i];
        (void)mtx_unlock(&tine_lock);
    }
    return r;
}
t_u32 tine_good(t_u32 i)
{
    t_u32 r = 0U;
    if ((i < 4U) && (mtx_lock(&tine_lock) == thrd_success)) {
        r = tine_table[i];
        (void)mtx_unlock(&tine_lock);
    }
    return r;
}
t_u32 tine_turn(t_u32 i)
{
    thrd_yield();
    return tine_table[i];
}
`},
		test:   "(tine_look(0U) == 2U) && (tine_held(1U) == 3U) && (tine_good(2U) == 5U) && (tine_turn(3U) == 7U)",
		values: map[string]string{"tine_good": "the proof lets each such call succeed"},
		nothing: map[string]string{"tine_look": "it fails", "tine_held": "it fails",
			"tine_turn": "This may come from a call: it calls thrd_yield"},
		finds: []string{"tine.c:7 tine_look fails for i = ", "tine.c:15 tine_held fails for i = "},
	},
	// Helpers that stand in a header, and conversions without a cast.
	"hid": {
		header: "typedef enum { HID_A = 0, HID_B = 1 } hid_mode_t;\nt_u32 hid_whole(double v);\nt_u32 hid_port(void);\nt_u32 hid_times(double v);\nhid_mode_t hid_mode(double v);\nvoid hid_set(t_u32 *out);\n",
		files: map[string]string{
			"hid_low.h": `#ifndef HID_LOW_H
#define HID_LOW_H
#include "tartarus.h"
static const volatile t_u32 hid_reg = 0U;
static t_u32 hid_cut(double v) { return (t_u32)v; }
static t_u32 hid_in(void) { return hid_reg; }
static void hid_put(t_u32 *to) { *to = 1U; }
#endif /* HID_LOW_H */
`,
			"hid.c": `#include "hid.h"
#include "hid_low.h"
static const t_u32 hid_table[4] = { 2U, 3U, 5U, 7U };
t_u32 hid_whole(double v) { return hid_cut(v); }
t_u32 hid_port(void) { return (hid_in() < 4U) ? hid_table[hid_in()] : 0U; }
t_u32 hid_times(double v) { t_u32 r = 3U; r *= v; return r; }
hid_mode_t hid_mode(double v) { return (hid_mode_t)v; }
void hid_set(t_u32 *out) { if (out != NULL) { hid_put(out); } }
`},
		test:    "(hid_whole(2.5) == 2U) && (hid_port() == 2U) && (hid_times(2.0) == 6U) && (hid_mode(1.0) == HID_B)",
		every:   []string{"hid_set"},
		values:  map[string]string{"hid_port": "hid_reg, which another thread or a device can change", "hid_mode": "a floating value that becomes an enumeration"},
		nothing: map[string]string{"hid_whole": "it fails", "hid_times": "it fails"},
		finds:   []string{"hid_low.h:5 hid_whole fails for v = ", "hid.c:6 hid_times fails for v = "},
	},
	// Assembly in the text of a function, and a body in assembly that sets an
	// object of the slice.
	"inl": {
		tier:   contract.ComplianceGNU11Linux,
		header: "extern t_u32 inl_at;\nt_u32 inl_pick(t_u32 v);\nvoid inl_set(t_u32 v);\nt_u32 inl_moved(t_u32 v);\nt_u32 inl_errno(void);\nt_u32 inl_literal(void);\nt_u32 inl_reg(void);\nt_u32 inl_regs(t_u32 v);\n",
		files: map[string]string{
			"inl.c": `#include "inl.h"
#include <errno.h>
t_u32 inl_at = 0U;
static const t_u32 inl_table[4] = { 2U, 3U, 5U, 7U };
static t_u32 *const inl_buf = (t_u32[2]){ 0U, 0U };
t_u32 inl_pick(t_u32 v)
{
    t_u32 r = 0U;
    __asm__ __volatile__("movl %1, %0" : "=r"(r) : "r"(v));
    return inl_table[r];
}
t_u32 inl_moved(t_u32 v)
{
    inl_at = 0U;
    inl_set(v);
    return inl_table[inl_at];
}
t_u32 inl_errno(void) { return inl_table[errno]; }
t_u32 inl_literal(void) { return inl_table[inl_buf[0]]; }
t_u32 inl_reg(void) { return *(volatile const t_u32 *)0x40001000UL; }
t_u32 inl_regs(t_u32 v) { return *(volatile const t_u32 *)0x40001000UL & inl_table[v]; }
`,
			"inl_set.x86_64.S": "/* @tartarus-file version=" + version.Number + " schema=2 env=freestanding mem=no_alloc compliance=portable */\n    .text\n    .globl inl_set\n    .type inl_set, @function\ninl_set:\n    movl %edi, inl_at(%rip)\n    ret\n    .size inl_set, .-inl_set\n    .section .note.GNU-stack,\"\",@progbits\n"},
		// The prover does not see what assembly writes: a test that needs it, such as
		// inl_pick(3U) == 7U, has a main that never returns 0 there (CP 9.13m).
		test: "(inl_pick(0U) == 2U) && (inl_moved(0U) == 2U) && (inl_literal() == 2U)",
		values: map[string]string{"inl_pick": "inline assembly", "inl_moved": "it calls inl_set, whose body is assembly",
			"inl_errno": "errno", "inl_literal": "an object without a name"},
		nothing: map[string]string{"inl_set": "its body is assembly", "inl_reg": "it uses a fixed address", "inl_regs": "it fails"},
		finds:   []string{"inl.c:21 inl_regs fails for v = "},
	},
	// A public header that takes its functions from parts that say nothing alone.
	"frag": {
		header: "typedef t_u32 frag_word_t;\n#include \"frag_more.h\"\n#define FRAG_ENTRY(n) t_u32 frag_##n(t_u32 v);\n#include \"frag_list.def\"\n#undef FRAG_ENTRY\n",
		files: map[string]string{
			"frag_more.h":   "#ifndef FRAG_MORE_H\n#define FRAG_MORE_H\nfrag_word_t frag_word(frag_word_t v);\n#endif /* FRAG_MORE_H */\n",
			"frag_list.def": "FRAG_ENTRY(one)\nFRAG_ENTRY(two)\n",
			"frag.c": `#include "frag.h"
static const t_u32 frag_table[4] = { 2U, 3U, 5U, 7U };
frag_word_t frag_word(frag_word_t v) { return v & 3U; }
t_u32 frag_one(t_u32 v) { return frag_table[v & 3U]; }
t_u32 frag_two(t_u32 v) { return frag_table[v]; }
`},
		test:    "(frag_word(7U) == 3U) && (frag_one(3U) == 7U) && (frag_two(3U) == 7U)",
		every:   []string{"frag_word", "frag_one"},
		nothing: map[string]string{"frag_two": "it fails"},
		finds:   []string{"frag.c:5 frag_two fails for v = "},
	},
	// A name that a header of the runtime declares first belongs to the slice
	// whose own header declares it too, as the functions of core/t_fixed do.
	"again": {
		header: "t_q15 t_q15_shr(t_q15 a, t_u32 n);\nt_u32 again_at(t_u32 v);\n",
		files:  map[string]string{"again.c": "#include \"again.h\"\nstatic const t_u32 again_table[4] = { 2U, 3U, 5U, 7U };\nt_q15 t_q15_shr(t_q15 a, t_u32 n) { return (n > 15U) ? (t_q15)0 : a; }\nt_u32 again_at(t_u32 v) { return again_table[v & 3U]; }\n"},
		test:   "(t_q15_shr((t_q15)1, 0U) == (t_q15)1) && (again_at(3U) == 7U)",
		every:  []string{"t_q15_shr", "again_at"},
	},
	// An object that some path reads before it is written there is the caller's; one
	// that is written on every path, or wherever it exists, is not.
	"next": {
		header: "t_u32 next_at(t_u32 v, t_u32 *at);\nt_u32 next_both(t_u32 v, t_u32 *at);\nt_u32 next_case(t_u32 v, t_u32 *at);\nt_u32 next_null(t_u32 *at);\nt_u32 next_ways(t_u32 v, t_u32 *at);\nt_u32 next_side(t_u32 v, t_u32 *at);\nt_u32 next_open(t_u32 v, t_u32 *at);\n",
		files: map[string]string{"next.c": `#include "next.h"
static const t_u32 next_table[4] = { 2U, 3U, 5U, 7U };
t_u32 next_at(t_u32 v, t_u32 *at)
{
    t_u32 r;
    t_assert(at != NULL);
    if (v == 0U) { *at = 0U; }
    r = next_table[*at];
    *at = (*at + 1U) & 3U;
    return r;
}
t_u32 next_both(t_u32 v, t_u32 *at)
{
    t_assert(at != NULL);
    if (v < 4U) { *at = v; } else { *at = 4U; }
    return next_table[*at];
}
t_u32 next_case(t_u32 v, t_u32 *at)
{
    t_u32 r = 0U;
    t_assert(at != NULL);
    switch (v) {
    case 0U: *at = 0U; break;
    case 1U: r = next_table[*at]; break;
    default: break;
    }
    return r;
}
t_u32 next_null(t_u32 *at)
{
    t_u32 r = 0U;
    if (at != NULL) { *at = 4U; }
    if (at != NULL) { r = next_table[*at]; }
    return r;
}
t_u32 next_ways(t_u32 v, t_u32 *at)
{
    t_assert(at != NULL);
    switch (v) {
    case 0U: *at = 0U; break;
    default: *at = 9U; break;
    }
    return next_table[*at];
}
t_u32 next_side(t_u32 v, t_u32 *at)
{
    t_assert(at != NULL);
    if (v > 8U) { return 0U; } else { *at = v; }
    return next_table[*at];
}
t_u32 next_open(t_u32 v, t_u32 *at)
{
    t_assert(at != NULL);
    switch (v) {
    case 0U: *at = 0U; break;
    default: break;
    }
    return next_table[*at];
}
`},
		test:   "test_next() == T_TRUE",
		values: map[string]string{"next_at": "may be none that a caller has", "next_case": "may be none that a caller has", "next_open": "may be none that a caller has"},
		nothing: map[string]string{
			"next_both": "it fails", "next_null": "it fails", "next_ways": "it fails", "next_side": "it fails"},
		finds: []string{"next.c:16 next_both fails for v = ", "next.c:33 next_null fails for at = an object",
			"next.c:43 next_ways fails for v = ", "next.c:49 next_side fails for v = "},
	},
	// What only a harness defines is no function of the slice.
	"board": {
		header: "t_u32 board_word(t_u32 n);\nt_u32 board_low(const t_u32 *p);\nt_u32 board_high(const t_u32 *p);\n",
		files: map[string]string{
			"board.c": `#include "board.h"
t_u32 board_low(const t_u32 *p) { return *p & 1U; }
t_u32 board_high(const t_u32 *p) { return *p >> 1U; }
`,
			"formal_board.c": `#include "board.h"
t_u32 board_word(t_u32 n) { return n; }
int main(void)
{
    t_u32 one = 1U;
    t_assert(board_word(3U) == 3U);
    t_assert(board_low(&one) == 1U);
    return 0;
}
`},
		proofs:  []string{"formal_board.c"},
		test:    "test_board() == T_TRUE",
		values:  map[string]string{"board_low": "p points to an object that the function reads"},
		nothing: map[string]string{"board_word": "no C source of the slice defines it", "board_high": "p points to an object that the function reads"},
	},
	// The prover ends in the middle of its coverage report at these operations.
	"sync": {
		tier:   contract.ComplianceGNU11Linux,
		header: "t_u32 sync_next(void);\n",
		files: map[string]string{
			"sync.c": `#include "sync.h"
static t_u32 sync_word = 0U;
t_u32 sync_next(void) { return __sync_fetch_and_add(&sync_word, 1U) & 3U; }
`,
			"formal_sync.c": `#include "sync.h"
int main(void)
{
    t_assert(sync_next() == 5U);
    return 0;
}
`},
		proofs: []string{"formal_sync.c"},
		test:   "sync_next() == 0U",
		values: map[string]string{"sync_next": "only in the state that the program starts with"}, // the word goes past its last value
		fails:  []string{"formal_sync.c:4 "},
	},
	// A lock that only another function makes: the finding stands at the slice's
	// own line, and names the runtime's.
	"lend": {
		shared: true,
		header: "#include \"tartarus_sync.h\"\nt_bool lend_init(void);\nt_u32 lend_take(t_u32 v);\nt_u32 lend_ask(t_u32 v);\n",
		files: map[string]string{"lend.c": `#include "lend.h"
static t_mutex_t lend_lock;
static t_bool lend_made = T_FALSE;
t_bool lend_init(void)
{
    lend_made = (t_mutex_init(&lend_lock) == 0) ? T_TRUE : T_FALSE;
    return lend_made;
}
t_u32 lend_take(t_u32 v)
{
    t_mutex_lock(&lend_lock);
    t_mutex_unlock(&lend_lock);
    return v;
}
t_u32 lend_ask(t_u32 v) { return (lend_made == T_TRUE) ? lend_take(v) : 0U; }
`},
		test:    "(lend_ask(1U) == 0U) && (lend_init() == T_TRUE) && (lend_ask(1U) == 1U)",
		every:   []string{"lend_init"},
		values:  map[string]string{"lend_ask": "only in the state that the program starts with"},
		nothing: map[string]string{"lend_take": "it fails"},
		finds:   []string{"lend.c:11 lend_take fails for v = 0: the assertion (m->initialized == 1) is false at include/tartarus_sync_single.c:"},
	},
	// One function of each shape of a parameter.
	"shape": {
		header: "typedef struct { t_u8 a; t_u32 b; } shape_pad_t;\ntypedef struct { t_u8 *buf; t_u32 len; } shape_view_t;\ntypedef enum { SHAPE_A = 0, SHAPE_B = 1 } shape_mode_t;\n" +
			"void shape_deep(t_u8 *out);\nvoid shape_keep(t_u32 *out);\nvoid shape_pad(shape_pad_t *out);\nvoid shape_init(shape_view_t *out);\nt_u32 shape_len(shape_view_t v);\nt_u32 shape_tick(volatile t_u32 *w);\nt_u32 shape_mode(shape_mode_t m);\nt_u32 shape_flag(t_bool b);\nt_u32 shape_none(t_u32 n);\n",
		files: map[string]string{"shape.c": `#include "shape.h"
static t_u32 *shape_kept = NULL;
static const t_u32 shape_table[2] = { 2U, 3U };
static void shape_put(t_u8 *at, t_u32 n) { at[n] = 1U; }
void shape_deep(t_u8 *out) { shape_put(out, 1U); }
void shape_keep(t_u32 *out) { *out = 0U; shape_kept = out; }
void shape_pad(shape_pad_t *out) { if (out != NULL) { out->a = 1U; out->b = 2U; } }
void shape_init(shape_view_t *out) { t_assert(out != NULL); out->buf = NULL; out->len = 0U; }
t_u32 shape_len(shape_view_t v) { return v.len; }
t_u32 shape_tick(volatile t_u32 *w) { return *w; }
t_u32 shape_mode(shape_mode_t m) { return shape_table[m]; }
t_u32 shape_flag(t_bool b) { return shape_table[b]; }
`},
		test:  "(shape_mode(SHAPE_B) == 3U) && (shape_flag(T_TRUE) == 3U)",
		every: []string{"shape_pad", "shape_init"},
		nothing: map[string]string{"shape_deep": "points to more than one object, or is kept", "shape_keep": "points to more than one object, or is kept",
			"shape_len": "holds an address", "shape_tick": "points to a volatile object", "shape_none": "no C source of the slice defines it",
			"shape_mode": "it fails", "shape_flag": "it fails"},
		duties: []string{"shape_init: out != NULL"},
		finds:  []string{"shape.c:11 shape_mode fails for m = ", "shape.c:12 shape_flag fails for b = "},
	},
}

// inputTests are the helpers that a test program needs beside its condition.
var inputTests = map[string]string{
	"pile":  "static t_bool test_pile(void)\n{\n    pile_t p;\n    t_u8 b[2];\n    pile_init(&p);\n    pile_push(&p, 7U);\n    pile_count(&p, 1U);\n    pile_two(b);\n    return ((p.item[0] == 7U) && (b[1] == 2U)) ? T_TRUE : T_FALSE;\n}\n",
	"step":  "t_u32 step_word(t_u32 n)\n{\n    return n;\n}\n",
	"next":  "static t_bool test_next(void)\n{\n    t_u32 at = 0U;\n    return ((next_at(0U, &at) == 2U) && (next_both(3U, &at) == 7U) && (next_case(0U, &at) == 0U) && (next_open(0U, &at) == 2U)) ? T_TRUE : T_FALSE;\n}\n",
	"board": "t_u32 board_word(t_u32 n)\n{\n    return n;\n}\nstatic t_bool test_board(void)\n{\n    t_u32 v = 3U;\n    return ((board_word(3U) == 3U) && (board_low(&v) == 1U) && (board_high(&v) == 1U)) ? T_TRUE : T_FALSE;\n}\n",
}

func (s inputSlice) write(t *testing.T, root, dir, name string) {
	t.Helper()
	put := func(file, text string) {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	guard := strings.ToUpper(name) + "_H"
	put(name+".h", "#ifndef "+guard+"\n#define "+guard+"\n#include \"tartarus.h\"\n"+s.header+"#endif /* "+guard+" */\n")
	put("test_"+name+".c", "#include \""+name+".h\"\n"+inputTests[name]+"int main(void)\n{\n    return ("+s.test+") ? 0 : 1;\n}\n")
	var sources []string
	for file, text := range s.files {
		put(file, text)
		if (strings.HasSuffix(file, ".c") || strings.HasSuffix(file, ".S")) && !slices.Contains(s.proofs, file) {
			sources = append(sources, file)
		}
	}
	slices.Sort(sources)
	m := map[string]any{
		"schema_version": 2, "tartarus_version": version.Number, "name": name, "mode": "greenfield", "triage": "tartarus_core", "kind": "library",
		"purpose": "One slice of TestEveryInputE2E", "env": "freestanding", "concurrency": "pure", "memory": "no_alloc", "compliance": contract.CompliancePortable,
		"header": name + ".h", "sources": sources, "tests": []string{"test_" + name + ".c"}, "cbmc_unwind": max(s.unwind, 6),
		"unverified_boundary": "none", "max_retries": 10, "max_amendments": 3,
	}
	if s.tier != "" {
		m["compliance"], m["compliance_reason"] = s.tier, "something that C89 does not have"
	}
	if s.proofs != nil {
		m["formal_harnesses"] = s.proofs
	}
	if s.shared {
		m["env"], m["concurrency"] = "hosted", "concurrent"
	}
	if s.when != nil {
		m["source_when"] = s.when
	}
	var deps []string
	for _, dep := range s.deps {
		at := filepath.Join(filepath.Dir(dir), dep)
		copyLockedSlice(t, filepath.Join(root, "core", dep), at)
		deps = append(deps, "../"+dep)
	}
	if deps != nil {
		m["deps"] = deps
	}
	raw, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	put(contract.ManifestFilename, string(raw))
}

// problems compares a report with what the slice has to give.
func (s inputSlice) problems(rep diag.Report) []string {
	var out []string
	i := slices.IndexFunc(rep.Gates, func(g diag.GateResult) bool { return g.Name == "L5-cbmc" })
	if i < 0 || rep.Gates[i].Functions == nil {
		return []string{fmt.Sprintf("no numbers: %+v %+v", rep.Gates, rep.Diagnostics)}
	}
	g, f := rep.Gates[i], rep.Gates[i].Functions
	if got, want := [4]int{f.Exported, f.EveryInput, f.TestValues, f.NotAtAll}, [4]int{len(s.every) + len(s.values) + len(s.nothing), len(s.every), len(s.values), len(s.nothing)}; got != want {
		out = append(out, fmt.Sprintf("numbers %v, want %v", got, want))
	}
	for state, names := range map[string]map[string]string{diag.ProvedTestValues: s.values, diag.ProvedNothing: s.nothing} {
		for name, why := range names {
			if !slices.ContainsFunc(f.Gaps, func(gap diag.FunctionGap) bool {
				return gap.Function == name && gap.Proved == state && strings.Contains(gap.Why, why)
			}) {
				out = append(out, fmt.Sprintf("%s is not %s for %q", name, state, why))
			}
		}
	}
	for _, name := range s.every {
		if slices.ContainsFunc(f.Gaps, func(gap diag.FunctionGap) bool { return gap.Function == name }) {
			out = append(out, name+" is not proved for every input")
		}
	}
	matched := func(what string, want, got []string) {
		for _, w := range want {
			if !slices.ContainsFunc(got, func(g string) bool { return strings.HasPrefix(g, w) }) {
				out = append(out, fmt.Sprintf("no %s %q", what, w))
			}
		}
		if len(got) != len(want) {
			out = append(out, fmt.Sprintf("%d of %s, want %d: %q", len(got), what, len(want), got))
		}
	}
	// In Tier 0 a function that no proof reaches is a finding too, unless it has one
	// of its own already (CP 9.13m).
	var duties, finds, fails, unreached, outside []string
	for name, why := range s.nothing {
		if s.tier == "" && !strings.HasPrefix(why, "it fails") && !slices.ContainsFunc(s.finds, func(f string) bool { return strings.Contains(f, " "+name+" fails") }) {
			outside = append(outside, "No proof reaches "+name+" (")
		}
	}
	for _, d := range f.Duties {
		duties = append(duties, d.Function+": "+d.Condition)
	}
	for _, d := range rep.Diagnostics {
		switch line := fmt.Sprintf("%s:%d %s", d.File, d.Line, d.Message); d.RuleID {
		case "T-L5-EVERY-INPUT":
			finds = append(finds, line)
		case "T-L5-CBMC":
			fails = append(fails, line)
		case "T-L5-UNREACHED":
			unreached = append(unreached, d.Message)
		default:
			out = append(out, "another rule: "+d.RuleID+" "+line)
		}
	}
	matched("duty", s.duties, duties)
	matched("finding", s.finds, finds)
	matched("finding of a written proof", s.fails, fails)
	matched("function outside every proof", outside, unreached)
	if (g.Status == diag.StatusFail) != (len(s.finds)+len(s.fails)+len(outside) > 0) {
		out = append(out, "the gate says "+g.Status)
	}
	if len(out) > 0 {
		raw, _ := json.MarshalIndent(f, "", " ")
		out = append(out, string(raw))
	}
	return out
}

// TestEveryInputE2E (CP 9.13l) runs L5-cbmc on slices without a proof harness
// whose functions must each land in the right group, with the real tools.
// Not a transcript: the slices are made here, each in a folder of its own beside
// the others, and the numbers and reasons are compared as sets.
func TestEveryInputE2E(t *testing.T) {
	t.Parallel()
	bin, image, root := requireE2E(t)
	for name, s := range inputSlices {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := filepath.Join(t.TempDir(), name)
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			s.write(t, root, dir, name)
			lockSliceDir(t, dir)
			_, rep, raw := runTartarusJSON(t, bin, "check", dir, "--phase", "verify", "--only", "L5-cbmc", "--image", image, "--json")
			for _, p := range s.problems(rep) {
				t.Error(p)
			}
			if t.Failed() && testing.Verbose() {
				t.Log(raw)
			}
		})
	}
}
