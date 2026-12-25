/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_sort.h"

/*
 * CBMC proof of the typed index permutations (CP 9.13m): each function orders
 * COUNT keys of any value. The result is checked without a second sort. Every
 * entry of perm is an index below COUNT and comes strictly before the next
 * one, by key and then by index. Entries in strict order are all different, so
 * perm holds each index once. The keys keep their values, and the entry after
 * the last one keeps its own. A call without keys or without perm is refused
 * and writes nothing; without a count it needs neither. Longer inputs are
 * left to the differential fuzzing.
 */

/* Keys per call, and what perm holds before a call: no index of a key. */
enum { COUNT = 3, UNWRITTEN = 99 };

/*
 * The keys as the model reads them: a high and a low unsigned word each,
 * which compare as the keys do.
 */
typedef struct model_s {
    t_u32 hi[COUNT];
    t_u32 lo[COUNT];
} model_t;

/* T_TRUE when key a is smaller than key b, or equal and first in the array. */
static t_bool comes_first(const model_t *m, t_u32 a, t_u32 b)
{
    t_bool first;

    if (m->hi[a] != m->hi[b]) {
        first = (m->hi[a] < m->hi[b]) ? T_TRUE : T_FALSE;
    } else if (m->lo[a] != m->lo[b]) {
        first = (m->lo[a] < m->lo[b]) ? T_TRUE : T_FALSE;
    } else {
        first = (a < b) ? T_TRUE : T_FALSE;
    }
    return first;
}

/* Every entry of perm, the one after the last key too, gets UNWRITTEN. */
static void reset(t_u32 *perm)
{
    t_u32 i;

    for (i = 0U; i <= (t_u32)COUNT; ++i) {
        perm[i] = (t_u32)UNWRITTEN;
    }
}

/* No entry of perm changed since reset. */
static void check_unwritten(const t_u32 *perm)
{
    t_u32 i;

    for (i = 0U; i <= (t_u32)COUNT; ++i) {
        t_assert((perm[i] == (t_u32)UNWRITTEN) ? T_TRUE : T_FALSE);
    }
}

/* perm is the order of the model's keys, and nothing after it changed. */
static void check_order(const model_t *m, const t_u32 *perm)
{
    t_u32 i;

    for (i = 0U; i < (t_u32)COUNT; ++i) {
        t_assert((perm[i] < (t_u32)COUNT) ? T_TRUE : T_FALSE);
        if (i > 0U) {
            t_assert(comes_first(m, perm[i - 1U], perm[i]));
        }
    }
    t_assert((perm[COUNT] == (t_u32)UNWRITTEN) ? T_TRUE : T_FALSE);
}

/* The number whose two's complement encoding is bits. */
static t_i32 signed_of(t_u32 bits)
{
    t_i32 v;

    if (bits <= (t_u32)0x7FFFFFFFUL) {
        v = (t_i32)bits;
    } else {
        t_u32 flipped = ~bits;

        v = (-(t_i32)flipped) - (t_i32)1;
    }
    return v;
}

static void prove_u32(void)
{
    t_u32 keys[COUNT];
    t_u32 perm[COUNT + 1];
    model_t m;
    t_u32 i;

    for (i = 0U; i < (t_u32)COUNT; ++i) {
        keys[i] = t_nondet_u32();
        m.hi[i] = 0U;
        m.lo[i] = keys[i];
    }
    reset(perm);
    t_assert((t_sort_perm_u32(NULL, perm, (t_u32)COUNT) == T_FALSE) ? T_TRUE : T_FALSE);
    t_assert((t_sort_perm_u32(keys, NULL, (t_u32)COUNT) == T_FALSE) ? T_TRUE : T_FALSE);
    t_assert(t_sort_perm_u32(NULL, NULL, 0U));
    t_assert(t_sort_perm_u32(keys, perm, 0U));
    check_unwritten(perm);
    t_assert(t_sort_perm_u32(keys, perm, (t_u32)COUNT));
    check_order(&m, perm);
    for (i = 0U; i < (t_u32)COUNT; ++i) {
        t_assert((keys[i] == m.lo[i]) ? T_TRUE : T_FALSE);
    }
}

static void prove_i32(void)
{
    t_i32 keys[COUNT];
    t_i32 before[COUNT];
    t_u32 perm[COUNT + 1];
    model_t m;
    t_u32 i;

    for (i = 0U; i < (t_u32)COUNT; ++i) {
        t_u32 bits = t_nondet_u32();

        keys[i] = signed_of(bits);
        before[i] = keys[i];
        m.hi[i] = 0U;
        /* With the sign bit turned over, unsigned words compare as the numbers do. */
        m.lo[i] = bits ^ (t_u32)0x80000000UL;
    }
    reset(perm);
    t_assert((t_sort_perm_i32(NULL, perm, (t_u32)COUNT) == T_FALSE) ? T_TRUE : T_FALSE);
    t_assert((t_sort_perm_i32(keys, NULL, (t_u32)COUNT) == T_FALSE) ? T_TRUE : T_FALSE);
    t_assert(t_sort_perm_i32(NULL, NULL, 0U));
    t_assert(t_sort_perm_i32(keys, perm, 0U));
    check_unwritten(perm);
    t_assert(t_sort_perm_i32(keys, perm, (t_u32)COUNT));
    check_order(&m, perm);
    for (i = 0U; i < (t_u32)COUNT; ++i) {
        t_assert((keys[i] == before[i]) ? T_TRUE : T_FALSE);
    }
}

static void prove_u64(void)
{
    t_u64 keys[COUNT];
    t_u32 perm[COUNT + 1];
    model_t m;
    t_u32 i;

    for (i = 0U; i < (t_u32)COUNT; ++i) {
        t_u64 high;
        t_u64 low;

        m.hi[i] = t_nondet_u32();
        m.lo[i] = t_nondet_u32();
        high = t_u64_shl(t_u64_from_u32(m.hi[i]), 32U);
        low = t_u64_from_u32(m.lo[i]);
        keys[i] = t_u64_add(high, low);
    }
    reset(perm);
    t_assert((t_sort_perm_u64(NULL, perm, (t_u32)COUNT) == T_FALSE) ? T_TRUE : T_FALSE);
    t_assert((t_sort_perm_u64(keys, NULL, (t_u32)COUNT) == T_FALSE) ? T_TRUE : T_FALSE);
    t_assert(t_sort_perm_u64(NULL, NULL, 0U));
    t_assert(t_sort_perm_u64(keys, perm, 0U));
    check_unwritten(perm);
    t_assert(t_sort_perm_u64(keys, perm, (t_u32)COUNT));
    check_order(&m, perm);
    for (i = 0U; i < (t_u32)COUNT; ++i) {
        t_assert((t_u64_hi(keys[i]) == m.hi[i]) ? T_TRUE : T_FALSE);
        t_assert((t_u64_lo(keys[i]) == m.lo[i]) ? T_TRUE : T_FALSE);
    }
}

int main(void)
{
    prove_u32();
    prove_i32();
    prove_u64();
    return 0;
}
