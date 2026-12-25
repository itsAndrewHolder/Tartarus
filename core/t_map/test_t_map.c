/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_map.h"
#include "t_map_u32.h"

/* CP 7.18: the byte-key map calls take one t_bytes_t key view. */
static t_bytes_t map_view(const t_u8 *ptr, t_u32 len)
{
    t_bytes_t v;

    v.ptr = ptr;
    v.len = len;
    return v;
}

/*
 * Unit tests for the generated t_map (byte keys) and t_map_u32 (u32 keys)
 * reference instances (CP 7.8; 16 entries each). Every test returns a
 * failure count and main emits the sum. Covers argument checks and init
 * refusal, put/get/overwrite/len/cap, the empty key, del and NOT_FOUND,
 * FULL at CAP and when the key bytes run out, tombstone churn with
 * compaction, iteration order and its invalidation, clear, the FNV-1a hash
 * vectors, and that no call leaves a page pinned. Maps and page tables are
 * automatic, as in test_t_vec.c. Keys are byte arrays (never the bytes of
 * a t_u32 object, whose order depends on the lane's endianness).
 */

/* Byte keys used below. */
static const t_u8 k_a[1] = {0x61U};
static const t_u8 k_b[1] = {0x62U};
static const t_u8 k_bb[2] = {0x62U, 0x62U};
static const t_u8 k_c[1] = {0x63U};
static const t_u8 k_q[1] = {0x71U};
static const t_u8 k_z[1] = {0x7AU};
static const t_u8 k_foobar[6] = {0x66U, 0x6FU, 0x6FU, 0x62U, 0x61U, 0x72U};

/* Trace a map status code and require it to equal want. */
static t_u32 m_is(const char *tag, t_map_status_t got, t_u32 want)
{
    t_emit_u32(tag, (t_u32)got);
    return (((t_u32)got == want) ? 0U : 1U);
}

/* Trace a map_u32 status code and require it to equal want. */
static t_u32 u_is(const char *tag, t_map_u32_status_t got, t_u32 want)
{
    t_emit_u32(tag, (t_u32)got);
    return (((t_u32)got == want) ? 0U : 1U);
}

/* Trace a value and require it to equal want. */
static t_u32 v_is(const char *tag, t_u32 got, t_u32 want)
{
    t_emit_u32(tag, got);
    return ((got == want) ? 0U : 1U);
}

/* The sum of the pin counts in a byte-key table (0 after every call). */
static t_u32 pins(const t_page_entry_t *table)
{
    t_u32 i;
    t_u32 n = 0U;

    for (i = 0U; i < (t_u32)T_MAP_PAGES; ++i) {
        n += table[i].pins;
    }
    return n;
}

/* The sum of the pin counts in a u32-key table. */
static t_u32 pins_u(const t_page_entry_t *table)
{
    t_u32 i;
    t_u32 n = 0U;

    for (i = 0U; i < (t_u32)T_MAP_U32_PAGES; ++i) {
        n += table[i].pins;
    }
    return n;
}

/* Set sp up over table, one frame per page, and start m on it. */
static t_u32 start(t_map_t *m, t_page_space_t *sp, t_page_entry_t *table)
{
    t_u32 n = (t_u32)T_MAP_PAGES;
    t_page_status_t ps = t_page_space_init(sp, n, table, n, &T_PAGE_OPS_NONE);
    t_u32 f = (ps == T_PAGE_OK) ? 0U : 1U;

    f += m_is("s_ok", t_map_init(m, sp), 0U);
    return f;
}

/* Start a u32-key map the same way. */
static t_u32 start_u(t_map_u32_t *m, t_page_space_t *sp, t_page_entry_t *table)
{
    t_u32 n = (t_u32)T_MAP_U32_PAGES;
    t_page_status_t ps = t_page_space_init(sp, n, table, n, &T_PAGE_OPS_NONE);
    t_u32 f = (ps == T_PAGE_OK) ? 0U : 1U;

    f += u_is("su_ok", t_map_u32_init(m, sp), 0U);
    return f;
}

/* ERR_ARG and RANGE paths; init refuses a used or a short space. */
static t_u32 test_args(void)
{
    t_map_t m;
    t_page_space_t sp;
    t_page_space_t raw;
    t_page_entry_t table[T_MAP_PAGES];
    t_u32 x = 7U;
    t_u32 frame = 0U;
    t_u32 f = 0U;

    raw.table = NULL;
    raw.ops = NULL;
    raw.n_pages = 0U;
    raw.n_frames = 0U;
    raw.n_used = 0U;
    raw.tick.hi = 0U;
    raw.tick.lo = 0U;
    raw.epoch.hi = 0U;
    raw.epoch.lo = 0U;
    raw.stats.hits = 0U;
    raw.stats.misses = 0U;
    raw.stats.evictions = 0U;
    f += m_is("a_in0", t_map_init(NULL, &sp), 8U);
    f += m_is("a_in1", t_map_init(&m, NULL), 8U);
    f += m_is("a_in2", t_map_init(&m, &raw), 8U);
    /* With one stripe the short space has no pages, so its init is refused and sp keeps raw. */
    sp = raw;
    (void)t_page_space_init(&sp, (t_u32)T_MAP_PAGES - 1U, table, (t_u32)T_MAP_PAGES - 1U,
                            &T_PAGE_OPS_NONE);
    f += m_is("a_in3", t_map_init(&m, &sp), 8U);
    (void)t_page_space_init(&sp, (t_u32)T_MAP_PAGES, table, (t_u32)T_MAP_PAGES, &T_PAGE_OPS_NONE);
    (void)t_page_pin(&sp, 0U, T_FALSE, &frame);
    f += m_is("a_in4", t_map_init(&m, &sp), 8U);
    f += start(&m, &sp, table);
    f += m_is("a_pu0", t_map_put(NULL, map_view(NULL, 0U), &x), 8U);
    f += m_is("a_pu1", t_map_put(&m, map_view(NULL, 1U), &x), 8U);
    f += m_is("a_pu2", t_map_put(&m, map_view(NULL, 0U), NULL), 8U);
    f += m_is("a_pu3", t_map_put(&m, map_view(NULL, ((t_u32)T_MAP_KEY_MAX + 1U)), &x), 8U);
    f += m_is("a_ge0", t_map_get(NULL, map_view(NULL, 0U), &x), 8U);
    f += m_is("a_ge1", t_map_get(&m, map_view(NULL, 0U), NULL), 8U);
    f += m_is("a_ge2", t_map_get(&m, map_view(NULL, 1U), &x), 8U);
    f += m_is("a_ge3", t_map_get(&m, map_view(k_a, ((t_u32)T_MAP_KEY_MAX + 1U)), &x), 3U);
    f += m_is("a_de0", t_map_del(NULL, map_view(NULL, 0U)), 8U);
    f += m_is("a_de1", t_map_del(&m, map_view(NULL, 1U)), 8U);
    f += m_is("a_cl0", t_map_clear(NULL), 8U);
    f += v_is("a_len0", t_map_len(NULL), 0U);
    f += v_is("a_cap0", t_map_cap(NULL), 0U);
    f += v_is("a_x", x, 7U);
    f += v_is("a_len", t_map_len(&m), 0U);
    f += v_is("a_cap", t_map_cap(&m), (t_u32)T_MAP_CAPACITY);
    f += v_is("a_pins", pins(table), 0U);
    return f;
}

/* put, get, overwrite, len and cap, and the empty key. */
static t_u32 test_put_get(void)
{
    t_map_t m;
    t_page_space_t sp;
    t_page_entry_t table[T_MAP_PAGES];
    t_u32 a = 11U;
    t_u32 b = 22U;
    t_u32 o = 0U;
    t_u32 f = 0U;

    f += start(&m, &sp, table);
    f += v_is("p_cap", t_map_cap(&m), (t_u32)T_MAP_CAPACITY);
    f += m_is("p_pa", t_map_put(&m, map_view(k_a, 1U), &a), 0U);
    f += m_is("p_pb", t_map_put(&m, map_view(k_b, 1U), &b), 0U);
    f += v_is("p_len2", t_map_len(&m), 2U);
    f += m_is("p_ga", t_map_get(&m, map_view(k_a, 1U), &o), 0U);
    f += v_is("p_va", o, 11U);
    f += m_is("p_pa2", t_map_put(&m, map_view(k_a, 1U), &b), 0U);
    f += v_is("p_len1", t_map_len(&m), 2U);
    f += m_is("p_ga2", t_map_get(&m, map_view(k_a, 1U), &o), 0U);
    f += v_is("p_va2", o, 22U);
    f += m_is("p_pe", t_map_put(&m, map_view(NULL, 0U), &a), 0U);
    f += m_is("p_ge", t_map_get(&m, map_view(NULL, 0U), &o), 0U);
    f += v_is("p_ve", o, 11U);
    f += v_is("p_len3", t_map_len(&m), 3U);
    f += m_is("p_nf", t_map_get(&m, map_view(k_c, 1U), &o), 2U);
    f += v_is("p_o", o, 11U);
    f += v_is("p_pins", pins(table), 0U);
    return f;
}

/* del drops a key; a second del is NOT_FOUND. */
static t_u32 test_del(void)
{
    t_map_t m;
    t_page_space_t sp;
    t_page_entry_t table[T_MAP_PAGES];
    t_u32 a = 5U;
    t_u32 o = 0U;
    t_u32 f = 0U;

    f += start(&m, &sp, table);
    f += m_is("d_pa", t_map_put(&m, map_view(k_a, 1U), &a), 0U);
    f += m_is("d_de", t_map_del(&m, map_view(k_a, 1U)), 0U);
    f += v_is("d_len0", t_map_len(&m), 0U);
    f += m_is("d_ge", t_map_get(&m, map_view(k_a, 1U), &o), 2U);
    f += v_is("d_o", o, 0U);
    f += m_is("d_de2", t_map_del(&m, map_view(k_a, 1U)), 2U);
    f += m_is("d_pe", t_map_del(&m, map_view(NULL, 0U)), 2U);
    f += v_is("d_pins", pins(table), 0U);
    return f;
}

/*
 * FULL at CAP for both maps and when the key bytes run out; an overwrite of a
 * present key is still OK.
 */
static t_u32 test_full(void)
{
    static t_u8 big[T_MAP_KEY_MAX];
    t_map_t m;
    t_map_u32_t mu;
    t_page_space_t sp;
    t_page_space_t spu;
    t_page_entry_t table[T_MAP_PAGES];
    t_page_entry_t table_u[T_MAP_U32_PAGES];
    t_u8 kb[1];
    t_u32 i;
    t_u32 x = 0U;
    t_u32 o = 0U;
    t_u32 f = 0U;

    for (i = 0U; i < (t_u32)T_MAP_KEY_MAX; ++i) {
        big[i] = (t_u8)(i & 0xFFU);
    }
    f += start(&m, &sp, table);
    for (i = 0U; i < (t_u32)T_MAP_CAPACITY; ++i) {
        kb[0] = (t_u8)(i + 1U);
        x = i + 1U;
        f += m_is("u_put", t_map_put(&m, map_view(kb, 1U), &x), 0U);
    }
    f += v_is("u_len", t_map_len(&m), (t_u32)T_MAP_CAPACITY);
    f += m_is("u_full", t_map_put(&m, map_view(k_z, 1U), &x), 1U);
    f += v_is("u_len2", t_map_len(&m), (t_u32)T_MAP_CAPACITY);
    kb[0] = 1U;
    x = 77U;
    f += m_is("u_over", t_map_put(&m, map_view(kb, 1U), &x), 0U);
    f += m_is("u_get", t_map_get(&m, map_view(kb, 1U), &o), 0U);
    f += v_is("u_val", o, 77U);
    f += v_is("u_pins", pins(table), 0U);
    f += start(&m, &sp, table);
    f += m_is("k_big", t_map_put(&m, map_view(big, (t_u32)T_MAP_KEY_MAX), &x), 0U);
    big[0] = (t_u8)(big[0] ^ 1U);
    f += m_is("k_big2", t_map_put(&m, map_view(big, (t_u32)T_MAP_KEY_MAX), &x), 1U);
    f += m_is("k_sm", t_map_put(&m, map_view(k_q, 1U), &x), 1U);
    f += m_is("k_empty", t_map_put(&m, map_view(k_q, 0U), &x), 0U);
    big[0] = (t_u8)(big[0] ^ 1U);
    x = 5U;
    f += m_is("k_over", t_map_put(&m, map_view(big, (t_u32)T_MAP_KEY_MAX), &x), 0U);
    f += m_is("k_get", t_map_get(&m, map_view(big, (t_u32)T_MAP_KEY_MAX), &o), 0U);
    f += v_is("k_val", o, 5U);
    f += v_is("k_len", t_map_len(&m), 2U);
    f += v_is("k_pins", pins(table), 0U);
    f += start_u(&mu, &spu, table_u);
    for (i = 0U; i < (t_u32)T_MAP_U32_CAPACITY; ++i) {
        x = i + 1U;
        f += u_is("u_put32", t_map_u32_put(&mu, i, &x), 0U);
    }
    x = 99U;
    f += u_is("u_full32", t_map_u32_put(&mu, 99U, &x), 1U);
    f += u_is("u_over32", t_map_u32_put(&mu, 0U, &x), 0U);
    f += u_is("u_get32", t_map_u32_get(&mu, 0U, &o), 0U);
    f += v_is("u_val32", o, 99U);
    f += v_is("u_pins32", pins_u(table_u), 0U);
    return f;
}

/* Delete and insert past CAP total inserts so compactions run; order and values survive. */
static t_u32 test_churn(void)
{
    t_map_t m;
    t_page_space_t sp;
    t_page_entry_t table[T_MAP_PAGES];
    t_map_iter_t it;
    t_u8 kb[1];
    t_u8 k[8];
    t_u32 kl = 0U;
    t_u32 i;
    t_u32 x;
    t_u32 o = 0U;
    t_u32 good = 0U;
    t_u32 f = 0U;

    f += start(&m, &sp, table);
    for (i = 0U; i < (t_u32)T_MAP_CAPACITY; ++i) {
        kb[0] = (t_u8)(i + 1U);
        x = i + 1U;
        f += m_is("c_put", t_map_put(&m, map_view(kb, 1U), &x), 0U);
    }
    for (i = 0U; i < (t_u32)T_MAP_CAPACITY; ++i) {
        kb[0] = (t_u8)(i + 1U);
        f += m_is("c_del", t_map_del(&m, map_view(kb, 1U)), 0U);
        kb[0] = (t_u8)(i + 100U);
        x = i + 100U;
        f += m_is("c_re", t_map_put(&m, map_view(kb, 1U), &x), 0U);
    }
    f += v_is("c_len", t_map_len(&m), (t_u32)T_MAP_CAPACITY);
    for (i = 0U; i < (t_u32)T_MAP_CAPACITY; ++i) {
        kb[0] = (t_u8)(i + 100U);
        o = 0U;
        good += ((t_map_get(&m, map_view(kb, 1U), &o) == T_MAP_OK) && (o == (i + 100U))) ? 1U : 0U;
        kb[0] = (t_u8)(i + 1U);
        good += (t_map_get(&m, map_view(kb, 1U), &o) == T_MAP_NOT_FOUND) ? 1U : 0U;
    }
    f += v_is("c_good", good, 2U * (t_u32)T_MAP_CAPACITY);
    good = 0U;
    f += m_is("c_ib", t_map_iter_begin(&m, &it), 0U);
    for (i = 0U; i < (t_u32)T_MAP_CAPACITY; ++i) {
        good += ((t_map_iter_next(&m, &it, k, 8U, &kl, &o) == T_MAP_OK) && (kl == 1U) &&
                 (k[0] == (t_u8)(i + 100U)) && (o == (i + 100U)))
                    ? 1U
                    : 0U;
    }
    f += v_is("c_order", good, (t_u32)T_MAP_CAPACITY);
    f += m_is("c_end", t_map_iter_next(&m, &it, k, 8U, &kl, &o), 4U);
    f += v_is("c_pins", pins(table), 0U);
    return f;
}

/* Iteration order, END, RANGE, and invalidation by put-del-clear but not overwrite. */
static t_u32 test_iter(void)
{
    t_map_t m;
    t_page_space_t sp;
    t_page_entry_t table[T_MAP_PAGES];
    t_map_iter_t it;
    t_u8 k[8];
    t_u32 kl = 0U;
    t_u32 o = 0U;
    t_u32 a = 3U;
    t_u32 b = 4U;
    t_u32 f = 0U;

    f += start(&m, &sp, table);
    f += m_is("i_ib0", t_map_iter_begin(&m, NULL), 8U);
    f += m_is("i_ib1", t_map_iter_begin(&m, &it), 0U);
    f += m_is("i_e0", t_map_iter_next(&m, &it, k, 8U, &kl, &o), 4U);
    f += m_is("i_pa", t_map_put(&m, map_view(k_a, 1U), &a), 0U);
    f += m_is("i_pb", t_map_put(&m, map_view(k_bb, 2U), &b), 0U);
    f += m_is("i_ib2", t_map_iter_begin(&m, &it), 0U);
    f += m_is("i_ra", t_map_iter_next(&m, &it, k, 0U, &kl, &o), 3U);
    f += m_is("i_g1", t_map_iter_next(&m, &it, k, 8U, &kl, &o), 0U);
    f += v_is("i_k1", kl, 1U);
    f += v_is("i_c1", (t_u32)k[0], 97U);
    f += v_is("i_v1", o, 3U);
    f += m_is("i_g2", t_map_iter_next(&m, &it, k, 8U, &kl, &o), 0U);
    f += v_is("i_k2", kl, 2U);
    f += v_is("i_v2", o, 4U);
    f += m_is("i_end", t_map_iter_next(&m, &it, k, 8U, &kl, &o), 4U);
    f += m_is("i_ib3", t_map_iter_begin(&m, &it), 0U);
    f += m_is("i_over", t_map_put(&m, map_view(k_a, 1U), &b), 0U);
    f += m_is("i_alive", t_map_iter_next(&m, &it, k, 8U, &kl, &o), 0U);
    f += v_is("i_vover", o, 4U);
    f += m_is("i_ib4", t_map_iter_begin(&m, &it), 0U);
    f += m_is("i_new", t_map_put(&m, map_view(k_c, 1U), &a), 0U);
    f += m_is("i_inv1", t_map_iter_next(&m, &it, k, 8U, &kl, &o), 5U);
    f += m_is("i_ib5", t_map_iter_begin(&m, &it), 0U);
    f += m_is("i_del", t_map_del(&m, map_view(k_a, 1U)), 0U);
    f += m_is("i_inv2", t_map_iter_next(&m, &it, k, 8U, &kl, &o), 5U);
    f += m_is("i_ib6", t_map_iter_begin(&m, &it), 0U);
    f += m_is("i_cl", t_map_clear(&m), 0U);
    f += m_is("i_inv3", t_map_iter_next(&m, &it, k, 8U, &kl, &o), 5U);
    f += m_is("i_era0", t_map_iter_next(NULL, &it, k, 8U, &kl, &o), 8U);
    f += m_is("i_era1", t_map_iter_next(&m, &it, k, 8U, NULL, &o), 8U);
    f += v_is("i_pins", pins(table), 0U);
    return f;
}

/* clear resets len; len and cap of an emptied map. */
static t_u32 test_clear(void)
{
    t_map_t m;
    t_page_space_t sp;
    t_page_entry_t table[T_MAP_PAGES];
    t_u32 a = 1U;
    t_u32 o = 0U;
    t_u32 f = 0U;

    f += start(&m, &sp, table);
    f += m_is("l_pa", t_map_put(&m, map_view(k_a, 1U), &a), 0U);
    f += m_is("l_cl", t_map_clear(&m), 0U);
    f += v_is("l_len", t_map_len(&m), 0U);
    f += m_is("l_ge", t_map_get(&m, map_view(k_a, 1U), &o), 2U);
    f += m_is("l_cl0", t_map_clear(&m), 0U);
    f += m_is("l_pa2", t_map_put(&m, map_view(k_a, 1U), &a), 0U);
    f += v_is("l_len1", t_map_len(&m), 1U);
    f += v_is("l_pins", pins(table), 0U);
    return f;
}

/* The FNV-1a vectors and the empty/NULL-key equivalence. */
static t_u32 test_hash(void)
{
    t_u32 f = 0U;

    f += v_is("h_empty", t_map_hash(NULL, 0U), (t_u32)0x811C9DC5UL);
    f += v_is("h_e2", t_map_hash(k_a, 0U), (t_u32)0x811C9DC5UL);
    f += v_is("h_a", t_map_hash(k_a, 1U), (t_u32)0xE40C292CUL);
    f += v_is("h_foo", t_map_hash(k_foobar, 6U), (t_u32)0xBF9CF968UL);
    return f;
}

/* t_u32 keys: put, get, overwrite, del, iteration order and END, with keys 0 and 0xFFFFFFFF. */
static t_u32 test_u32(void)
{
    t_map_u32_t m;
    t_page_space_t sp;
    t_page_entry_t table[T_MAP_U32_PAGES];
    t_map_u32_iter_t it;
    t_u32 kmax = (t_u32)0xFFFFFFFFUL;
    t_u32 a = 1U;
    t_u32 b = 2U;
    t_u32 k = 0U;
    t_u32 o = 0U;
    t_u32 f = 0U;

    f += start_u(&m, &sp, table);
    f += u_is("w_a0", t_map_u32_get(NULL, 0U, &o), 8U);
    f += u_is("w_a1", t_map_u32_put(&m, 0U, NULL), 8U);
    f += u_is("w_p0", t_map_u32_put(&m, 0U, &a), 0U);
    f += u_is("w_pm", t_map_u32_put(&m, kmax, &b), 0U);
    f += u_is("w_g0", t_map_u32_get(&m, 0U, &o), 0U);
    f += v_is("w_v0", o, 1U);
    f += u_is("w_gm", t_map_u32_get(&m, kmax, &o), 0U);
    f += v_is("w_vm", o, 2U);
    f += u_is("w_nf", t_map_u32_get(&m, 7U, &o), 2U);
    f += u_is("w_ov", t_map_u32_put(&m, 0U, &b), 0U);
    f += v_is("w_len", t_map_u32_len(&m), 2U);
    f += u_is("w_ib", t_map_u32_iter_begin(&m, &it), 0U);
    f += u_is("w_n0", t_map_u32_iter_next(&m, &it, NULL, &o), 8U);
    f += u_is("w_n1", t_map_u32_iter_next(&m, &it, &k, &o), 0U);
    f += v_is("w_k1", k, 0U);
    f += v_is("w_o1", o, 2U);
    f += u_is("w_n2", t_map_u32_iter_next(&m, &it, &k, &o), 0U);
    f += v_is("w_k2", k, kmax);
    f += u_is("w_n3", t_map_u32_iter_next(&m, &it, &k, &o), 4U);
    f += u_is("w_d0", t_map_u32_del(&m, 0U), 0U);
    f += u_is("w_d1", t_map_u32_del(&m, 0U), 2U);
    f += u_is("w_inv", t_map_u32_iter_next(&m, &it, &k, &o), 5U);
    f += v_is("w_len1", t_map_u32_len(&m), 1U);
    f += u_is("w_cl", t_map_u32_clear(&m), 0U);
    f += v_is("w_len0", t_map_u32_len(&m), 0U);
    f += v_is("w_cap", t_map_u32_cap(&m), (t_u32)T_MAP_U32_CAPACITY);
    f += v_is("w_cap0", t_map_u32_cap(NULL), 0U);
    f += v_is("w_h0", t_map_u32_hash(0U), (t_u32)0xCAA3CAA3UL);
    f += v_is("w_h1", t_map_u32_hash(1U), (t_u32)0x12D60BF6UL);
    f += v_is("w_hm", t_map_u32_hash(kmax), (t_u32)0xBD55FC18UL);
    f += v_is("w_pins", pins_u(table), 0U);
    return f;
}

/* t_u32 keys: delete and insert past CAP total inserts so compactions run. */
static t_u32 test_u32_churn(void)
{
    t_map_u32_t m;
    t_page_space_t sp;
    t_page_entry_t table[T_MAP_U32_PAGES];
    t_map_u32_iter_t it;
    t_u32 i;
    t_u32 k = 0U;
    t_u32 o = 0U;
    t_u32 good = 0U;
    t_u32 f = 0U;

    f += start_u(&m, &sp, table);
    for (i = 0U; i < (t_u32)T_MAP_U32_CAPACITY; ++i) {
        good += (t_map_u32_put(&m, i + 1000U, &i) == T_MAP_U32_OK) ? 1U : 0U;
    }
    for (i = 0U; i < (t_u32)T_MAP_U32_CAPACITY; ++i) {
        good += (t_map_u32_del(&m, i + 1000U) == T_MAP_U32_OK) ? 1U : 0U;
        good += (t_map_u32_put(&m, i + 2000U, &i) == T_MAP_U32_OK) ? 1U : 0U;
    }
    f += v_is("wc_ops", good, 3U * (t_u32)T_MAP_U32_CAPACITY);
    good = 0U;
    f += u_is("wc_ib", t_map_u32_iter_begin(&m, &it), 0U);
    for (i = 0U; i < (t_u32)T_MAP_U32_CAPACITY; ++i) {
        good += ((t_map_u32_iter_next(&m, &it, &k, &o) == T_MAP_U32_OK) && (k == (i + 2000U)) &&
                 (o == i))
                    ? 1U
                    : 0U;
        good += (t_map_u32_get(&m, i + 1000U, &o) == T_MAP_U32_NOT_FOUND) ? 1U : 0U;
    }
    f += v_is("wc_order", good, 2U * (t_u32)T_MAP_U32_CAPACITY);
    f += v_is("wc_len", t_map_u32_len(&m), (t_u32)T_MAP_U32_CAPACITY);
    f += v_is("wc_pins", pins_u(table), 0U);
    return f;
}

/*
 * The largest epoch refuses every structural change (an overwrite and a
 * missed delete still answer); a page at the pin limit or in a foreign frame
 * makes access PAGE_FAULT and changes nothing.
 */
static t_u32 test_limits(void)
{
    t_map_t m;
    t_page_space_t sp;
    t_page_entry_t table[T_MAP_PAGES];
    t_map_iter_t it;
    t_u8 k[4];
    t_u32 kl = 0U;
    t_u32 x = 6U;
    t_u32 o = 0U;
    t_u32 f = 0U;

    f += start(&m, &sp, table);
    f += m_is("e_pa", t_map_put(&m, map_view(k_a, 1U), &x), 0U);
    sp.epoch.hi = (t_u32)0xFFFFFFFFUL;
    sp.epoch.lo = (t_u32)0xFFFFFFFFUL;
    f += m_is("e_it", t_map_iter_begin(&m, &it), 0U);
    f += m_is("e_pn", t_map_put(&m, map_view(k_b, 1U), &x), 7U);
    f += m_is("e_de", t_map_del(&m, map_view(k_a, 1U)), 7U);
    f += m_is("e_dn", t_map_del(&m, map_view(k_c, 1U)), 2U);
    f += m_is("e_cl", t_map_clear(&m), 7U);
    x = 12U;
    f += m_is("e_ov", t_map_put(&m, map_view(k_a, 1U), &x), 0U);
    f += m_is("e_nx", t_map_iter_next(&m, &it, k, 4U, &kl, &o), 0U);
    f += v_is("e_o", o, 12U);
    f += v_is("e_len", t_map_len(&m), 1U);
    f += start(&m, &sp, table);
    f += m_is("n_pa", t_map_put(&m, map_view(k_a, 1U), &x), 0U);
    table[0].pins = (t_u32)T_PAGE_PIN_MAX;
    f += m_is("n_ge", t_map_get(&m, map_view(k_a, 1U), &o), 6U);
    f += m_is("n_pb", t_map_put(&m, map_view(k_b, 1U), &x), 6U);
    f += v_is("n_len", t_map_len(&m), 1U);
    table[0].pins = 0U;
    f += m_is("n_ge2", t_map_get(&m, map_view(k_a, 1U), &o), 0U);
    f += m_is("n_gb", t_map_get(&m, map_view(k_b, 1U), &o), 2U);
    table[0].frame = (t_u32)T_MAP_PAGES;
    f += m_is("g_ge", t_map_get(&m, map_view(k_a, 1U), &o), 6U);
    table[0].frame = 0U;
    f += m_is("g_ge2", t_map_get(&m, map_view(k_a, 1U), &o), 0U);
    f += v_is("g_o", o, 12U);
    f += v_is("g_pins", pins(table), 0U);
    return f;
}

/* Fill m to its capacity with keys 0, 1, ..., then delete key 0: the next new key must compact. */
static t_u32 fill_hole(t_map_u32_t *m)
{
    t_u32 f = 0U;
    t_u32 i;

    for (i = 0U; i < (t_u32)T_MAP_U32_CAPACITY; ++i) {
        f += u_is("h_pu", t_map_u32_put(m, i, &i), 0U);
    }
    f += u_is("h_de", t_map_u32_del(m, 0U), 0U);
    return f;
}

/*
 * A put that compacts takes two epoch steps: one step before the last value
 * it is refused and changes nothing, while a put that needs one step still
 * goes in; just below 2^32 both steps are there and the epoch carries.
 */
static t_u32 test_epoch_room(void)
{
    const t_u32 top = (t_u32)0xFFFFFFFFUL;
    t_map_u32_t m;
    t_page_space_t sp;
    t_page_entry_t table[T_MAP_U32_PAGES];
    t_map_u32_iter_t old;
    t_u32 k = 0U;
    t_u32 x = 77U;
    t_u32 o = 0U;
    t_u32 f = 0U;

    f += start_u(&m, &sp, table);
    f += fill_hole(&m);
    sp.epoch.hi = top;
    sp.epoch.lo = top - 1U;
    f += u_is("r_two", t_map_u32_put(&m, 900U, &x), 7U);
    f += v_is("r_len", t_map_u32_len(&m), (t_u32)T_MAP_U32_CAPACITY - 1U);
    f += v_is("r_same", sp.epoch.lo, top - 1U);
    f += u_is("r_g1", t_map_u32_get(&m, 1U, &o), 0U);
    f += u_is("r_de", t_map_u32_del(&m, 1U), 0U);
    f += u_is("r_de2", t_map_u32_del(&m, 2U), 7U);
    /* The same put with the epoch just below 2^32: two steps, one carry. */
    f += start_u(&m, &sp, table);
    f += fill_hole(&m);
    sp.epoch.lo = top;
    f += u_is("r_ob", t_map_u32_iter_begin(&m, &old), 0U);
    f += u_is("r_pu", t_map_u32_put(&m, 900U, &x), 0U);
    f += v_is("r_hi", sp.epoch.hi, 1U);
    f += v_is("r_lo", sp.epoch.lo, 1U);
    f += u_is("r_on", t_map_u32_iter_next(&m, &old, &k, &o), 5U);
    f += u_is("r_g9", t_map_u32_get(&m, 900U, &o), 0U);
    f += v_is("r_o9", o, 77U);
    /* Every later border is the same: only the last value of both words refuses. */
    f += u_is("r_d9", t_map_u32_del(&m, 900U), 0U);
    sp.epoch.lo = top - 1U;
    f += u_is("r_p3", t_map_u32_put(&m, 901U, &x), 0U);
    f += v_is("r_hi3", sp.epoch.hi, 2U);
    f += v_is("r_lo3", sp.epoch.lo, 0U);
    f += v_is("r_ln3", t_map_u32_len(&m), (t_u32)T_MAP_U32_CAPACITY);
    return f;
}

/*
 * clear needs no page (CP 7.19a): with the map's page at the pin limit it
 * still empties the map, every call that needs the index answers
 * PAGE_FAULT until the index wipe can run, and the first call after the
 * page is free finishes the wipe, so the old keys are gone and new ones go
 * in.
 */
static t_u32 test_clear_fault(void)
{
    t_map_t m;
    t_page_space_t sp;
    t_page_entry_t table[T_MAP_PAGES];
    t_u32 a = 1U;
    t_u32 b = 2U;
    t_u32 o = 0U;
    t_u32 f = 0U;

    f += start(&m, &sp, table);
    f += m_is("v_pa", t_map_put(&m, map_view(k_a, 1U), &a), 0U);
    f += m_is("v_pb", t_map_put(&m, map_view(k_b, 1U), &b), 0U);
    table[0].pins = (t_u32)T_PAGE_PIN_MAX;
    f += m_is("v_cl", t_map_clear(&m), 0U);
    f += v_is("v_len", t_map_len(&m), 0U);
    f += m_is("v_ga", t_map_get(&m, map_view(k_a, 1U), &o), 6U);
    f += m_is("v_pc", t_map_put(&m, map_view(k_c, 1U), &a), 6U);
    f += v_is("v_len2", t_map_len(&m), 0U);
    table[0].pins = 0U;
    f += m_is("v_ga2", t_map_get(&m, map_view(k_a, 1U), &o), 2U);
    f += m_is("v_pb2", t_map_put(&m, map_view(k_b, 1U), &b), 0U);
    f += m_is("v_gb", t_map_get(&m, map_view(k_b, 1U), &o), 0U);
    f += v_is("v_ob", o, 2U);
    f += v_is("v_len3", t_map_len(&m), 1U);
    f += v_is("v_pins", pins(table), 0U);
    return f;
}

/* The same for the map with t_u32 keys (CP 9.13m). */
static t_u32 test_u32_clear_fault(void)
{
    t_map_u32_t m;
    t_page_space_t sp;
    t_page_entry_t table[T_MAP_U32_PAGES];
    t_u32 a = 1U;
    t_u32 b = 2U;
    t_u32 o = 0U;
    t_u32 f = 0U;

    f += start_u(&m, &sp, table);
    f += u_is("w_pa", t_map_u32_put(&m, 10U, &a), 0U);
    f += u_is("w_pb", t_map_u32_put(&m, 20U, &b), 0U);
    table[0].pins = (t_u32)T_PAGE_PIN_MAX;
    f += u_is("w_cl", t_map_u32_clear(&m), 0U);
    f += v_is("w_len", t_map_u32_len(&m), 0U);
    f += u_is("w_ga", t_map_u32_get(&m, 10U, &o), 6U);
    f += u_is("w_pc", t_map_u32_put(&m, 30U, &a), 6U);
    f += v_is("w_len2", t_map_u32_len(&m), 0U);
    table[0].pins = 0U;
    f += u_is("w_ga2", t_map_u32_get(&m, 10U, &o), 2U);
    f += u_is("w_pb2", t_map_u32_put(&m, 20U, &b), 0U);
    f += u_is("w_gb", t_map_u32_get(&m, 20U, &o), 0U);
    f += v_is("w_ob", o, 2U);
    f += v_is("w_len3", t_map_u32_len(&m), 1U);
    f += v_is("w_pins", pins_u(table), 0U);
    return f;
}

int main(void)
{
    t_u32 fails = 0U;

    fails += test_args();
    fails += test_put_get();
    fails += test_del();
    fails += test_full();
    fails += test_churn();
    fails += test_iter();
    fails += test_clear();
    fails += test_hash();
    fails += test_u32();
    fails += test_u32_churn();
    fails += test_limits();
    fails += test_epoch_room();
    fails += test_clear_fault();
    fails += test_u32_clear_fault();
    t_emit_u32("fails", fails);
    return (int)fails;
}

