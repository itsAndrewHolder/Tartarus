/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_arena.h"

/*
 * Unit tests for the bump allocator (CP 7.2) and its chunk chain (CP 7.3). Every expected offset is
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
    zero.chunks = NULL;
    zero.max_chunks = 1U;
    zero.n_chunks = 1U;
    zero.cur = 0U;
    zero.base = 0U;
    zero.total = 0U;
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

    /*
     * Every field is set so that the single-chunk shape test passes: chunks
     * NULL, max_chunks 1, n_chunks 1, cur 0, base 0 and total == size. Only
     * used is out of range, so used 33 > size 32 is the one fault refused.
     */
    m.chunk = 0U;
    m.used = 0U;
    bad.buf = store;
    bad.size = 32U;
    bad.used = 33U;
    bad.chunks = NULL;
    bad.max_chunks = 1U;
    bad.n_chunks = 1U;
    bad.cur = 0U;
    bad.base = 0U;
    bad.total = 32U;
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

/* init_chain rejects bad arguments; an empty chain allocates nothing. */
static void test_chain_init_args(void)
{
    static t_u8 store[8];
    static t_arena_chunk_t tbl[3];
    t_arena_t a;
    t_arena_t before;
    t_arena_mark_t m;
    t_u8 *out = (t_u8 *)0;

    status_is("ci_a0", t_arena_init_chain(NULL, tbl, (t_u32)3U), 2U);
    status_is("ci_b0", t_arena_init_chain(&a, NULL, (t_u32)3U), 2U);
    status_is("ci_m0", t_arena_init_chain(&a, tbl, 0U), 2U);
    status_is("ci_ok", t_arena_init_chain(&a, tbl, (t_u32)3U), 0U);
    /* A refused init_chain leaves the arena alone. */
    before = a;
    status_is("ci_a1", t_arena_init_chain(NULL, tbl, (t_u32)3U), 2U);
    status_is("ci_b1", t_arena_init_chain(&a, NULL, (t_u32)3U), 2U);
    status_is("ci_m1", t_arena_init_chain(&a, tbl, 0U), 2U);
    t_emit_u32("ci_nc", a.n_chunks);
    t_emit_u32("ci_tl", a.total);
    t_emit_u32("ci_mx", a.max_chunks);
    t_assert((a.n_chunks == 0U) ? T_TRUE : T_FALSE);
    t_assert((a.total == 0U) ? T_TRUE : T_FALSE);
    t_assert((a.max_chunks == before.max_chunks) ? T_TRUE : T_FALSE);
    t_assert((a.chunks == before.chunks) ? T_TRUE : T_FALSE);
    t_emit_u32("ci_uo", t_arena_used(&a));
    t_emit_u32("ci_ro", t_arena_remaining(&a));
    t_assert((t_arena_used(&a) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_arena_remaining(&a) == 0U) ? T_TRUE : T_FALSE);
    /* No chunk yet: 1 byte is NOMEM, and *out is cleared. */
    out = &store[1];
    status_is("ci_al", t_arena_alloc(&a, (t_u32)1U, &out), 1U);
    t_emit_u32("ci_on", (out == NULL) ? 1U : 0U);
    t_assert((out == NULL) ? T_TRUE : T_FALSE);
    status_is("ci_mk", t_arena_mark(&a, &m), 0U);
    t_emit_u32("ci_mc", m.chunk);
    t_emit_u32("ci_mu", m.used);
    t_assert((m.chunk == 0U) ? T_TRUE : T_FALSE);
    t_assert((m.used == 0U) ? T_TRUE : T_FALSE);
    status_is("ci_rw", t_arena_rewind(&a, m), 0U);
    status_is("ci_rs", t_arena_reset(&a), 0U);
    t_emit_u32("ci_u2", t_arena_used(&a));
    t_emit_u32("ci_r2", t_arena_remaining(&a));
    t_assert((t_arena_used(&a) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_arena_remaining(&a) == 0U) ? T_TRUE : T_FALSE);
}

/* add_chunk: NULL buffer, a full table and a total past 0xFFFFFFFF. */
static void test_chain_add(void)
{
    static t_u8 b1[16];
    static t_u8 b2[8];
    static t_u8 b3[32];
    static t_u8 tiny[1];
    static t_u8 single[8];
    static t_arena_chunk_t tbl[3];
    t_arena_t a;
    t_arena_t one;

    status_is("ca_ini", t_arena_init_chain(&a, tbl, (t_u32)3U), 0U);
    status_is("ca_nb", t_arena_add_chunk(&a, NULL, (t_u32)16U), 2U);
    status_is("ca_a1", t_arena_add_chunk(&a, b1, (t_u32)16U), 0U);
    status_is("ca_a2", t_arena_add_chunk(&a, b2, (t_u32)8U), 0U);
    /* total is 24, so 0xFFFFFFFF is past 0xFFFFFFFF - total: refused, no change. */
    status_is("ca_ov", t_arena_add_chunk(&a, tiny, (t_u32)0xFFFFFFFFUL), 2U);
    t_emit_u32("ca_t1", a.total);
    t_emit_u32("ca_n1", a.n_chunks);
    t_assert((a.total == 24U) ? T_TRUE : T_FALSE);
    t_assert((a.n_chunks == 2U) ? T_TRUE : T_FALSE);
    status_is("ca_a3", t_arena_add_chunk(&a, b3, (t_u32)32U), 0U);
    t_emit_u32("ca_t2", a.total);
    t_emit_u32("ca_r2", t_arena_remaining(&a));
    t_assert((a.total == 56U) ? T_TRUE : T_FALSE);
    t_assert((t_arena_remaining(&a) == 56U) ? T_TRUE : T_FALSE);
    /* Fourth descriptor: the NULL check comes first, then the full table. */
    status_is("ca_4n", t_arena_add_chunk(&a, NULL, (t_u32)16U), 2U);
    status_is("ca_4f", t_arena_add_chunk(&a, b1, (t_u32)16U), 3U);
    t_emit_u32("ca_t3", a.total);
    t_emit_u32("ca_n3", a.n_chunks);
    t_emit_u32("ca_u3", t_arena_used(&a));
    t_emit_u32("ca_r3", t_arena_remaining(&a));
    t_assert((a.total == 56U) ? T_TRUE : T_FALSE);
    t_assert((a.n_chunks == 3U) ? T_TRUE : T_FALSE);
    t_assert((t_arena_used(&a) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_arena_remaining(&a) == 56U) ? T_TRUE : T_FALSE);
    /* A single-chunk arena's table is full from init: NOCHUNKS. */
    status_is("ca_si", t_arena_init(&one, single, (t_u32)8U), 0U);
    status_is("ca_sc", t_arena_add_chunk(&one, b1, (t_u32)16U), 3U);
    t_emit_u32("ca_st", one.total);
    t_emit_u32("ca_sn", one.n_chunks);
    t_emit_u32("ca_su", t_arena_used(&one));
    t_emit_u32("ca_sr", t_arena_remaining(&one));
    t_assert((one.total == 8U) ? T_TRUE : T_FALSE);
    t_assert((one.n_chunks == 1U) ? T_TRUE : T_FALSE);
    t_assert((t_arena_used(&one) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_arena_remaining(&one) == 8U) ? T_TRUE : T_FALSE);
}

/* Chunks of 16, 8 and 32: fill, then skip a chunk that is too small. */
static void test_chain_spill(void)
{
    static t_u8 c16[16];
    static t_u8 c8[8];
    static t_u8 c32[32];
    static t_u8 d8a[8];
    static t_u8 d8b[8];
    static t_arena_chunk_t tbl[3];
    static t_arena_chunk_t pair[2];
    t_arena_t a;
    t_arena_t two;
    t_u8 *out = (t_u8 *)0;

    status_is("cs_ini", t_arena_init_chain(&a, tbl, (t_u32)3U), 0U);
    status_is("cs_c1", t_arena_add_chunk(&a, c16, (t_u32)16U), 0U);
    status_is("cs_c2", t_arena_add_chunk(&a, c8, (t_u32)8U), 0U);
    status_is("cs_c3", t_arena_add_chunk(&a, c32, (t_u32)32U), 0U);
    /* Two 8-byte blocks fit in chunk 0 and stay in it, at 0 and 8. */
    status_is("cs_a1", t_arena_alloc(&a, (t_u32)8U, &out), 0U);
    t_assert(at_offset(c16, out, 0U));
    status_is("cs_a2", t_arena_alloc(&a, (t_u32)8U, &out), 0U);
    t_assert(at_offset(c16, out, 8U));
    t_emit_u32("cs_u2", t_arena_used(&a));
    t_assert((t_arena_used(&a) == 16U) ? T_TRUE : T_FALSE);
    /* 20 fits neither in the full chunk 0 nor in the 8-byte chunk 1: chunk 2. */
    status_is("cs_a3", t_arena_alloc(&a, (t_u32)20U, &out), 0U);
    t_emit_u32("cs_u3", t_arena_used(&a));
    t_emit_u32("cs_r3", t_arena_remaining(&a));
    t_emit_u32("cs_c3i", a.cur);
    t_assert(at_offset(c32, out, 0U));
    t_assert((a.cur == 2U) ? T_TRUE : T_FALSE);
    /* used = 16 (chunk 0) + 8 (chunk 1, tail counted whole) + 20 = 44. */
    t_assert((t_arena_used(&a) == 44U) ? T_TRUE : T_FALSE);
    t_assert((t_arena_remaining(&a) == 12U) ? T_TRUE : T_FALSE);
    /* 16 more: 12 left in chunk 2, 4 of them padding, nothing after it. */
    out = &c32[1];
    status_is("cs_a4", t_arena_alloc(&a, (t_u32)16U, &out), 1U);
    t_emit_u32("cs_u4", t_arena_used(&a));
    t_emit_u32("cs_o4", (out == NULL) ? 1U : 0U);
    t_assert((out == NULL) ? T_TRUE : T_FALSE);
    t_assert((t_arena_used(&a) == 44U) ? T_TRUE : T_FALSE);
    /* Two 8-byte chunks: 8 after a 4-byte block does not straddle the seam. */
    status_is("cs_si", t_arena_init_chain(&two, pair, (t_u32)2U), 0U);
    status_is("cs_s1", t_arena_add_chunk(&two, d8a, (t_u32)8U), 0U);
    status_is("cs_s2", t_arena_add_chunk(&two, d8b, (t_u32)8U), 0U);
    status_is("cs_b1", t_arena_alloc(&two, (t_u32)4U, &out), 0U);
    t_assert(at_offset(d8a, out, 0U));
    status_is("cs_b2", t_arena_alloc(&two, (t_u32)8U, &out), 0U);
    t_emit_u32("cs_ub", t_arena_used(&two));
    t_emit_u32("cs_rb", t_arena_remaining(&two));
    t_assert(at_offset(d8b, out, 0U));
    t_assert((t_arena_used(&two) == 16U) ? T_TRUE : T_FALSE);
    t_assert((t_arena_remaining(&two) == 0U) ? T_TRUE : T_FALSE);
}

/* A request larger than every chunk is NOMEM and moves nothing. */
static void test_chain_too_large(void)
{
    static t_u8 c16[16];
    static t_u8 c8[8];
    static t_u8 c32[32];
    static t_arena_chunk_t tbl[3];
    t_arena_t a;
    t_u8 *out = (t_u8 *)0;

    status_is("cl_ini", t_arena_init_chain(&a, tbl, (t_u32)3U), 0U);
    status_is("cl_c1", t_arena_add_chunk(&a, c16, (t_u32)16U), 0U);
    status_is("cl_c2", t_arena_add_chunk(&a, c8, (t_u32)8U), 0U);
    status_is("cl_c3", t_arena_add_chunk(&a, c32, (t_u32)32U), 0U);
    status_is("cl_a1", t_arena_alloc(&a, (t_u32)8U, &out), 0U);
    t_assert(at_offset(c16, out, 0U));
    /* 33 is larger than 16, 8 and 32: no chunk is entered. */
    out = &c32[1];
    status_is("cl_big", t_arena_alloc(&a, (t_u32)33U, &out), 1U);
    t_emit_u32("cl_u1", t_arena_used(&a));
    t_emit_u32("cl_r1", t_arena_remaining(&a));
    t_emit_u32("cl_cu", a.cur);
    t_emit_u32("cl_us", a.used);
    t_emit_u32("cl_on", (out == NULL) ? 1U : 0U);
    t_assert((out == NULL) ? T_TRUE : T_FALSE);
    t_assert((t_arena_used(&a) == 8U) ? T_TRUE : T_FALSE);
    t_assert((t_arena_remaining(&a) == 48U) ? T_TRUE : T_FALSE);
    t_assert((a.cur == 0U) ? T_TRUE : T_FALSE);
    t_assert((a.used == 8U) ? T_TRUE : T_FALSE);
    /* alloc_aligned takes the same path (align 1 adds no padding). */
    status_is("cl_al", t_arena_alloc_aligned(&a, (t_u32)33U, (t_u32)1U, &out), 1U);
    t_emit_u32("cl_u2", t_arena_used(&a));
    t_assert((out == NULL) ? T_TRUE : T_FALSE);
    t_assert((t_arena_used(&a) == 8U) ? T_TRUE : T_FALSE);
}

/* mark in chunk 0, spill past chunk 1, rewind, and refuse marks ahead. */
static void test_chain_mark_rewind(void)
{
    static t_u8 c16[16];
    static t_u8 c8[8];
    static t_u8 c32[32];
    static t_arena_chunk_t tbl[3];
    t_arena_t a;
    t_arena_mark_t m;
    t_arena_mark_t ahead;
    t_arena_mark_t high;
    t_arena_mark_t deep;
    t_u8 *p0 = (t_u8 *)0;
    t_u8 *spill = (t_u8 *)0;
    t_u8 *again = (t_u8 *)0;

    status_is("cm_ini", t_arena_init_chain(&a, tbl, (t_u32)3U), 0U);
    status_is("cm_c1", t_arena_add_chunk(&a, c16, (t_u32)16U), 0U);
    status_is("cm_c2", t_arena_add_chunk(&a, c8, (t_u32)8U), 0U);
    status_is("cm_c3", t_arena_add_chunk(&a, c32, (t_u32)32U), 0U);
    status_is("cm_a1", t_arena_alloc(&a, (t_u32)8U, &p0), 0U);
    t_assert(at_offset(c16, p0, 0U));
    status_is("cm_mk", t_arena_mark(&a, &m), 0U);
    t_emit_u32("cm_mc", m.chunk);
    t_emit_u32("cm_mu", m.used);
    t_assert((m.chunk == 0U) ? T_TRUE : T_FALSE);
    t_assert((m.used == 8U) ? T_TRUE : T_FALSE);
    /* Spill: 20 skips the 8-byte chunk 1 and lands at chunk 2 offset 0. */
    status_is("cm_a2", t_arena_alloc(&a, (t_u32)20U, &spill), 0U);
    t_emit_u32("cm_u2", t_arena_used(&a));
    t_emit_u32("cm_c2i", a.cur);
    t_assert(at_offset(c32, spill, 0U));
    t_assert((a.cur == 2U) ? T_TRUE : T_FALSE);
    t_assert((t_arena_used(&a) == 44U) ? T_TRUE : T_FALSE);
    /* Same chunk past used, a chunk past cur, and too deep for its chunk. */
    ahead.chunk = 2U;
    ahead.used = 21U;
    status_is("cm_ah", t_arena_rewind(&a, ahead), 2U);
    high.chunk = 3U;
    high.used = 0U;
    status_is("cm_hi", t_arena_rewind(&a, high), 2U);
    deep.chunk = 1U;
    deep.used = 9U;
    status_is("cm_dp", t_arena_rewind(&a, deep), 2U);
    t_emit_u32("cm_u3", t_arena_used(&a));
    t_assert((t_arena_used(&a) == 44U) ? T_TRUE : T_FALSE);
    /* Back to chunk 0 at 8: base and used return to the marked ones. */
    status_is("cm_rw", t_arena_rewind(&a, m), 0U);
    t_emit_u32("cm_u4", t_arena_used(&a));
    t_emit_u32("cm_r4", t_arena_remaining(&a));
    t_emit_u32("cm_c4i", a.cur);
    t_emit_u32("cm_b4", a.base);
    t_assert((a.cur == 0U) ? T_TRUE : T_FALSE);
    t_assert((a.base == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_arena_used(&a) == 8U) ? T_TRUE : T_FALSE);
    t_assert((t_arena_remaining(&a) == 48U) ? T_TRUE : T_FALSE);
    /* The same 20 bytes come back at the same address. */
    status_is("cm_a3", t_arena_alloc(&a, (t_u32)20U, &again), 0U);
    t_emit_u32("cm_sm", (spill == again) ? 1U : 0U);
    t_emit_u32("cm_u5", t_arena_used(&a));
    t_assert((spill == again) ? T_TRUE : T_FALSE);
    t_assert(at_offset(c32, again, 0U));
    t_assert((t_arena_used(&a) == 44U) ? T_TRUE : T_FALSE);
    /* reset returns to chunk 0 offset 0 over the whole chain. */
    status_is("cm_rs", t_arena_reset(&a), 0U);
    t_emit_u32("cm_u6", t_arena_used(&a));
    t_emit_u32("cm_r6", t_arena_remaining(&a));
    t_emit_u32("cm_c6i", a.cur);
    t_emit_u32("cm_c6u", a.used);
    t_assert((a.cur == 0U) ? T_TRUE : T_FALSE);
    t_assert((a.used == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_arena_used(&a) == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_arena_remaining(&a) == 56U) ? T_TRUE : T_FALSE);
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
    test_chain_init_args();
    test_chain_add();
    test_chain_spill();
    test_chain_too_large();
    test_chain_mark_rewind();
    return 0;
}
