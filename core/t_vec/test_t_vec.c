/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_vec.h"
#include "t_arch_mock.c"

/*
 * Unit tests for the generated t_vec reference instance (CP 7.6; 2 pages
 * of 16 t_u32 elements): argument checks and corrupt vectors, filling to
 * FULL with nothing reallocated, LIFO pop to EMPTY, get and set by value
 * and RANGE, pins and unpin, clear and reserve, iteration and its
 * invalidation by push, pop and clear (not by set), the pin limit and the
 * epoch limit, the space deciding the capacity, a small worklist walk
 * that replaces a recursive tree walk, and the shared calls without a
 * container. Vectors are automatic, as in
 * test_t_pool.c (clang 20's TypeSanitizer misreads writes into array
 * members of static structs). Every checked value is also traced so
 * L4-diff-exec compares the lanes.
 */

/* Trace a status code and require it to equal want. */
static void status_is(const char *tag, t_vec_status_t got, t_u32 want)
{
    t_emit_u32(tag, (t_u32)got);
    t_assert(((t_u32)got == want) ? T_TRUE : T_FALSE);
}

/* Trace a page-space status code and require it to equal want. */
static void page_is(const char *tag, t_page_status_t got, t_u32 want)
{
    t_emit_u32(tag, (t_u32)got);
    t_assert(((t_u32)got == want) ? T_TRUE : T_FALSE);
}

/* Trace a value and require it to equal want. */
static void u32_is(const char *tag, t_u32 got, t_u32 want)
{
    t_emit_u32(tag, got);
    t_assert((got == want) ? T_TRUE : T_FALSE);
}

/* The capacity of the reference instance over a full space. */
static t_u32 slots(void)
{
    return (t_u32)T_VEC_PAGES * (t_u32)T_VEC_PER_PAGE;
}

/* Set sp up over table, one frame per page, and start v on it. */
static t_vec_status_t start(t_vec_t *v, t_page_space_t *sp, t_page_entry_t *table)
{
    t_u32 n = (t_u32)T_VEC_PAGES;
    t_page_status_t ps = t_page_space_init(sp, n, table, n, &T_PAGE_OPS_NONE);

    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
    return t_vec_init(v, sp);
}

/* The epoch bumps from e0 to now; 0xFFFFFFFF when the high word moved. */
static t_u32 bumps(const t_page_space_t *sp, t_page_count_t e0)
{
    t_page_count_t now = t_page_epoch(sp);

    return (now.hi == e0.hi) ? t_wrap_sub_u32(now.lo, e0.lo) : (t_u32)0xFFFFFFFFUL;
}

/* The sum of the pin counts in table (0 after every t_vec call). */
static t_u32 pins(const t_page_entry_t *table)
{
    t_u32 i;
    t_u32 n = 0U;

    for (i = 0U; i < (t_u32)T_VEC_PAGES; ++i) {
        n += table[i].pins;
    }
    return n;
}

/* NULL and uninitialised arguments are ERR_ARG and change nothing. */
static void test_bad_args(void)
{
    t_vec_t v;
    t_page_space_t sp;
    t_page_space_t raw;
    t_page_entry_t table[T_VEC_PAGES];
    t_vec_iter_t it;
    t_u32 x = 7U;
    const t_u32 *rp = NULL;
    t_u32 *wp = NULL;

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
    status_is("a_in0", t_vec_init(NULL, &sp), 8U);
    status_is("a_in1", t_vec_init(&v, NULL), 8U);
    status_is("a_in2", t_vec_init(&v, &raw), 8U);
    status_is("a_ok", start(&v, &sp, table), 0U);
    status_is("a_pu0", t_vec_push(NULL, &x), 8U);
    status_is("a_pu1", t_vec_push(&v, NULL), 8U);
    status_is("a_po0", t_vec_pop(NULL, &x), 8U);
    status_is("a_po1", t_vec_pop(&v, NULL), 8U);
    status_is("a_ge0", t_vec_get(NULL, 0U, &x), 8U);
    status_is("a_ge1", t_vec_get(&v, 0U, NULL), 8U);
    status_is("a_se0", t_vec_set(NULL, 0U, &x), 8U);
    status_is("a_se1", t_vec_set(&v, 0U, NULL), 8U);
    status_is("a_pr0", t_vec_pin_read(NULL, 0U, &rp), 8U);
    status_is("a_pr1", t_vec_pin_read(&v, 0U, NULL), 8U);
    status_is("a_pw0", t_vec_pin_write(NULL, 0U, &wp), 8U);
    status_is("a_pw1", t_vec_pin_write(&v, 0U, NULL), 8U);
    status_is("a_un0", t_vec_unpin(NULL, 0U), 8U);
    status_is("a_cl0", t_vec_clear(NULL), 8U);
    status_is("a_rs0", t_vec_reserve(NULL, 0U), 8U);
    status_is("a_ib0", t_vec_iter_begin(NULL, &it), 8U);
    status_is("a_ib1", t_vec_iter_begin(&v, NULL), 8U);
    status_is("a_ok2", t_vec_iter_begin(&v, &it), 0U);
    status_is("a_in0b", t_vec_iter_next(NULL, &it, &x), 8U);
    status_is("a_in1b", t_vec_iter_next(&v, NULL, &x), 8U);
    status_is("a_in2b", t_vec_iter_next(&v, &it, NULL), 8U);
    u32_is("a_len0", t_vec_len(NULL), 0U);
    u32_is("a_cap0", t_vec_cap(NULL), 0U);
    u32_is("a_x", x, 7U);
    u32_is("a_rp", (rp == NULL) ? 1U : 0U, 1U);
    u32_is("a_wp", (wp == NULL) ? 1U : 0U, 1U);
    u32_is("a_len", t_vec_len(&v), 0U);
    u32_is("a_pins", pins(table), 0U);
}

/* A vector whose fields were changed behind its back is refused. */
static void test_corrupt(void)
{
    t_vec_t v;
    t_page_space_t sp;
    t_page_entry_t table[T_VEC_PAGES];
    t_u32 x = 1U;

    status_is("c_ok", start(&v, &sp, table), 0U);
    v.len = v.cap + 1U;
    status_is("c_len", t_vec_push(&v, &x), 8U);
    u32_is("c_lenq", t_vec_len(&v), 0U);
    v.len = 0U;
    v.cap = 17U;
    status_is("c_cap", t_vec_push(&v, &x), 8U);
    v.cap = slots() + (t_u32)T_VEC_PER_PAGE;
    status_is("c_big", t_vec_push(&v, &x), 8U);
    v.cap = 0U;
    status_is("c_zero", t_vec_push(&v, &x), 8U);
    u32_is("c_capq", t_vec_cap(&v), 0U);
    v.cap = slots();
    v.space = NULL;
    status_is("c_sp", t_vec_push(&v, &x), 8U);
    v.space = &sp;
    status_is("c_back", t_vec_push(&v, &x), 0U);
}

/* Fill to FULL, nothing moves, then pop everything back in LIFO order. */
static void test_fill(void)
{
    t_vec_t v;
    t_page_space_t sp;
    t_page_entry_t table[T_VEC_PAGES];
    t_u32 i;
    t_u32 ok = 0U;
    t_u32 good = 0U;
    t_u32 x = 0U;
    t_page_count_t e0;

    status_is("f_ok", start(&v, &sp, table), 0U);
    u32_is("f_cap", t_vec_cap(&v), slots());
    status_is("f_rs", t_vec_reserve(&v, slots()), 0U);
    status_is("f_rs1", t_vec_reserve(&v, slots() + 1U), 1U);
    for (i = 0U; i < slots(); ++i) {
        x = (i * 3U) + 1U;
        ok += (t_vec_push(&v, &x) == T_VEC_OK) ? 1U : 0U;
    }
    u32_is("f_pushed", ok, slots());
    u32_is("f_len", t_vec_len(&v), slots());
    status_is("f_rs0", t_vec_reserve(&v, 0U), 0U);
    status_is("f_rsf", t_vec_reserve(&v, 1U), 1U);
    e0 = t_page_epoch(&sp);
    x = 99U;
    status_is("f_full", t_vec_push(&v, &x), 1U);
    u32_is("f_lenf", t_vec_len(&v), slots());
    u32_is("f_ep", bumps(&sp, e0), 0U);
    u32_is("f_f0", table[0].frame, 0U);
    u32_is("f_f1", table[1].frame, 1U);
    for (i = 0U; i < slots(); ++i) {
        good += ((t_vec_get(&v, i, &x) == T_VEC_OK) && (x == ((i * 3U) + 1U))) ? 1U : 0U;
    }
    u32_is("f_get", good, slots());
    good = 0U;
    for (i = slots(); i > 0U; --i) {
        good += ((t_vec_pop(&v, &x) == T_VEC_OK) && (x == (((i - 1U) * 3U) + 1U))) ? 1U : 0U;
    }
    u32_is("f_pop", good, slots());
    x = 5U;
    status_is("f_empty", t_vec_pop(&v, &x), 2U);
    u32_is("f_x", x, 5U);
    u32_is("f_len0", t_vec_len(&v), 0U);
    u32_is("f_ep2", bumps(&sp, e0), slots());
    u32_is("f_pins", pins(table), 0U);
}

/* get and set copy by value; indices at or past len are RANGE. */
static void test_get_set(void)
{
    t_vec_t v;
    t_page_space_t sp;
    t_page_entry_t table[T_VEC_PAGES];
    t_u32 i;
    t_u32 x;
    t_page_count_t e0;

    status_is("g_ok", start(&v, &sp, table), 0U);
    x = 4U;
    status_is("g_r0", t_vec_get(&v, 0U, &x), 3U);
    status_is("g_s0", t_vec_set(&v, 0U, &x), 3U);
    u32_is("g_x", x, 4U);
    for (i = 0U; i < 20U; ++i) {
        x = i + 100U;
        status_is("g_pu", t_vec_push(&v, &x), 0U);
    }
    e0 = t_page_epoch(&sp);
    x = 777U;
    /* A clean page, as after its write-out: set has to mark it again. */
    table[1].flags = (table[1].flags & ~3U) | (t_u32)T_PAGE_RESIDENT;
    status_is("g_s17", t_vec_set(&v, 17U, &x), 0U);
    u32_is("g_ep", bumps(&sp, e0), 0U);
    x = 0U;
    status_is("g_g17", t_vec_get(&v, 17U, &x), 0U);
    u32_is("g_v17", x, 777U);
    status_is("g_g16", t_vec_get(&v, 16U, &x), 0U);
    u32_is("g_v16", x, 116U);
    status_is("g_g20", t_vec_get(&v, 20U, &x), 3U);
    u32_is("g_v20", x, 116U);
    status_is("g_s20", t_vec_set(&v, 20U, &x), 3U);
    status_is("g_gmx", t_vec_get(&v, (t_u32)0xFFFFFFFFUL, &x), 3U);
    status_is("g_smx", t_vec_set(&v, (t_u32)0xFFFFFFFFUL, &x), 3U);
    u32_is("g_len", t_vec_len(&v), 20U);
    u32_is("g_d1", table[1].flags & 3U, (t_u32)T_PAGE_DIRTY);
    u32_is("g_pins", pins(table), 0U);
}

/* pin_read and pin_write give the element in place until unpin. */
static void test_pins(void)
{
    t_vec_t v;
    t_page_space_t sp;
    t_page_entry_t table[T_VEC_PAGES];
    const t_u32 *rp = NULL;
    t_u32 *wp = NULL;
    t_u32 x = 10U;
    t_u32 i;

    status_is("p_ok", start(&v, &sp, table), 0U);
    status_is("p_r0", t_vec_pin_read(&v, 0U, &rp), 3U);
    status_is("p_w0", t_vec_pin_write(&v, 0U, &wp), 3U);
    u32_is("p_nul", ((rp == NULL) && (wp == NULL)) ? 1U : 0U, 1U);
    for (i = 0U; i < 18U; ++i) {
        x = i + 10U;
        status_is("p_pu", t_vec_push(&v, &x), 0U);
    }
    table[1].flags = (table[1].flags & ~3U) | (t_u32)T_PAGE_RESIDENT;
    status_is("p_w17", t_vec_pin_write(&v, 17U, &wp), 0U);
    u32_is("p_d1", table[1].flags & 3U, (t_u32)T_PAGE_DIRTY);
    u32_is("p_pin1", table[1].pins, 1U);
    *wp = 4242U;
    status_is("p_r17", t_vec_pin_read(&v, 17U, &rp), 0U);
    u32_is("p_pin2", table[1].pins, 2U);
    u32_is("p_rv", *rp, 4242U);
    u32_is("p_same", (rp == wp) ? 1U : 0U, 1U);
    /* Any element of the page gives its pin back, also one past the length. */
    status_is("p_r16", t_vec_pin_read(&v, 16U, &rp), 0U);
    status_is("p_u19", t_vec_unpin(&v, 19U), 0U);
    u32_is("p_pin3", table[1].pins, 2U);
    status_is("p_u1", t_vec_unpin(&v, 17U), 0U);
    status_is("p_u2", t_vec_unpin(&v, 16U), 0U);
    status_is("p_u3", t_vec_unpin(&v, 17U), 6U);
    status_is("p_ucap", t_vec_unpin(&v, slots()), 3U);
    x = 0U;
    status_is("p_get", t_vec_get(&v, 17U, &x), 0U);
    u32_is("p_gv", x, 4242U);
    status_is("p_r18", t_vec_pin_read(&v, 18U, &rp), 3U);
    u32_is("p_pins", pins(table), 0U);
}

/* clear empties the vector and bumps the epoch; reserve only checks. */
static void test_clear_reserve(void)
{
    t_vec_t v;
    t_page_space_t sp;
    t_page_entry_t table[T_VEC_PAGES];
    t_u32 x = 3U;
    t_page_count_t e0;

    status_is("r_ok", start(&v, &sp, table), 0U);
    status_is("r_pu", t_vec_push(&v, &x), 0U);
    status_is("r_pu2", t_vec_push(&v, &x), 0U);
    status_is("r_rs", t_vec_reserve(&v, slots() - 2U), 0U);
    status_is("r_rsf", t_vec_reserve(&v, slots() - 1U), 1U);
    status_is("r_rsm", t_vec_reserve(&v, (t_u32)0xFFFFFFFFUL), 1U);
    u32_is("r_len", t_vec_len(&v), 2U);
    e0 = t_page_epoch(&sp);
    status_is("r_cl", t_vec_clear(&v), 0U);
    u32_is("r_len0", t_vec_len(&v), 0U);
    u32_is("r_ep", bumps(&sp, e0), 1U);
    status_is("r_cl2", t_vec_clear(&v), 0U);
    u32_is("r_ep2", bumps(&sp, e0), 2U);
    status_is("r_get", t_vec_get(&v, 0U, &x), 3U);
    status_is("r_rsa", t_vec_reserve(&v, slots()), 0U);
}

/* Iteration in index order; push, pop and clear invalidate it, set does not. */
static void test_iter(void)
{
    t_vec_t v;
    t_page_space_t sp;
    t_page_entry_t table[T_VEC_PAGES];
    t_vec_iter_t it;
    t_u32 i;
    t_u32 x;
    t_u32 good = 0U;

    status_is("i_ok", start(&v, &sp, table), 0U);
    status_is("i_b0", t_vec_iter_begin(&v, &it), 0U);
    status_is("i_end0", t_vec_iter_next(&v, &it, &x), 4U);
    for (i = 0U; i < 20U; ++i) {
        x = i * 7U;
        status_is("i_pu", t_vec_push(&v, &x), 0U);
    }
    status_is("i_b1", t_vec_iter_begin(&v, &it), 0U);
    x = 1U;
    status_is("i_set", t_vec_set(&v, 3U, &x), 0U);
    for (i = 0U; i < 20U; ++i) {
        if (t_vec_iter_next(&v, &it, &x) == T_VEC_OK) {
            good += (x == ((i == 3U) ? 1U : (i * 7U))) ? 1U : 0U;
        }
    }
    u32_is("i_all", good, 20U);
    x = 55U;
    status_is("i_end", t_vec_iter_next(&v, &it, &x), 4U);
    u32_is("i_x", x, 55U);
    status_is("i_b2", t_vec_iter_begin(&v, &it), 0U);
    status_is("i_pu2", t_vec_push(&v, &x), 0U);
    status_is("i_inv1", t_vec_iter_next(&v, &it, &x), 5U);
    status_is("i_b3", t_vec_iter_begin(&v, &it), 0U);
    status_is("i_po", t_vec_pop(&v, &x), 0U);
    status_is("i_inv2", t_vec_iter_next(&v, &it, &x), 5U);
    status_is("i_b4", t_vec_iter_begin(&v, &it), 0U);
    status_is("i_cl", t_vec_clear(&v), 0U);
    status_is("i_inv3", t_vec_iter_next(&v, &it, &x), 5U);
    status_is("i_b5", t_vec_iter_begin(&v, &it), 0U);
    x = 9U;
    status_is("i_full", t_vec_pop(&v, &x), 2U);
    status_is("i_still", t_vec_iter_next(&v, &it, &x), 4U);
    u32_is("i_pins", pins(table), 0U);
}

/* A page at the pin limit makes every access PAGE_FAULT; the vector stays as it is. */
static void test_pin_limit(void)
{
    t_vec_t v;
    t_page_space_t sp;
    t_page_entry_t table[T_VEC_PAGES];
    t_vec_iter_t it;
    const t_u32 *rp = NULL;
    t_u32 x = 8U;
    t_page_count_t e0;

    status_is("l_ok", start(&v, &sp, table), 0U);
    status_is("l_pu", t_vec_push(&v, &x), 0U);
    status_is("l_ib", t_vec_iter_begin(&v, &it), 0U);
    table[0].pins = (t_u32)T_PAGE_PIN_MAX;
    status_is("l_in", t_vec_iter_next(&v, &it, &x), 6U);
    u32_is("l_idx", it.index, 0U);
    e0 = t_page_epoch(&sp);
    status_is("l_pu2", t_vec_push(&v, &x), 6U);
    status_is("l_po", t_vec_pop(&v, &x), 6U);
    status_is("l_ge", t_vec_get(&v, 0U, &x), 6U);
    status_is("l_se", t_vec_set(&v, 0U, &x), 6U);
    status_is("l_pr", t_vec_pin_read(&v, 0U, &rp), 6U);
    u32_is("l_rp", (rp == NULL) ? 1U : 0U, 1U);
    u32_is("l_len", t_vec_len(&v), 1U);
    u32_is("l_ep", bumps(&sp, e0), 0U);
    u32_is("l_pins", table[0].pins, (t_u32)T_PAGE_PIN_MAX);
    table[0].pins = 0U;
    status_is("l_po2", t_vec_pop(&v, &x), 0U);
    u32_is("l_x", x, 8U);
}

/* At the largest epoch, push, pop and clear refuse and change nothing. */
static void test_epoch_limit(void)
{
    t_vec_t v;
    t_page_space_t sp;
    t_page_entry_t table[T_VEC_PAGES];
    t_vec_iter_t it;
    t_page_count_t e0;
    t_u32 x = 6U;

    status_is("e_ok", start(&v, &sp, table), 0U);
    status_is("e_pu", t_vec_push(&v, &x), 0U);
    sp.epoch.hi = (t_u32)0xFFFFFFFFUL;
    sp.epoch.lo = (t_u32)0xFFFFFFFFUL;
    e0 = t_page_epoch(&sp);
    status_is("e_it", t_vec_iter_begin(&v, &it), 0U);
    status_is("e_pu2", t_vec_push(&v, &x), 7U);
    status_is("e_po", t_vec_pop(&v, &x), 7U);
    status_is("e_cl", t_vec_clear(&v), 7U);
    u32_is("e_len", t_vec_len(&v), 1U);
    x = 12U;
    status_is("e_set", t_vec_set(&v, 0U, &x), 0U);
    x = 0U;
    status_is("e_nx", t_vec_iter_next(&v, &it, &x), 0U);
    u32_is("e_x", x, 12U);
    u32_is("e_ep", bumps(&sp, e0), 0U);
}

/*
 * A space whose epoch and access counter pass 2^32 goes on: push, pop and
 * clear work on both sides, and an iterator from before the border is
 * refused after it, also one whose low word is the same again.
 */
static void test_epoch_carry(void)
{
    t_vec_t v;
    t_page_space_t sp;
    t_page_entry_t table[T_VEC_PAGES];
    t_vec_iter_t old;
    t_vec_iter_t it;
    t_u32 x = 6U;

    status_is("y_ok", start(&v, &sp, table), 0U);
    sp.epoch.lo = (t_u32)0xFFFFFFFEUL;
    sp.tick.lo = (t_u32)0xFFFFFFFEUL;
    status_is("y_p1", t_vec_push(&v, &x), 0U);
    status_is("y_ob", t_vec_iter_begin(&v, &old), 0U);
    u32_is("y_olo", old.epoch.lo, (t_u32)0xFFFFFFFFUL);
    x = 9U;
    status_is("y_p2", t_vec_push(&v, &x), 0U);
    status_is("y_on", t_vec_iter_next(&v, &old, &x), 5U);
    status_is("y_ib", t_vec_iter_begin(&v, &it), 0U);
    u32_is("y_hi", it.epoch.hi, 1U);
    u32_is("y_lo", it.epoch.lo, 0U);
    status_is("y_n1", t_vec_iter_next(&v, &it, &x), 0U);
    u32_is("y_x1", x, 6U);
    status_is("y_po", t_vec_pop(&v, &x), 0U);
    u32_is("y_x2", x, 9U);
    status_is("y_cl", t_vec_clear(&v), 0U);
    old.epoch.lo = sp.epoch.lo;
    status_is("y_ol", t_vec_iter_next(&v, &old, &x), 5U);
    u32_is("y_len", t_vec_len(&v), 0U);
    u32_is("y_tk", sp.tick.hi, 1U);
}

/* The space decides the capacity; a frame past the vector's is PAGE_FAULT. */
static void test_space_shapes(void)
{
    t_vec_t v;
    t_page_space_t sp;
    t_page_entry_t table[T_VEC_PAGES + 1];
    t_u32 i;
    t_u32 x = 2U;
    t_u32 ok = 0U;
    t_u32 frame = 9U;

    page_is("s_sp1", t_page_space_init(&sp, 1U, table, 1U, &T_PAGE_OPS_NONE), 0U);
    status_is("s_in1", t_vec_init(&v, &sp), 0U);
    u32_is("s_cap1", t_vec_cap(&v), (t_u32)T_VEC_PER_PAGE);
    for (i = 0U; i < ((t_u32)T_VEC_PER_PAGE + 1U); ++i) {
        ok += (t_vec_push(&v, &x) == T_VEC_OK) ? 1U : 0U;
    }
    u32_is("s_ok1", ok, (t_u32)T_VEC_PER_PAGE);
    status_is("s_full", t_vec_push(&v, &x), 1U);
    status_is("s_rs", t_vec_reserve(&v, 1U), 1U);
    page_is("s_sp3", t_page_space_init(&sp, 3U, table, 3U, &T_PAGE_OPS_NONE), 0U);
    page_is("s_pin", t_page_pin(&sp, 2U, T_FALSE, &frame), 0U);
    u32_is("s_f0", frame, 0U);
    status_is("s_in3", t_vec_init(&v, &sp), 0U);
    u32_is("s_cap3", t_vec_cap(&v), slots());
    ok = 0U;
    for (i = 0U; i < (t_u32)T_VEC_PER_PAGE; ++i) {
        ok += (t_vec_push(&v, &x) == T_VEC_OK) ? 1U : 0U;
    }
    u32_is("s_ok3", ok, (t_u32)T_VEC_PER_PAGE);
    u32_is("s_fp0", table[0].frame, 1U);
    status_is("s_pf", t_vec_push(&v, &x), 6U);
    u32_is("s_pins", table[1].pins, 0U);
    u32_is("s_len", t_vec_len(&v), (t_u32)T_VEC_PER_PAGE);
}

/*
 * Worklist: a preorder walk of a 9-node tree with no recursion. Node n has
 * children first[n] .. first[n] + count[n] - 1; a frame packs the node
 * (bits 8..15) and the next child to visit (bits 0..7).
 */
static void test_worklist(void)
{
    static const t_u32 first[9] = { 1U, 4U, 6U, 0U, 0U, 0U, 7U, 0U, 0U };
    static const t_u32 count[9] = { 3U, 2U, 1U, 0U, 0U, 0U, 2U, 0U, 0U };
    static const t_u32 want[9] = { 0U, 1U, 4U, 5U, 2U, 6U, 7U, 8U, 3U };
    t_vec_t wl;
    t_page_space_t sp;
    t_page_entry_t table[T_VEC_PAGES];
    t_vec_status_t st;
    t_u32 f = 0U;
    t_u32 seen = 0U;
    t_u32 good = 0U;
    t_u32 steps = 0U;

    status_is("w_ok", start(&wl, &sp, table), 0U);
    st = t_vec_push(&wl, &f);
    while ((st == T_VEC_OK) && (t_vec_len(&wl) > 0U) && (steps < 64U)) {
        t_u32 node;
        t_u32 next;

        steps = steps + 1U;
        st = t_vec_pop(&wl, &f);
        node = (f >> 8U) & 0xFFU;
        next = f & 0xFFU;
        if ((st == T_VEC_OK) && (next == 0U) && (seen < 9U)) {
            good += (want[seen] == node) ? 1U : 0U;
            seen = seen + 1U;
        }
        if ((st == T_VEC_OK) && (node < 9U) && (next < count[node])) {
            t_u32 child = (first[node] + next) << 8U;

            f = (node << 8U) | (next + 1U);
            st = t_vec_push(&wl, &f);
            if (st == T_VEC_OK) {
                st = t_vec_push(&wl, &child);
            }
        }
    }
    status_is("w_st", st, 0U);
    u32_is("w_seen", seen, 9U);
    u32_is("w_order", good, 9U);
    u32_is("w_len", t_vec_len(&wl), 0U);
    u32_is("w_pins", pins(table), 0U);
}

/* The shared calls give a NULL container the plain calls' answers. */
static void test_shared_null(void)
{
    t_page_space_t sp;
    t_page_entry_t table[T_VEC_PAGES];
    t_vec_t plain;
    t_vec_iter_t it;
    t_u32 x = 7U;

    status_is("n_ok", start(&plain, &sp, table), 0U);
    status_is("n_it", t_vec_iter_begin(&plain, &it), 0U);
    status_is("n_in", t_vec_shared_init(NULL, &sp), 8U);
    status_is("n_pu", t_vec_shared_push(NULL, &x), 8U);
    status_is("n_po", t_vec_shared_pop(NULL, &x), 8U);
    status_is("n_ge", t_vec_shared_get(NULL, 0U, &x), 8U);
    status_is("n_se", t_vec_shared_set(NULL, 0U, &x), 8U);
    status_is("n_cl", t_vec_shared_clear(NULL), 8U);
    status_is("n_re", t_vec_shared_reserve(NULL, 1U), 8U);
    status_is("n_ib", t_vec_shared_iter_begin(NULL, &it), 8U);
    status_is("n_ix", t_vec_shared_iter_next(NULL, &it, &x), 8U);
    u32_is("n_le", t_vec_shared_len(NULL), 0U);
    u32_is("n_ca", t_vec_shared_cap(NULL), 0U);
    u32_is("n_en", (t_vec_shared_enter(NULL) == NULL) ? 1U : 0U, 1U);
    u32_is("n_lv", (t_u32)t_vec_shared_leave(NULL), 1U);
    u32_is("n_x", x, 7U);
}

int main(void)
{
    test_bad_args();
    test_corrupt();
    test_fill();
    test_get_set();
    test_pins();
    test_clear_reserve();
    test_iter();
    test_pin_limit();
    test_epoch_limit();
    test_epoch_carry();
    test_space_shapes();
    test_worklist();
    test_shared_null();
    return 0;
}
