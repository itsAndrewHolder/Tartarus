/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_arena.h"

/*
 * Unit tests for the bump allocator (CP 7.2). Every expected offset is
 * derived from t_arena_used / t_arena_remaining arithmetic and checked
 * against the returned pointer by comparing it with &store[k] for the
 * expected k; no pointer is converted to an integer and no two pointers are
 * subtracted. All buffers are static locals of at most 512 bytes so the
 * whole file stays inside the DOS 16-bit budget, and every checked value is
 * also traced so L4-diff-exec compares the lanes.
 */

/* Trace a status code and require it to equal want. */
static void status_is(const char *tag, t_arena_status_t got, t_u32 want)
{
    t_emit_u32(tag, (t_u32)got);
    t_assert(((t_u32)got == want) ? T_TRUE : T_FALSE);
}

/* T_TRUE when p is exactly &base[off]. */
static t_bool at_offset(const t_u8 *base, const t_u8 *p, t_u32 off)
{
    t_bool ok = T_FALSE;

    if (p == &base[off]) {
        ok = T_TRUE;
    }
    return ok;
}

/* Fill n bytes at p with v. */
static void fill(t_u8 *p, t_u32 n, t_u8 v)
{
    t_u32 i = 0U;

    for (i = 0U; i < n; ++i) {
        p[i] = v;
    }
}

/* T_TRUE when all n bytes at p are v. */
static t_bool all_are(const t_u8 *p, t_u32 n, t_u8 v)
{
    t_bool ok = T_TRUE;
    t_u32 i = 0U;

    for (i = 0U; i < n; ++i) {
        if (p[i] != v) {
            ok = T_FALSE;
        }
    }
    return ok;
}

/* init rejects NULL arguments and leaves an existing arena alone. */
static void test_init_null(void)
{
    static t_u8 store[16];
    t_arena_t a;
    t_arena_t before;

    t_assert((t_arena_init(&a, store, (t_u32)16U) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    status_is("ini_a", t_arena_init(&a, store, (t_u32)16U), 0U);
    before = a;
    status_is("ini_n1", t_arena_init(NULL, store, (t_u32)16U), 2U);
    status_is("ini_n2", t_arena_init(&a, NULL, (t_u32)16U), 2U);
    status_is("ini_n3", t_arena_init(NULL, NULL, (t_u32)16U), 2U);
    t_emit_u32("ini_uo", t_arena_used(&a));
    t_emit_u32("ini_ro", t_arena_remaining(&a));
    t_assert((a.buf == before.buf) ? T_TRUE : T_FALSE);
    t_assert((a.size == before.size) ? T_TRUE : T_FALSE);
    t_assert((a.used == before.used) ? T_TRUE : T_FALSE);
    t_assert((t_arena_used(&a) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_arena_remaining(&a) == 16U) ? T_TRUE : T_FALSE);
}

/* A size 0 arena is valid and every allocation then fails. */
static void test_size_zero(void)
{
    static t_u8 store[8];
    t_arena_t a;
    t_u8 *out = (t_u8 *)0;

    t_assert((t_arena_init(&a, store, 0U) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    t_emit_u32("z_us", t_arena_used(&a));
    t_emit_u32("z_rm", t_arena_remaining(&a));
    t_assert((t_arena_used(&a) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_arena_remaining(&a) == 0U) ? T_TRUE : T_FALSE);
    status_is("z_one", t_arena_alloc(&a, (t_u32)1U, &out), 1U);
    t_assert((out == NULL) ? T_TRUE : T_FALSE);
    status_is("z_az", t_arena_alloc_zero(&a, (t_u32)1U, &out), 1U);
    status_is("z_al", t_arena_alloc_aligned(&a, (t_u32)1U, (t_u32)1U, &out), 1U);
    t_emit_u32("z_uo", t_arena_used(&a));
    t_emit_u32("z_ro", t_arena_remaining(&a));
    t_assert((t_arena_used(&a) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_arena_remaining(&a) == 0U) ? T_TRUE : T_FALSE);
}

/* Six 5-byte default-alignment blocks: offsets 0, 8, 16, 24, 32, 40. */
static void test_default_align(void)
{
    static t_u8 store[64];
    static const t_u32 off[6] = { 0U, 8U, 16U, 24U, 32U, 40U };
    static const t_u32 used[6] = { 5U, 13U, 21U, 29U, 37U, 45U };
    t_arena_t a;
    t_u8 *out = (t_u8 *)0;
    t_u32 i = 0U;

    t_assert((t_arena_init(&a, store, (t_u32)64U) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    for (i = 0U; i < 6U; ++i) {
        status_is("d_st", t_arena_alloc(&a, (t_u32)5U, &out), 0U);
        t_emit_u32("d_us", t_arena_used(&a));
        t_emit_u32("d_rm", t_arena_remaining(&a));
        t_emit_u32("d_of", t_arena_used(&a) - (t_u32)5U);
        t_assert((out == NULL) ? T_FALSE : T_TRUE);
        t_assert(at_offset(store, out, off[i]));
        t_assert((t_arena_used(&a) == used[i]) ? T_TRUE : T_FALSE);
        t_assert((t_arena_remaining(&a) == (64U - used[i])) ? T_TRUE : T_FALSE);
        t_assert(((t_arena_used(&a) - (t_u32)5U) == off[i]) ? T_TRUE : T_FALSE);
    }
    /* used 45 pads to 48, leaving 16: 17 bytes do not fit. */
    status_is("d_full", t_arena_alloc(&a, (t_u32)17U, &out), 1U);
    t_emit_u32("d_uo", t_arena_used(&a));
    t_assert((t_arena_used(&a) == 45U) ? T_TRUE : T_FALSE);
    t_assert((t_arena_remaining(&a) == 19U) ? T_TRUE : T_FALSE);
}

/* alloc_aligned offsets for alignment 1, 2, 4 and 16. */
static void test_align_good(void)
{
    static t_u8 store[64];
    t_arena_t a;
    t_u8 *out = (t_u8 *)0;

    t_assert((t_arena_init(&a, store, (t_u32)64U) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    /* align 1: offset 0 */
    status_is("a1_st", t_arena_alloc_aligned(&a, (t_u32)3U, (t_u32)1U, &out), 0U);
    t_emit_u32("a1_of", t_arena_used(&a) - (t_u32)3U);
    t_assert(at_offset(store, out, 0U));
    /* align 4 at used 3: pad 1, offset 4 */
    status_is("a4_st", t_arena_alloc_aligned(&a, (t_u32)3U, (t_u32)4U, &out), 0U);
    t_emit_u32("a4_of", t_arena_used(&a) - (t_u32)3U);
    t_emit_u32("a4_us", t_arena_used(&a));
    t_assert(at_offset(store, out, 4U));
    /* align 2 at used 7: pad 1, offset 8 */
    status_is("a2_st", t_arena_alloc_aligned(&a, (t_u32)2U, (t_u32)2U, &out), 0U);
    t_emit_u32("a2_of", t_arena_used(&a) - (t_u32)2U);
    t_assert(at_offset(store, out, 8U));
    /* align 16 at used 10: pad 6, offset 16 */
    status_is("a16_s", t_arena_alloc_aligned(&a, (t_u32)4U, (t_u32)16U, &out), 0U);
    t_emit_u32("a16_o", t_arena_used(&a) - (t_u32)4U);
    t_emit_u32("a16_u", t_arena_used(&a));
    t_assert(at_offset(store, out, 16U));
    t_assert((t_arena_remaining(&a) == 44U) ? T_TRUE : T_FALSE);
    /* align 4096 on a 64-byte arena: only offset 0 fits. */
    status_is("a_rst", t_arena_reset(&a), 0U);
    status_is("a4k_s", t_arena_alloc_aligned(&a, (t_u32)4U, (t_u32)4096U, &out), 0U);
    t_emit_u32("a4k_u", t_arena_used(&a));
    t_assert(at_offset(store, out, 0U));
    t_assert((t_arena_used(&a) == 4U) ? T_TRUE : T_FALSE);
    status_is("a_bad", t_arena_alloc_aligned(&a, (t_u32)4U, (t_u32)4096U, &out), 1U);
    t_emit_u32("a_rm", t_arena_remaining(&a));
    t_assert((out == NULL) ? T_TRUE : T_FALSE);
    t_assert((t_arena_remaining(&a) == 60U) ? T_TRUE : T_FALSE);
}

/* A 512-byte arena: align 4096 fits only at offset 0. */
static void test_align_4096(void)
{
    static t_u8 store[512];
    t_arena_t a;
    t_u8 *out = (t_u8 *)0;

    t_assert((t_arena_init(&a, store, (t_u32)512U) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    status_is("k_st", t_arena_alloc_aligned(&a, (t_u32)1U, (t_u32)4096U, &out), 0U);
    t_emit_u32("k_of", t_arena_used(&a) - (t_u32)1U);
    t_emit_u32("k_us", t_arena_used(&a));
    t_assert(at_offset(store, out, 0U));
    t_assert((t_arena_used(&a) == 1U) ? T_TRUE : T_FALSE);
    t_assert((t_arena_remaining(&a) == 511U) ? T_TRUE : T_FALSE);
    status_is("k_ag", t_arena_alloc_aligned(&a, (t_u32)1U, (t_u32)4096U, &out), 1U);
    t_emit_u32("k_u2", t_arena_used(&a));
    t_assert((t_arena_used(&a) == 1U) ? T_TRUE : T_FALSE);
    t_assert((out == NULL) ? T_TRUE : T_FALSE);
}

/* Alignments that are not powers of two from 1 to 4096 are rejected. */
static void test_align_bad(void)
{
    static t_u8 store[64];
    static const t_u32 bad[5] = { 0U, 3U, 6U, 8192U, 0xFFFFFFFFU };
    t_arena_t a;
    t_u8 *out = (t_u8 *)0;
    t_u32 i = 0U;

    t_assert((t_arena_init(&a, store, (t_u32)64U) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    for (i = 0U; i < 5U; ++i) {
        t_emit_u32("b_al", bad[i]);
        out = &store[1];
        status_is("b_st", t_arena_alloc_aligned(&a, (t_u32)4U, bad[i], &out), 2U);
        t_emit_u32("b_us", t_arena_used(&a));
        t_assert((out == NULL) ? T_TRUE : T_FALSE);
        t_assert((t_arena_used(&a) == 0U) ? T_TRUE : T_FALSE);
        t_assert((t_arena_remaining(&a) == 64U) ? T_TRUE : T_FALSE);
    }
}

/* n 0, out NULL and an uninitialised arena are rejected by every allocator. */
static void test_bad_args(void)
{
    static t_u8 store[32];
    t_arena_t a;
    t_arena_t zero;
    t_u8 *out = (t_u8 *)0;

    t_assert((t_arena_init(&a, store, (t_u32)32U) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    status_is("g_n0a", t_arena_alloc(&a, 0U, &out), 2U);
    status_is("g_n0z", t_arena_alloc_zero(&a, 0U, &out), 2U);
    status_is("g_n0l", t_arena_alloc_aligned(&a, 0U, (t_u32)4U, &out), 2U);
    t_assert((out == NULL) ? T_TRUE : T_FALSE);
    status_is("g_on", t_arena_alloc(&a, (t_u32)1U, NULL), 2U);
    status_is("g_oal", t_arena_alloc_aligned(&a, (t_u32)1U, (t_u32)4U, NULL), 2U);
    t_emit_u32("g_uo", t_arena_used(&a));
    t_assert((t_arena_used(&a) == 0U) ? T_TRUE : T_FALSE);
    zero.buf = NULL;
    zero.size = 0U;
    zero.used = 0U;
    status_is("g_nia", t_arena_alloc(&a, (t_u32)1U, &out), 0U);
    status_is("g_zst", t_arena_alloc(&zero, (t_u32)1U, &out), 2U);
    t_emit_u32("g_zu", t_arena_used(&zero));
    t_assert((t_arena_used(&zero) == 0U) ? T_TRUE : T_FALSE);
}

/* Exact fit succeeds; one byte more fails and changes nothing. */
static void test_exact_fit(void)
{
    static t_u8 store[64];
    t_arena_t a;
    t_u8 *out = (t_u8 *)0;
    t_u8 *first = (t_u8 *)0;
    t_u32 used = 0U;

    t_assert((t_arena_init(&a, store, (t_u32)64U) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    status_is("e_f1", t_arena_alloc(&a, (t_u32)64U, &first), 0U);
    t_emit_u32("e_u1", t_arena_used(&a));
    t_assert(at_offset(store, first, 0U));
    t_assert((t_arena_used(&a) == 64U) ? T_TRUE : T_FALSE);
    t_assert((t_arena_remaining(&a) == 0U) ? T_TRUE : T_FALSE);
    status_is("e_rst", t_arena_reset(&a), 0U);
    status_is("e_f0", t_arena_alloc(&a, (t_u32)8U, &out), 0U);
    t_assert((t_arena_used(&a) == 8U) ? T_TRUE : T_FALSE);
    /* used 8 is already 8-aligned: padding 0, so 56 bytes fit exactly. */
    status_is("e_f2", t_arena_alloc(&a, (t_u32)56U, &out), 0U);
    t_emit_u32("e_o2", t_arena_used(&a) - (t_u32)56U);
    t_emit_u32("e_u2", t_arena_used(&a));
    t_assert(at_offset(store, out, 8U));
    t_assert((t_arena_used(&a) == 64U) ? T_TRUE : T_FALSE);
    t_assert((t_arena_remaining(&a) == 0U) ? T_TRUE : T_FALSE);
    status_is("e_rst2", t_arena_reset(&a), 0U);
    status_is("e_f3", t_arena_alloc(&a, (t_u32)8U, &out), 0U);
    used = t_arena_used(&a);
    /* 57 bytes at used 8 is one more than the 56 left: NOMEM. */
    out = &store[1];
    status_is("e_nm", t_arena_alloc(&a, (t_u32)57U, &out), 1U);
    t_emit_u32("e_u3", t_arena_used(&a));
    t_emit_u32("e_nmo", (out == NULL) ? 1U : 0U);
    t_assert((out == NULL) ? T_TRUE : T_FALSE);
    t_assert((t_arena_used(&a) == used) ? T_TRUE : T_FALSE);
    t_assert((t_arena_remaining(&a) == 56U) ? T_TRUE : T_FALSE);
}

/* No allocation can wrap, and padding is counted before the fit test. */
static void test_no_wrap(void)
{
    static t_u8 store[512];
    t_arena_t a;
    t_u8 *out = (t_u8 *)0;

    t_assert((t_arena_init(&a, store, (t_u32)512U) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    status_is("w_a1", t_arena_alloc(&a, (t_u32)1U, &out), 0U);
    status_is("w_am", t_arena_alloc(&a, (t_u32)0xFFFFFFFFU, &out), 1U);
    t_emit_u32("w_u1", t_arena_used(&a));
    t_assert((out == NULL) ? T_TRUE : T_FALSE);
    t_assert((t_arena_used(&a) == 1U) ? T_TRUE : T_FALSE);
    t_assert((t_arena_remaining(&a) == 511U) ? T_TRUE : T_FALSE);
    /* align 16 at used 1 pads 15, leaving 496: 497 must not fit. */
    status_is("w_a2", t_arena_alloc_aligned(&a, (t_u32)497U, (t_u32)16U, &out), 1U);
    t_emit_u32("w_u2", t_arena_used(&a));
    t_assert((out == NULL) ? T_TRUE : T_FALSE);
    t_assert((t_arena_used(&a) == 1U) ? T_TRUE : T_FALSE);
    status_is("w_a3", t_arena_alloc_aligned(&a, (t_u32)496U, (t_u32)16U, &out), 0U);
    t_emit_u32("w_u3", t_arena_used(&a));
    t_emit_u32("w_o3", t_arena_used(&a) - (t_u32)496U);
    t_assert(at_offset(store, out, 16U));
    t_assert((t_arena_used(&a) == 512U) ? T_TRUE : T_FALSE);
    t_assert((t_arena_remaining(&a) == 0U) ? T_TRUE : T_FALSE);
    status_is("w_a4", t_arena_alloc_zero(&a, (t_u32)0xFFFFFFFFU, &out), 1U);
    t_emit_u32("w_u4", t_arena_used(&a));
    t_assert((t_arena_used(&a) == 512U) ? T_TRUE : T_FALSE);
    t_assert((out == NULL) ? T_TRUE : T_FALSE);
}

/* alloc_zero clears bytes that held 0xAA; alloc leaves them alone. */
static void test_alloc_zero(void)
{
    static t_u8 store[64];
    t_arena_t a;
    t_u8 *out = (t_u8 *)0;
    t_u8 *plain = (t_u8 *)0;

    fill(store, (t_u32)64U, (t_u8)0xAAU);
    t_assert((store[0] == (t_u8)0xAAU) ? T_TRUE : T_FALSE);
    t_assert((t_arena_init(&a, store, (t_u32)64U) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    status_is("o_st", t_arena_alloc_zero(&a, (t_u32)16U, &out), 0U);
    t_emit_u32("o_of", t_arena_used(&a) - (t_u32)16U);
    t_emit_u32("o_us", t_arena_used(&a));
    t_assert(at_offset(store, out, 0U));
    t_emit_u32("o_zr", (all_are(store, (t_u32)16U, (t_u8)0U) == T_TRUE)
                           ? 1U : 0U);
    t_assert(all_are(store, (t_u32)16U, (t_u8)0U));
    t_emit_u32("o_ng", (store[16] == (t_u8)0xAAU) ? 1U : 0U);
    t_assert((store[16] == (t_u8)0xAAU) ? T_TRUE : T_FALSE);
    status_is("o_pl", t_arena_alloc(&a, (t_u32)8U, &plain), 0U);
    t_emit_u32("o_po", t_arena_used(&a) - (t_u32)8U);
    t_assert(at_offset(store, plain, 16U));
    t_emit_u32("o_un", (plain[0] == (t_u8)0xAAU) ? 1U : 0U);
    t_assert((plain[0] == (t_u8)0xAAU) ? T_TRUE : T_FALSE);
    t_assert((t_arena_used(&a) == 24U) ? T_TRUE : T_FALSE);
}

/* A mark rewinds used, and the next alloc returns the same pointer. */
static void test_mark_rewind(void)
{
    static t_u8 store[64];
    t_arena_t a;
    t_arena_mark_t m;
    t_arena_mark_t stale;
    t_arena_mark_t m0;
    t_u8 *out = (t_u8 *)0;
    t_u8 *again = (t_u8 *)0;
    t_u32 used = 0U;

    t_assert((t_arena_init(&a, store, (t_u32)64U) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    status_is("m_a1", t_arena_alloc(&a, (t_u32)8U, &out), 0U);
    status_is("m_mk", t_arena_mark(&a, &m), 0U);
    t_emit_u32("m_mu", m.used);
    t_assert((m.used == 8U) ? T_TRUE : T_FALSE);
    status_is("m_a2", t_arena_alloc(&a, (t_u32)16U, &out), 0U);
    t_emit_u32("m_o2", t_arena_used(&a) - (t_u32)16U);
    t_emit_u32("m_u2", t_arena_used(&a));
    t_assert(at_offset(store, out, 8U));
    t_assert((t_arena_used(&a) == 24U) ? T_TRUE : T_FALSE);
    status_is("m_rw", t_arena_rewind(&a, m), 0U);
    t_emit_u32("m_u3", t_arena_used(&a));
    t_assert((t_arena_used(&a) == 8U) ? T_TRUE : T_FALSE);
    t_assert((t_arena_remaining(&a) == 56U) ? T_TRUE : T_FALSE);
    status_is("m_a3", t_arena_alloc(&a, (t_u32)16U, &again), 0U);
    t_emit_u32("m_of", t_arena_used(&a) - (t_u32)16U);
    t_emit_u32("m_sm", (out == again) ? 1U : 0U);
    t_assert((out == again) ? T_TRUE : T_FALSE);
    t_assert(at_offset(store, again, 8U));
    /* Marks at 24 and 32, then reset: rewinding to either must be refused. */
    status_is("m_m0", t_arena_mark(&a, &m0), 0U);
    status_is("m_m5", t_arena_alloc(&a, (t_u32)8U, &out), 0U);
    status_is("m_ms", t_arena_mark(&a, &stale), 0U);
    t_emit_u32("m_su", stale.used);
    status_is("m_rs", t_arena_reset(&a), 0U);
    used = t_arena_used(&a);
    status_is("m_rst", t_arena_rewind(&a, stale), 2U);
    t_emit_u32("m_u4", t_arena_used(&a));
    t_assert((t_arena_used(&a) == used) ? T_TRUE : T_FALSE);
    t_assert((t_arena_used(&a) == 0U) ? T_TRUE : T_FALSE);
    status_is("m_rwd", t_arena_rewind(&a, m0), 2U);
    t_emit_u32("m_u5", t_arena_used(&a));
    t_assert((t_arena_used(&a) == 0U) ? T_TRUE : T_FALSE);
    status_is("m_mn", t_arena_mark(&a, NULL), 2U);
    status_is("m_mna", t_arena_mark(NULL, &m), 2U);
}

/* reset gives everything back; used/remaining are 0 on NULL. */
static void test_reset_and_intro(void)
{
    static t_u8 store[32];
    t_arena_t a;
    t_u8 *out = (t_u8 *)0;

    t_assert((t_arena_init(&a, store, (t_u32)32U) == T_ARENA_OK) ? T_TRUE : T_FALSE);
    status_is("s_a1", t_arena_alloc(&a, (t_u32)8U, &out), 0U);
    status_is("s_a2", t_arena_alloc(&a, (t_u32)8U, &out), 0U);
    t_emit_u32("s_u1", t_arena_used(&a));
    t_assert((t_arena_used(&a) == 16U) ? T_TRUE : T_FALSE);
    status_is("s_rs", t_arena_reset(&a), 0U);
    t_emit_u32("s_u2", t_arena_used(&a));
    t_emit_u32("s_r2", t_arena_remaining(&a));
    t_assert((t_arena_used(&a) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_arena_remaining(&a) == 32U) ? T_TRUE : T_FALSE);
    status_is("s_rs2", t_arena_reset(&a), 0U);
    status_is("s_rn", t_arena_reset(NULL), 2U);
    t_emit_u32("s_un", t_arena_used(NULL));
    t_emit_u32("s_rn2", t_arena_remaining(NULL));
    t_assert((t_arena_used(NULL) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_arena_remaining(NULL) == 0U) ? T_TRUE : T_FALSE);
}

/* An arena whose used exceeds size (set by hand) is refused everywhere. */
static void test_corrupt(void)
{
    static t_u8 store[32];
    t_arena_t bad;
    t_arena_mark_t m;
    t_u8 *out = (t_u8 *)0;

    m.used = 0U;
    bad.buf = store;
    bad.size = 32U;
    bad.used = 33U;
    status_is("c_ai", t_arena_alloc(&bad, (t_u32)1U, &out), 2U);
    status_is("c_az", t_arena_alloc_zero(&bad, (t_u32)1U, &out), 2U);
    status_is("c_al", t_arena_alloc_aligned(&bad, (t_u32)1U, (t_u32)4U, &out), 2U);
    status_is("c_mk", t_arena_mark(&bad, &m), 2U);
    status_is("c_rw", t_arena_rewind(&bad, m), 2U);
    status_is("c_rs", t_arena_reset(&bad), 2U);
    t_emit_u32("c_un", t_arena_used(&bad));
    t_emit_u32("c_rm", t_arena_remaining(&bad));
    t_assert((out == NULL) ? T_TRUE : T_FALSE);
    t_assert((t_arena_used(&bad) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_arena_remaining(&bad) == 0U) ? T_TRUE : T_FALSE);
    t_assert((bad.used == 33U) ? T_TRUE : T_FALSE);
    t_assert((bad.size == 32U) ? T_TRUE : T_FALSE);
}

int main(void)
{
    test_init_null();
    test_size_zero();
    test_default_align();
    test_align_good();
    test_align_4096();
    test_align_bad();
    test_bad_args();
    test_exact_fit();
    test_no_wrap();
    test_alloc_zero();
    test_mark_rewind();
    test_reset_and_intro();
    test_corrupt();
    return 0;
}
