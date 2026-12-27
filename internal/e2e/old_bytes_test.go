package e2e

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/itsAndrewHolder/Tartarus/internal/contract"
	"github.com/itsAndrewHolder/Tartarus/internal/diag"
)

// oldBytesHeader is what a user's own header offers: functions that take bytes
// and a length, views, and one that hands out a buffer to fill.
const oldBytesHeader = `#ifndef PROBE_H
#define PROBE_H
#include "tartarus.h"
typedef struct { t_u8 kind; t_u32 size; } rec_t;
typedef struct { t_u32 size; t_u8 kind; } tail_t;
typedef struct { t_u32 id; rec_t in; } nest_t;
typedef struct { t_u32 a; t_u32 b; } tight_t;
typedef struct { t_u8 a; t_u8 b; t_u8 c; } bytes_t;
typedef struct { unsigned int low : 3; unsigned int high : 7; } flags_t;
typedef union { t_u8 one; t_u32 all; } choice_t;
typedef struct { t_u32 used; t_u8 data[64]; } store_t;
extern t_u32 out(const t_u8 *bytes, t_u32 n);
extern t_u32 outv(t_bytes_t v);
extern t_u32 outp(const t_bytes_t *v);
extern t_u32 fill(t_u8 *bytes, t_u32 n);
extern t_u32 fill_rec(rec_t *r);
extern t_u32 show(const rec_t *r);
extern t_u32 find(const t_u8 *base, t_u32 count, t_u32 size, t_u32 (*cmp)(const t_u8 *a, const t_u8 *b));
extern t_u32 raw_send(const void *p, t_u32 n);
extern t_u32 raw_keep(store_t *s, const void *p, t_u32 n);
extern t_bytes_t view(const t_u8 *p, t_u32 n);
extern t_u32 receive(t_bytes_mut_t to);
extern void bit_clear(void *p, t_u32 bit);
#endif
`

// oldBytesSource holds the ways in which old bytes leave that every C tier has,
// and beside each one right code that looks like it. A line with /*@pad*/ is a
// T-L1-PADDING-LEAK, one with /*@old*/ a T-L1-OLD-BYTES, every other is clean.
const oldBytesSource = `#include "probe.h"
#define LEN(x) ((t_u32)sizeof(x))
static rec_t kept;
static rec_t remade;
static const rec_t table[2] = { { 1U, 2U }, { 3U, 4U } };
t_u32 inner(t_u32 a) { rec_t r; r.kind = 1U; r.size = a; return out((const t_u8 *)&r, LEN(r)); /*@pad*/ }
t_u32 tail(t_u32 a) { tail_t r; r.kind = 1U; r.size = a; return out((const t_u8 *)&r, LEN(r)); /*@pad*/ }
t_u32 nested(t_u32 a) { nest_t r; r.id = 1U; r.in.kind = 1U; r.in.size = a; return out((const t_u8 *)&r, LEN(r)); /*@pad*/ }
t_u32 list(t_u32 a) { rec_t r = { 1U, 2U }; r.size = a; return out((const t_u8 *)&r, LEN(r)); /*@pad*/ }
t_u32 list_zero(void) { rec_t r = { 0U, 0U }; return out((const t_u8 *)&r, LEN(r)); /*@pad*/ }
t_u32 bits(void) { flags_t f; f.low = 1U; f.high = 2U; return out((const t_u8 *)&f, LEN(f)); /*@pad*/ }
t_u32 one_of(void) { choice_t c; c.one = 1U; return out((const t_u8 *)&c, LEN(c)); /*@pad*/ }
t_u32 all_of(void) { choice_t c; c.all = 1U; return out((const t_u8 *)&c, LEN(c)); }
t_u32 all_then_one(void) { choice_t c; c.all = 0U; c.one = 1U; return out((const t_u8 *)&c, LEN(c)); }
t_u32 full(void) { tight_t t; t.a = 1U; t.b = 2U; return out((const t_u8 *)&t, LEN(t)); }
t_u32 full_bytes(void) { bytes_t t; t.a = 1U; t.b = 2U; t.c = 3U; return out((const t_u8 *)&t, LEN(t)); }
t_u32 zeroed(t_u32 a) { rec_t r; t_secure_zero(&r, sizeof(r)); r.kind = 1U; r.size = a; return out((const t_u8 *)&r, LEN(r)); }
t_u32 zeroed_half(t_u32 a) { rec_t r; t_secure_zero(&r, 1U); r.kind = 1U; r.size = a; return out((const t_u8 *)&r, LEN(r)); /*@pad*/ }
t_u32 zeroed_once(t_u32 a) { rec_t r; if (a > 1U) { t_secure_zero(&r, sizeof(r)); } r.kind = 1U; r.size = a; return out((const t_u8 *)&r, LEN(r)); /*@pad*/ }
t_u32 zeroed_too_late(t_u32 a) { rec_t r; t_u32 n; r.kind = 1U; r.size = a; n = out((const t_u8 *)&r, LEN(r)); /*@pad*/
    t_secure_zero(&r, sizeof(r)); return n; }
t_u32 zeroed_then_copied(const rec_t *from) { rec_t r; t_secure_zero(&r, sizeof(r)); r = *from; return out((const t_u8 *)&r, LEN(r)); /*@pad*/ }
t_u32 zeroed_copy(t_u32 a) { rec_t r; rec_t s; t_secure_zero(&r, sizeof(r)); t_secure_zero(&s, sizeof(s)); s.size = a; r = s; return out((const t_u8 *)&r, LEN(r)); }
t_u32 zeroed_by_bytes(t_u32 a) { rec_t r; t_u8 *p = (t_u8 *)&r; t_u32 i; for (i = 0U; i < LEN(r); ++i) { p[i] = 0U; } r.kind = 1U; r.size = a; return out(p, LEN(r)); }
static void clear(t_u8 *p, t_u32 n) { t_u32 i; for (i = 0U; i < n; ++i) { p[i] = 0U; } }
static void set_up(rec_t *r, t_u32 a) { if (r != NULL) { t_secure_zero(r, sizeof(*r)); r->kind = 1U; r->size = a; } }
static void set_only(rec_t *r, t_u32 a) { r->kind = 1U; r->size = a; }
static void set_all(rec_t *r, t_u32 a) { rec_t s; s.kind = 1U; s.size = a; *r = s; }
t_u32 zeroed_by_helper(t_u32 a) { rec_t r; clear((t_u8 *)&r, LEN(r)); r.kind = 1U; r.size = a; return out((const t_u8 *)&r, LEN(r)); }
t_u32 zeroed_in_helper(t_u32 a) { rec_t r; set_up(&r, a); return out((const t_u8 *)&r, LEN(r)); }
t_u32 set_in_helper(t_u32 a) { rec_t r; set_only(&r, a); return out((const t_u8 *)&r, LEN(r)); /*@pad*/ }
t_u32 replaced_in_helper(t_u32 a) { rec_t r; t_secure_zero(&r, sizeof(r)); set_all(&r, a); return out((const t_u8 *)&r, LEN(r)); /*@pad*/ }
t_u32 given(const rec_t *r) { return out((const t_u8 *)r, LEN(*r)); /*@pad*/ }
t_u32 by_value(rec_t r) { return out((const t_u8 *)&r, LEN(r)); /*@pad*/ }
t_u32 of_static(t_u32 a) { kept.kind = 1U; kept.size = a; return out((const t_u8 *)&kept, LEN(kept)); }
t_u32 of_table(void) { return out((const t_u8 *)table, LEN(table)); }
t_u32 of_remade(const rec_t *r) { remade = *r; return out((const t_u8 *)&remade, LEN(remade)); /*@pad*/ }
t_u32 of_remade_later(void) { return out((const t_u8 *)&remade, LEN(remade)); /*@pad*/ }
t_u32 one_member(t_u32 a) { rec_t r; r.kind = 1U; r.size = a; return out((const t_u8 *)&r.size, LEN(r.size)); }
t_u32 first_bytes(t_u32 a) { rec_t r; r.kind = 1U; r.size = a; return out((const t_u8 *)&r, 1U); }
t_u32 sum_of_members(t_u32 a) { rec_t r; r.kind = 1U; r.size = a; return out((const t_u8 *)&r, LEN(r.kind) + LEN(r.size)); /*@pad*/ }
t_u32 through_view(t_u32 a) { rec_t r; t_bytes_t v; r.kind = 1U; r.size = a; v.ptr = (const t_u8 *)&r; v.len = LEN(r); return outv(v); /*@pad*/ }
t_u32 through_view_ptr(t_u32 a) { rec_t r; t_bytes_t v; r.kind = 1U; r.size = a; v.ptr = (const t_u8 *)&r; v.len = LEN(r); return outp(&v); /*@pad*/ }
t_u32 through_made_view(t_u32 a) { rec_t r; r.kind = 1U; r.size = a; return outv(view((const t_u8 *)&r, LEN(r))); /*@pad*/ }
t_u32 view_of_member(t_u32 a) { rec_t r; t_bytes_t v; r.kind = 1U; r.size = a; v.ptr = (const t_u8 *)&r.size; v.len = LEN(r.size); return outv(v); }
t_u32 through_pointer(t_u32 a) { rec_t r; const t_u8 *p = (const t_u8 *)&r; r.kind = 1U; r.size = a; return out(p, LEN(r)); /*@pad*/ }
t_u32 through_hook(t_u32 a, t_u32 (*hook)(const t_u8 *p, t_u32 n)) { rec_t r; r.kind = 1U; r.size = a; return hook((const t_u8 *)&r, LEN(r)); /*@pad*/ }
t_u32 named_send(t_u32 a) { rec_t r; r.kind = 1U; r.size = a; return raw_send(&r, LEN(r)); /*@pad*/ }
t_u32 kept_in_memory(store_t *s, t_u32 a) { rec_t r; r.kind = 1U; r.size = a; return raw_keep(s, &r, LEN(r)); }
t_u32 with_callback(t_u32 (*cmp)(const t_u8 *a, const t_u8 *b)) { rec_t r[2]; r[0] = table[0]; r[1] = table[1]; return find((const t_u8 *)r, 2U, LEN(r[0]), cmp); }
t_u32 as_record(t_u32 a) { rec_t r; r.kind = 1U; r.size = a; return show(&r); }
rec_t copied(t_u32 a) { rec_t r; rec_t s; r.kind = 1U; r.size = a; s = r; return s; }
static t_u32 hash(const t_u8 *p, t_u32 n) { t_u32 h = 5381U; t_u32 i; for (i = 0U; i < n; ++i) { h = (h * 33U) ^ (t_u32)p[i]; } return h; }
static t_u32 hash_down(const t_u8 *p, t_u32 n) { t_u32 h = 5381U; while (n > 0U) { h = (h * 33U) ^ (t_u32)*p; ++p; --n; } return h; }
t_u32 hashed(t_u32 a) { rec_t r; r.kind = 1U; r.size = a; return hash((const t_u8 *)&r, LEN(r)); /*@pad*/ }
t_u32 hashed_down(t_u32 a) { rec_t r; r.kind = 1U; r.size = a; return hash_down((const t_u8 *)&r, LEN(r)); /*@pad*/ }
t_u32 hashed_member(t_u32 a) { rec_t r; r.kind = 1U; r.size = a; return hash((const t_u8 *)&r.size, LEN(r.size)); }
t_u32 hashed_here(t_u32 a) { rec_t r; const t_u8 *p = (const t_u8 *)&r; t_u32 h = 0U; t_u32 i; r.kind = 1U; r.size = a;
    for (i = 0U; i < LEN(r); ++i) { h = (h * 33U) ^ (t_u32)p[i]; /*@pad*/ }
    return h; }
t_u32 same(const rec_t *a, const rec_t *b) { const t_u8 *p = (const t_u8 *)a; const t_u8 *q = (const t_u8 *)b; t_u32 i; t_u32 n = 0U;
    for (i = 0U; i < LEN(*a); ++i) { if (p[i] != q[i]) { n = 1U; } /*@pad*/ }
    return n; }
t_u32 same_members(const rec_t *a, const rec_t *b) { return ((a->kind == b->kind) && (a->size == b->size)) ? 1U : 0U; }
void swap(rec_t *a, rec_t *b) { t_u8 *p = (t_u8 *)a; t_u8 *q = (t_u8 *)b; t_u32 i;
    for (i = 0U; i < LEN(*a); ++i) { t_u8 t = p[i]; p[i] = q[i]; q[i] = t; } }
void to_buffer(t_bytes_mut_t to, t_u32 a) { rec_t r; const t_u8 *p = (const t_u8 *)&r; t_u32 i; r.kind = 1U; r.size = a;
    for (i = 0U; i < LEN(r); ++i) { to.ptr[i] = p[i]; /*@pad*/ } }
static void put(t_u8 *to, const t_u8 *from, t_u32 n) { t_u32 i; for (i = 0U; i < n; ++i) { to[i] = from[i]; } }
void to_buffer_by_helper(t_u8 *to, t_u32 a) { rec_t r; r.kind = 1U; r.size = a; put(to, (const t_u8 *)&r, LEN(r)); /*@pad*/ }
t_u32 to_local_by_helper(t_u32 a) { rec_t r; t_u8 b[sizeof(rec_t)]; r.kind = 1U; r.size = a; put(b, (const t_u8 *)&r, LEN(r)); return out(b, LEN(b)); /*@pad*/ }
t_u32 to_record_by_helper(rec_t *to, t_u32 a) { rec_t r; r.kind = 1U; r.size = a; put((t_u8 *)to, (const t_u8 *)&r, LEN(r)); return to->size; }
void members_to_buffer(t_u8 *to, const rec_t *r) { to[0] = r->kind; to[1] = (t_u8)(r->size & 0xFFU); to[2] = (t_u8)((r->size >> 8) & 0xFFU); }
t_u32 many(t_u32 n) { rec_t r[4]; t_u32 i; for (i = 0U; i < 4U; ++i) { r[i].kind = 1U; r[i].size = n; } return out((const t_u8 *)r, LEN(r)); /*@pad*/ }
t_u32 many_zeroed(t_u32 n) { rec_t r[4]; t_u32 i; for (i = 0U; i < 4U; ++i) { t_secure_zero(&r[i], sizeof(r[i])); r[i].kind = 1U; r[i].size = n; } return out((const t_u8 *)r, LEN(r)); }
t_u32 unset(t_u32 a) { tight_t t; t.a = a; return out((const t_u8 *)&t, LEN(t)); /*@old*/ }
t_u32 unset_once(t_u32 a) { tight_t t; t.a = a; if (a > 3U) { t.b = 1U; } return out((const t_u8 *)&t, LEN(t)); /*@old*/ }
t_u32 set_both(t_u32 a) { tight_t t; t.a = a; if (a > 3U) { t.b = 1U; } else { t.b = 2U; } return out((const t_u8 *)&t, LEN(t)); }
t_u32 rest(void) { t_u8 b[8]; b[0] = 1U; b[1] = 2U; return out(b, LEN(b)); /*@old*/ }
t_u32 rest_not_sent(void) { t_u8 b[8]; b[0] = 1U; b[1] = 2U; return out(b, 2U); }
t_u32 rest_by_loop(void) { t_u8 b[8]; t_u32 i; for (i = 0U; i < 3U; ++i) { b[i] = 1U; } return out(b, LEN(b)); /*@old*/ }
t_u32 all_by_loop(void) { t_u8 b[8]; t_u32 i; for (i = 0U; i < LEN(b); ++i) { b[i] = 1U; } return out(b, LEN(b)); }
t_u32 all_by_two_loops(t_u32 n) { t_u8 b[8]; t_u32 i; for (i = 0U; (i < n) && (i < 8U); ++i) { b[i] = 1U; } for (; i < 8U; ++i) { b[i] = 0U; } return out(b, LEN(b)); }
t_u32 some_by_loop(const t_u8 *p, t_u32 n) { t_u8 b[8]; t_u32 i; for (i = 0U; i < n; ++i) { b[i] = p[i]; } return out(b, LEN(b)); /*@old*/ }
t_u32 some_counted(const t_u8 *p, t_u32 n) { t_u8 b[8]; t_u32 i; for (i = 0U; i < n; ++i) { b[i] = p[i]; } return out(b, n); }
t_u32 some_checked(const t_u8 *p, t_u32 n) { t_u8 b[8]; t_u32 i; if (n != 8U) { return 0U; } for (i = 0U; i < n; ++i) { b[i] = p[i]; } return out(b, LEN(b)); }
t_u32 backwards(t_u32 v) { t_u8 b[4]; t_u32 i = 4U; while (i > 0U) { --i; b[i] = (t_u8)(v & 0xFFU); v >>= 8; } return out(b, LEN(b)); }
t_u32 none(void) { t_u8 b[8]; return out(b, LEN(b)); /*@old*/ }
t_u32 filled(void) { t_u8 b[8]; (void)fill(b, LEN(b)); return out(b, LEN(b)); }
t_u32 filled_half(void) { t_u8 b[8]; (void)fill(b, 4U); return out(b, LEN(b)); /*@old*/ }
t_u32 filled_rec(void) { rec_t r; (void)fill_rec(&r); return out((const t_u8 *)&r, LEN(r)); /*@pad*/ }
t_u32 words(t_u32 a) { t_u32 w[2]; w[0] = a; w[1] = a; return out((const t_u8 *)w, LEN(w)); }
typedef struct { t_u8 kind; t_u32 size; char name[8]; t_u8 grid[2][4]; t_u32 used; t_u8 state; } long_t;
static t_u32 name_of(const long_t *r) { return hash((const t_u8 *)r->name, r->used); }
t_u32 part_array(const long_t *r) { return hash((const t_u8 *)r->name, r->used); }
t_u32 part_in_helper(void) { long_t r; r.used = 1U; r.name[0] = 'a'; return name_of(&r); }
t_u32 part_by_steps(void) { long_t r; const char *p = r.name; t_u32 h = 0U; r.name[0] = 'a'; r.name[1] = '\0'; while (*p != '\0') { h = (h * 33U) ^ (t_u32)(t_u8)*p; ++p; } return h; }
void part_grid(t_u8 *to, const long_t *r, t_u32 f, t_u32 n) { t_u32 i; for (i = 0U; i < n; ++i) { to[i] = r->grid[f][n + i]; } }
t_u32 part_and_more(void) { long_t r; r.used = 1U; return hash((const t_u8 *)r.name, LEN(r) - 8U); /*@pad*/ }
t_u32 every_second(void) { t_u8 b[8]; t_u32 i; for (i = 0U; i < LEN(b); i += 2U) { b[i] = 1U; } return out(b, LEN(b)); /*@old*/ }
t_u32 both_of_two(void) { t_u8 b[8]; t_u32 i; for (i = 0U; i < LEN(b); i += 2U) { b[i] = 1U; b[i + 1U] = 2U; } return out(b, LEN(b)); }
t_u32 second_first(void) { t_u8 b[8]; t_u32 i; for (i = 0U; i < LEN(b); i += 2U) { b[i + 1U] = 1U; b[i] = 2U; } return out(b, LEN(b)); }
t_u32 one_element(t_u32 i) { t_u8 b[8]; if (i >= LEN(b)) { return 0U; } b[i] = 1U; return out(b, LEN(b)); /*@old*/ }
t_u32 one_more(t_u32 i) { t_u8 b[8] = { 0U }; if (i >= LEN(b)) { return 0U; } b[i] = 1U; return out(b, LEN(b)); }
static void set_one(t_u8 *b, t_u32 i) { b[i] = 1U; }
t_u32 each_by_helper(void) { t_u8 b[8]; t_u32 i; for (i = 0U; i < LEN(b); ++i) { set_one(b, i); } return out(b, LEN(b)); }
static void only_a(tight_t *t, t_u32 a) { t->a = a; }
static void only_b(tight_t *t, t_u32 b) { t->b = b; }
t_u32 half_by_helper(t_u32 a) { tight_t t; only_a(&t, a); return out((const t_u8 *)&t, LEN(t)); /*@old*/ }
t_u32 whole_by_helpers(t_u32 a) { tight_t t; only_a(&t, a); only_b(&t, a); return out((const t_u8 *)&t, LEN(t)); }
static void handed_on(t_u8 *b, t_u32 n) { (void)fill(b, n); }
t_u32 filled_behind(void) { t_u8 b[8]; handed_on(b, LEN(b)); return out(b, LEN(b)); }
static void set_through(t_bytes_mut_t to) { t_u32 i; for (i = 0U; i < to.len; ++i) { to.ptr[i] = 1U; } }
t_u32 filled_by_view(void) { t_u8 b[8]; t_bytes_mut_t to; to.ptr = b; to.len = LEN(b); set_through(to); return out(b, LEN(b)); }
t_u32 received(void) { t_u8 b[8]; t_bytes_mut_t to; to.ptr = b; to.len = LEN(b); (void)receive(to); return out(b, LEN(b)); }
t_u32 zeroed_either(t_u32 which, t_u32 a) { rec_t r; rec_t s; rec_t *p = (which != 0U) ? &r : &s; t_secure_zero(p, sizeof(*p)); p->kind = 1U; p->size = a; return out((const t_u8 *)p, LEN(*p)); }
t_u32 zeroed_one_of_two(t_u32 which, t_u32 a) { rec_t r; rec_t s; rec_t *p = (which != 0U) ? &r : &s; t_secure_zero(p, sizeof(*p)); r.kind = 1U; r.size = a; return out((const t_u8 *)&r, LEN(r)); /*@pad*/ }
t_u32 zeroed_then_replaced(const rec_t *from, t_u32 which) { rec_t r; rec_t s; rec_t *p = (which != 0U) ? &r : &s; t_secure_zero(p, sizeof(*p)); *p = *from; return out((const t_u8 *)p, LEN(*p)); /*@pad*/ }
t_u32 zeroed_in_turn(t_u32 a) { rec_t r[4]; rec_t *p; for (p = r; p < (r + 4); ++p) { t_secure_zero(p, sizeof(*p)); p->kind = 1U; p->size = a; } return out((const t_u8 *)r, LEN(r)); }
t_u32 one_bit_cleared(t_u32 a) { rec_t r; bit_clear(&r, 8U); r.kind = 1U; r.size = a; return out((const t_u8 *)&r, LEN(r)); /*@pad*/ }
void size_of_pointer(rec_t *r) { t_secure_zero(r, sizeof(r)); /*@size*/ }
void size_behind(rec_t **r) { t_secure_zero(*r, sizeof(*r)); /*@size*/ }
void size_of_element(rec_t **r) { t_secure_zero(r[1], sizeof(r[1])); /*@size*/ }
void size_of_nothing(void *p) { t_secure_zero(p, sizeof(p)); /*@size*/ }
void size_right(rec_t **r) { t_secure_zero(*r, sizeof(**r)); t_secure_zero(r[1], sizeof(*r[1])); }
t_u32 last_byte(void) { rec_t r; const t_u8 *p = (const t_u8 *)&r; r.kind = 1U; r.size = 2U; return (t_u32)p[0]; }
`

// oldBytesSystem is code of the tiers that may call the library and the system.
const oldBytesSystem = `#include "probe.h"
#include <fcntl.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/socket.h>
#include <sys/uio.h>
#include <unistd.h>
int w_plain(int fd, unsigned int a) { rec_t r; r.kind = 1U; r.size = a; return (int)write(fd, &r, sizeof(r)); /*@pad*/ }
int w_zeroed(int fd, unsigned int a) { rec_t r; memset(&r, 0, sizeof r); r.kind = 1U; r.size = a; return (int)write(fd, &r, sizeof(r)); }
int w_send(int fd, unsigned int a) { rec_t r = { 1U, 0U }; r.size = a; return (int)send(fd, &r, sizeof(r), 0); /*@pad*/ }
int w_file(FILE *f, unsigned int a) { rec_t r[2]; r[0].kind = 1U; r[0].size = a; r[1] = r[0]; return (int)fwrite(r, sizeof(r[0]), 2U, f); /*@pad*/ }
int w_file_tight(FILE *f, unsigned int a) { tight_t r[2]; r[0].a = 1U; r[0].b = a; r[1] = r[0]; return (int)fwrite(r, sizeof(r[0]), 2U, f); }
int w_vector(int fd, unsigned int a) { rec_t r; struct iovec v; r.kind = 1U; r.size = a; v.iov_base = &r; v.iov_len = sizeof(r); return (int)writev(fd, &v, 1); /*@pad*/ }
int w_message(int fd, unsigned int a) { rec_t r; struct iovec v; struct msghdr m; memset(&m, 0, sizeof m); r.kind = 1U; r.size = a; v.iov_base = &r; v.iov_len = sizeof(r); m.msg_iov = &v; m.msg_iovlen = 1; return (int)sendmsg(fd, &m, 0); /*@pad*/ }
int w_copy(int fd, unsigned int a) { rec_t r; unsigned char b[sizeof(rec_t)]; r.kind = 1U; r.size = a; memcpy(b, &r, sizeof r); return (int)write(fd, b, sizeof b); /*@pad*/ }
int w_members(int fd, unsigned int a) { rec_t r; unsigned char b[5]; r.kind = 1U; r.size = a; memcpy(b, &r.kind, 1U); memcpy(b + 1, &r.size, 4U); return (int)write(fd, b, sizeof b); }
int w_far(int fd, unsigned int a) { rec_t r; r.kind = 1U; r.size = a; return (int)write(fd, &r, (size_t)1 << 61); /*@pad*/ }
void w_view(t_bytes_mut_t to, unsigned int a) { rec_t r; r.kind = 1U; r.size = a; memcpy(to.ptr, &r, sizeof r); /*@pad*/ }
void w_record(rec_t *to, unsigned int a) { rec_t r; r.kind = 1U; r.size = a; memcpy(to, &r, sizeof r); }
int w_heap(int fd, unsigned int a) { int n = 0; rec_t *r = malloc(sizeof *r); if (r != NULL) { r->kind = 1U; r->size = a; n = (int)write(fd, r, sizeof *r); /*@pad*/ free(r); } return n; }
int w_heap_zeroed(int fd, unsigned int a) { int n = 0; rec_t *r = calloc(1U, sizeof *r); if (r != NULL) { r->kind = 1U; r->size = a; n = (int)write(fd, r, sizeof *r); free(r); } return n; }
int w_heap_unset(int fd, unsigned int a) { int n = 0; tight_t *r = malloc(sizeof *r); if (r != NULL) { r->a = a; n = (int)write(fd, r, sizeof *r); /*@old*/ free(r); } return n; }
int w_echo(int in, int to) { char b[64]; ssize_t n = read(in, b, sizeof b); if (n <= 0) { return -1; } return (int)write(to, b, sizeof b); /*@old*/ }
int w_echo_counted(int in, int to) { char b[64]; ssize_t n = read(in, b, sizeof b); if (n <= 0) { return -1; } return (int)write(to, b, (size_t)n); }
int w_echo_checked(int in, int to) { char b[64]; if (read(in, b, sizeof b) != (ssize_t)sizeof b) { return -1; } return (int)write(to, b, sizeof b); }
int w_items(int to, FILE *in) { unsigned int b[16]; if (fread(b, sizeof b[0], 16U, in) != 16U) { return -1; } return (int)write(to, b, sizeof b); }
int w_items_counted(int to, FILE *in) { unsigned int b[16]; size_t n = fread(b, sizeof b[0], 16U, in); if (n != 16U) { return -1; } return (int)write(to, b, sizeof b); }
int w_items_some(int to, FILE *in) { unsigned int b[16]; size_t n = fread(b, sizeof b[0], 16U, in); if (n == 0U) { return -1; } return (int)write(to, b, sizeof b); /*@old*/ }
int w_items_few(int to, FILE *in) { char b[64]; if (fread(b, 1U, 8U, in) != 8U) { return -1; } return (int)write(to, b, sizeof b); /*@old*/ }
int w_text(int fd, unsigned int a) { char b[64]; (void)snprintf(b, sizeof b, "%u", a); return (int)write(fd, b, sizeof b); /*@old*/ }
int w_text_counted(int fd, unsigned int a) { char b[64]; int n = snprintf(b, sizeof b, "%u", a); return (int)write(fd, b, (size_t)n); }
int w_text_zeroed(int fd, unsigned int a) { char b[64] = { 0 }; (void)snprintf(b, sizeof b, "%u", a); return (int)write(fd, b, sizeof b); }
int w_size(void *v, char *p, FILE *in) { memset(v, 0, sizeof v); /*@size*/ return (int)fread(p + 1, 1U, sizeof *p, in); }
int w_size_read(char *p, FILE *in) { return (int)fread(p, 1U, sizeof p, in); /*@size*/ }
int c_bytes(const rec_t *a, const rec_t *b) { const unsigned char *p = (const unsigned char *)a; const unsigned char *q = (const unsigned char *)b; return memcmp(p, q, sizeof(*a)); /*@pad*/ }
int c_tight(const tight_t *a, const tight_t *b) { const unsigned char *p = (const unsigned char *)a; const unsigned char *q = (const unsigned char *)b; return memcmp(p, q, sizeof(*a)); }
`

// oldBytesC11 is a compare-and-exchange of a structure, which compares its gaps.
const oldBytesC11 = `#include "probe.h"
#include <stdatomic.h>
extern _Atomic(rec_t) loose_now;
extern _Atomic(tight_t) tight_now;
int x_loose(rec_t *want, rec_t next) { return atomic_compare_exchange_strong(&loose_now, want, next) ? 1 : 0; /*@pad*/ }
int x_tight(tight_t *want, tight_t next) { return atomic_compare_exchange_strong(&tight_now, want, next) ? 1 : 0; }
`

// oldBytesGNU has assembler that can jump, which ends a block as an if does.
const oldBytesGNU = `#include "probe.h"
t_u32 j_gap(t_u32 a) { rec_t r; r.kind = 1U; r.size = a; __asm__("" : : "r"(a)); __asm__ goto("" : : : : away); a = 0U;
away:
    return a + out((const t_u8 *)&r, (t_u32)sizeof(r)); /*@pad*/ }
t_u32 j_once(t_u32 a) { rec_t r; __asm__("" : : "r"(a)); __asm__ goto("" : : : : away); t_secure_zero(&r, sizeof(r));
away:
    r.kind = 1U; r.size = a; return out((const t_u8 *)&r, (t_u32)sizeof(r)); /*@pad*/ }
t_u32 j_zeroed(t_u32 a) { rec_t r; t_secure_zero(&r, sizeof(r)); __asm__("" : : "r"(a)); __asm__ goto("" : : : : away); a = 0U;
away:
    r.kind = 1U; r.size = a; return out((const t_u8 *)&r, (t_u32)sizeof(r)); }
`

// oldBytesC23 holds the types of C23, and its empty list, which zeroes gaps too.
const oldBytesC23 = `#include "probe.h"
enum small : t_u8 { SMALL_ONE = 1 };
typedef struct { enum small kind; _BitInt(33) wide; } bits_t;
typedef struct { enum small kind; t_u8 more; _BitInt(16) wide; } dense_t;
t_u32 n_gap(void) { bits_t r; r.kind = SMALL_ONE; r.wide = 1; return out((const t_u8 *)&r, (t_u32)sizeof(r)); /*@pad*/ }
t_u32 n_dense(void) { dense_t r; r.kind = SMALL_ONE; r.more = 0U; r.wide = 1; return out((const t_u8 *)&r, (t_u32)sizeof(r)); }
t_u32 n_typeof(const rec_t *from) { typeof(*from) *p = from; return out((const t_u8 *)p, (t_u32)sizeof(*p)); /*@pad*/ }
t_u32 n_empty(void) { rec_t r = {}; r.kind = 1U; return out((const t_u8 *)&r, (t_u32)sizeof(r)); }
t_u32 n_wide(void) { _BitInt(33) w = 1; return out((const t_u8 *)&w, (t_u32)sizeof(w)); }
`

// oldBytesCxx is the same in the C++ tiers.
const oldBytesCxx = `#include "probe.h"
#include <cstring>
#include <unistd.h>
struct Pair { t_u8 kind; t_u32 size; };
struct Tight { t_u32 a = 0U; t_u32 b = 0U; };
int k_plain(int fd, t_u32 a) { Pair r; r.kind = 1U; r.size = a; return static_cast<int>(write(fd, &r, sizeof(r))); /*@pad*/ }
int k_list(int fd, t_u32 a) { Pair r{1U, a}; return static_cast<int>(write(fd, &r, sizeof(r))); /*@pad*/ }
int k_cast(t_u32 a) { Pair r{}; r.size = a; return static_cast<int>(out(reinterpret_cast<const t_u8 *>(&r), sizeof(r))); /*@pad*/ }
int k_ref(int fd, const Pair &r) { return static_cast<int>(write(fd, &r, sizeof(r))); /*@pad*/ }
int k_copied(int fd, const Pair &from) { Pair r; std::memset(&r, 0, sizeof(r)); r = from; return static_cast<int>(write(fd, &r, sizeof(r))); /*@pad*/ }
void k_size(void *p) { std::memset(p, 0, sizeof(p)); /*@size*/ }
int k_zeroed(int fd, t_u32 a) { Pair r; std::memset(&r, 0, sizeof(r)); r.kind = 1U; r.size = a; return static_cast<int>(write(fd, &r, sizeof(r))); }
int k_tight(int fd, t_u32 a) { Tight r; r.a = a; return static_cast<int>(write(fd, &r, sizeof(r))); }
int k_unset(int fd) { t_u8 b[8]; b[0] = 1U; return static_cast<int>(write(fd, b, sizeof(b))); /*@old*/ }
`

// oldBytesHard holds what once stopped the check instead of answering it: names
// of the library with numbers for pointers, an array of arrays of arrays with
// gaps, and sizes whose bits do not fit in 64. The switch has more ways than a
// block is walked, and was always answered (CP 9.18).
func oldBytesHard() string {
	var b strings.Builder
	b.WriteString(`#include "probe.h"
static void memzero_explicit(int a, int b) { (void)a; (void)b; }
static int *launder(int n) { (void)n; return NULL; }
void number_sum(int x) { memzero_explicit(x + 1, 4); }
void number_read(int x) { memzero_explicit(x, 4); }
void number_step(int x) { memzero_explicit(++x, 4); memzero_explicit(x += 2, 4); }
t_u32 far_loop(t_u8 k, t_u32 a) { rec_t r; const t_u8 *q = (const t_u8 *)&r; t_u8 c = k; size_t i; r.kind = 1U; r.size = a; for (i = 0U; i < ((size_t)1 << 61); ++i) { c ^= q[i]; /*@pad*/ } return c; }
t_u32 far_index(t_u32 a) { rec_t r; r.kind = 1U; r.size = a; t_secure_zero((t_u8 *)&r + ((size_t)1 << 61), 8U); return out((const t_u8 *)&r, (t_u32)sizeof(r)); /*@pad*/ }
void number_back(int x) { t_secure_zero(launder(x + 1), 4U); }
t_u32 deep(t_u32 a) { rec_t r[64][64][64]; r[0][0][0].kind = 1U; r[0][0][0].size = a; return out((const t_u8 *)r, 8U); /*@pad*/ }
t_u32 many_ways(const rec_t *from, int k, int flag) { rec_t r; t_u32 x[70]; t_secure_zero(&r, sizeof(r)); switch (k) {
    case 0: r.kind = 1U; r = *from; x[0] = 1U; break;
`)
	for k := 1; k < 70; k++ {
		fmt.Fprintf(&b, "    case %d: x[%d] = %dU; break;\n", k, k, k)
	}
	b.WriteString(`    default: break; }
    if (flag != 0) { return out((const t_u8 *)&r, (t_u32)sizeof(r)); /*@pad*/ }
    return 0U; }
`)
	return b.String()
}

// TestOldBytes runs T-L1-PADDING-LEAK, T-L1-OLD-BYTES and T-L1-SIZEOF-POINTER
// (CP 9.17) over every way in which we know old bytes to leave a program, in
// each language tier.
func TestOldBytes(t *testing.T) {
	t.Parallel()
	_, image, _ := requireE2E(t)
	for _, tier := range []struct {
		compliance, std string
		sources         []string
	}{
		{contract.CompliancePortable, "c89", []string{oldBytesSource}},
		{contract.ComplianceC99Strict, "c99", []string{oldBytesSource, oldBytesSystem}},
		{contract.ComplianceC11Strict, "c11", []string{oldBytesSource, oldBytesSystem, oldBytesC11}},
		{contract.ComplianceC17Strict, "c17", []string{oldBytesSource, oldBytesSystem, oldBytesC11}},
		{contract.ComplianceC23Strict, "c23", []string{oldBytesSource, oldBytesSystem, oldBytesC11, oldBytesC23}},
		{contract.ComplianceGNU11Linux, "gnu11", []string{oldBytesSource, oldBytesSystem, oldBytesC11, oldBytesGNU}},
		{contract.ComplianceCxx17Strict, "c++17", []string{oldBytesCxx}},
		{contract.ComplianceCxx20Strict, "c++20", []string{oldBytesCxx}},
		{contract.ComplianceCxx23Strict, "c++23", []string{oldBytesCxx}},
	} {
		t.Run(tier.compliance, func(t *testing.T) {
			t.Parallel()
			release := acquireProcessSlot(t)
			defer release()
			for _, source := range tier.sources {
				oldByteFindings(t, image, tier.compliance, tier.std, source)
			}
			oldByteFindings(t, image, tier.compliance, tier.std, oldBytesHard())
		})
	}
}

// oldByteFindings lints source and compares the findings with its marks.
func oldByteFindings(t *testing.T, image, compliance, std, source string) {
	t.Helper()
	rules := map[string]string{"T-L1-PADDING-LEAK": "pad", "T-L1-OLD-BYTES": "old", "T-L1-SIZEOF-POINTER": "size"}
	name, define := "probe.c", ""
	if strings.HasPrefix(std, "c++") {
		name = "probe.cpp"
	} else if std != "gnu11" {
		define = "-D_DEFAULT_SOURCE"
	}
	dir := t.TempDir()
	for file, body := range map[string]string{name: source, "probe.h": oldBytesHeader} {
		if err := os.WriteFile(filepath.Join(dir, file), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	args := []string{"tartarus-lint", "--mode=pure", "--env=hosted", "--memory=no_alloc", "--slice-dir=/workspace/src",
		"--slice-name=probe", "--slice-mode=greenfield", "--compliance=" + compliance, "/workspace/src/" + name, "--",
		"-std=" + std, "-I/opt/tartarus/include/lanes/analysis", "-I/opt/tartarus/include"}
	if define != "" {
		args = append(args, define)
	}
	out, stderr, runErr := runTool(t, 5*time.Minute, image, dir, args...)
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
	for _, d := range ds {
		if d.RuleID == "T-LINT-PARSE" || d.RuleID == "T-LINT-ERROR" {
			t.Fatalf("%s: %s", d.RuleID, d.Message)
		}
		kind, ours := rules[d.RuleID]
		if !ours {
			continue
		}
		if want[d.Line] != kind {
			t.Errorf("line %d, marked %q: %s %s", d.Line, want[d.Line], d.RuleID, d.Message)
		}
		delete(want, d.Line)
	}
	for line, kind := range want {
		t.Errorf("line %d: no finding of %q", line, kind)
	}
}
