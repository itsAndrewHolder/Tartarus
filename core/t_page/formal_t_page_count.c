/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_page.h"

/*
 * CBMC proofs for the counters of t_page, two words each since CP 9.13k,
 * and the eviction order they give (CP 7.4). A program of its own, so that
 * neither this one nor formal_t_page.c takes long. Every loop is bounded by
 * VICTIM_PAGES. The properties:
 *   - the victim is never pinned or ABSENT, and it is first in eviction
 *     order (reference bit, then access stamp, then index) over a fully
 *     symbolic table; PIN_LIMIT exactly when no page qualifies; the table
 *     is not written and a second call gives the same victim
 *     (determinism);
 *   - the epoch is monotonic over all 2^64 values: a bump from any value
 *     adds exactly one, carrying into the high word, or, at the last value,
 *     is EPOCH_LIMIT and changes nothing; pins and unpins never move it;
 *     check_epoch is OK only for the current value;
 *   - the access counter goes on past 2^32: from any value but the last a
 *     pin stamps the page with it and adds one, so of two pages pinned one
 *     after the other the first is the victim; at the last value it stays.
 */

/* Pages in the victim proof. */
enum { VICTIM_PAGES = 4 };

/* T_TRUE when a and b are the same count. */
static t_bool spec_same(t_page_count_t a, t_page_count_t b)
{
    return ((a.hi == b.hi) && (a.lo == b.lo)) ? T_TRUE : T_FALSE;
}

/* T_TRUE when a is the smaller count, by the first word that differs. */
static t_bool spec_less(t_page_count_t a, t_page_count_t b)
{
    t_bool less = (a.lo < b.lo) ? T_TRUE : T_FALSE;

    if (a.hi != b.hi) {
        less = (a.hi < b.hi) ? T_TRUE : T_FALSE;
    }
    return less;
}

/* T_TRUE for the last count, after which nothing is counted. */
static t_bool spec_last(t_page_count_t c)
{
    return ((c.hi & c.lo) == 0xFFFFFFFFUL) ? T_TRUE : T_FALSE;
}

/* The count after c (not the last): the low word wraps into the high one. */
static t_page_count_t spec_next(t_page_count_t c)
{
    t_page_count_t n;

    t_assert((spec_last(c) == T_FALSE) ? T_TRUE : T_FALSE);
    n.lo = t_wrap_add_u32(c.lo, 1U);
    n.hi = (n.lo == 0U) ? (c.hi + 1U) : c.hi;
    return n;
}

/* Any count at all. */
static t_page_count_t any_count(void)
{
    t_page_count_t c;

    c.hi = t_nondet_u32();
    c.lo = t_nondet_u32();
    return c;
}

/* The specification of an entry's state bits. */
static t_u32 spec_state(t_u32 flags)
{
    return flags & 3U;
}

/* The specification of an entry's reference bit. */
static t_u32 spec_ref(t_u32 flags)
{
    return (flags / 4U) & 1U;
}

/* The specification of "the entry may be evicted". */
static t_bool spec_candidate(const t_page_entry_t *e)
{
    t_bool c = T_FALSE;
    t_u32 s = spec_state(e->flags);

    if (((s == 1U) || (s == 2U)) && (e->pins == 0U)) {
        c = T_TRUE;
    }
    return c;
}

/* The specification of eviction order: T_TRUE when page i goes strictly before page j. */
static t_bool spec_strictly_first(const t_page_entry_t *t, t_u32 i, t_u32 j)
{
    t_bool first = T_FALSE;
    t_u32 ri = spec_ref(t[i].flags);
    t_u32 rj = spec_ref(t[j].flags);

    if (ri != rj) {
        first = (ri < rj) ? T_TRUE : T_FALSE;
    } else if (spec_same(t[i].access, t[j].access) == T_FALSE) {
        first = spec_less(t[i].access, t[j].access);
    } else {
        first = (i < j) ? T_TRUE : T_FALSE;
    }
    return first;
}

/* The victim over a fully symbolic table: never pinned, first in order, pure. */
static void prove_victim(void)
{
    t_page_entry_t t[VICTIM_PAGES];
    t_page_entry_t copy[VICTIM_PAGES];
    t_u32 n = t_nondet_u32();
    t_u32 v = (t_u32)0xFFFFFFFFUL;
    t_u32 v2 = (t_u32)0xFFFFFFFFUL;
    t_bool any = T_FALSE;
    t_page_status_t st;
    t_page_status_t st2;
    t_u32 i;

    t_assume(((n >= 1U) && (n <= (t_u32)VICTIM_PAGES)) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)VICTIM_PAGES; ++i) {
        t[i].flags = t_nondet_u32();
        t[i].frame = t_nondet_u32();
        t[i].pins = t_nondet_u32();
        t[i].access = any_count();
        copy[i] = t[i];
        if ((i < n) && (spec_candidate(&t[i]) == T_TRUE)) {
            any = T_TRUE;
        }
    }
    st = t_page_pick_victim(t, n, &v);
    if (any == T_TRUE) {
        t_assert(((st == T_PAGE_OK) && (v < n)) ? T_TRUE : T_FALSE);
        t_assert(spec_candidate(&t[v]));
        t_assert((t[v].pins == 0U) ? T_TRUE : T_FALSE);
        for (i = 0U; i < (t_u32)VICTIM_PAGES; ++i) {
            if ((i < n) && (i != v) && (spec_candidate(&t[i]) == T_TRUE)) {
                t_assert(spec_strictly_first(t, v, i));
            }
        }
    } else {
        t_assert(((st == T_PAGE_PIN_LIMIT) && (v == 0xFFFFFFFFUL)) ? T_TRUE : T_FALSE);
    }
    /* Pure: the table is untouched and a second call agrees. */
    st2 = t_page_pick_victim(t, n, &v2);
    t_assert(((st2 == st) && (v2 == v)) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)VICTIM_PAGES; ++i) {
        t_assert(((t[i].flags == copy[i].flags) && (t[i].frame == copy[i].frame)
                  && (t[i].pins == copy[i].pins)
                  && (spec_same(t[i].access, copy[i].access) == T_TRUE))
                 ? T_TRUE : T_FALSE);
    }
}

/* A bump from any epoch adds one or is EPOCH_LIMIT; check_epoch matches only the current value. */
static void prove_epoch(void)
{
    static t_page_entry_t table[2];
    t_page_space_t sp;
    t_page_count_t e0 = any_count();
    t_page_count_t other = any_count();
    t_page_count_t now;
    t_u32 frame = 0U;
    t_page_status_t st;

    t_assert((t_page_space_init(&sp, 2U, table, 2U, &T_PAGE_OPS_NONE)
              == T_PAGE_OK) ? T_TRUE : T_FALSE);
    now = t_page_epoch(&sp);
    t_assert(((now.hi == 0U) && (now.lo == 0U)) ? T_TRUE : T_FALSE);
    sp.epoch = e0;
    t_assert((t_page_check_epoch(&sp, e0) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    if (spec_same(other, e0) == T_FALSE) {
        t_assert((t_page_check_epoch(&sp, other) == T_PAGE_ITER_INVALIDATED) ? T_TRUE : T_FALSE);
    }
    t_assert((t_page_pin(&sp, 1U, T_TRUE, &frame) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_page_unpin(&sp, 1U) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert(spec_same(t_page_epoch(&sp), e0));
    st = t_page_epoch_bump(&sp);
    now = t_page_epoch(&sp);
    if (spec_last(e0) == T_TRUE) {
        t_assert((st == T_PAGE_EPOCH_LIMIT) ? T_TRUE : T_FALSE);
        t_assert(spec_same(now, e0));
    } else {
        t_assert((st == T_PAGE_OK) ? T_TRUE : T_FALSE);
        t_assert(spec_same(now, spec_next(e0)));
        t_assert(spec_less(e0, now));
        t_assert((t_page_check_epoch(&sp, e0) == T_PAGE_ITER_INVALIDATED) ? T_TRUE : T_FALSE);
        t_assert((t_page_check_epoch(&sp, now) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    }
}

/* From any access count: stamps rise by one a pin, and the page pinned first is the victim. */
static void prove_clock(void)
{
    static t_page_entry_t table[2];
    t_page_space_t sp;
    t_page_count_t t0 = any_count();
    t_u32 first = (t_u32)t_nondet_u8() & 1U;
    t_u32 frame = 0U;
    t_u32 v = 9U;

    t_assert((t_page_space_init(&sp, 2U, table, 2U, &T_PAGE_OPS_NONE)
              == T_PAGE_OK) ? T_TRUE : T_FALSE);
    sp.tick = t0;
    t_assert((t_page_pin(&sp, first, T_FALSE, &frame) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_page_unpin(&sp, first) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert(spec_same(table[first].access, t0));
    if (spec_last(t0) == T_TRUE) {
        t_assert(spec_same(sp.tick, t0));
    } else {
        t_assert(spec_same(sp.tick, spec_next(t0)));
        t_assert((t_page_pin(&sp, first ^ 1U, T_FALSE, &frame) == T_PAGE_OK) ? T_TRUE : T_FALSE);
        t_assert((t_page_unpin(&sp, first ^ 1U) == T_PAGE_OK) ? T_TRUE : T_FALSE);
        t_assert(spec_less(table[first].access, table[first ^ 1U].access));
        t_assert((t_page_pick_victim(table, 2U, &v) == T_PAGE_OK) ? T_TRUE : T_FALSE);
        t_assert((v == first) ? T_TRUE : T_FALSE);
    }
}

int main(void)
{
    prove_victim();
    prove_epoch();
    prove_clock();
    return 0;
}
