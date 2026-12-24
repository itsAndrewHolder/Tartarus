/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_page.h"

/*
 * Unit tests for the resident page space (CP 7.4): argument checks, frames
 * handed out in pin order, hits and misses, DIRTY on write pins, the
 * reference bit and access stamps, pin limits, a table corrupted behind the
 * space's back, the epoch and its limit, saturating counters, both 64-bit
 * counters across 2^32, and the pure eviction rule on hand-built tables, with
 * real evictions across that border. Tables are static locals of at most
 * 8 entries, so the file fits the DOS 16-bit budget, and every checked
 * value is also traced so L4-diff-exec compares the lanes.
 */

/* Trace a status code and require it to equal want. */
static void status_is(const char *tag, t_page_status_t got, t_u32 want)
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

/* The count hi * 2^32 + lo. */
static t_page_count_t count_of(t_u32 hi, t_u32 lo)
{
    t_page_count_t c;

    c.hi = hi;
    c.lo = lo;
    return c;
}

/* Trace both words of a count and require them to equal hi and lo. */
static void count_is(const char *tag, t_page_count_t got, t_u32 hi, t_u32 lo)
{
    t_emit_u32(tag, got.hi);
    t_emit_u32(tag, got.lo);
    t_assert(((got.hi == hi) && (got.lo == lo)) ? T_TRUE : T_FALSE);
}

/* The state bits of an entry. */
static t_u32 state_of(const t_page_entry_t *e)
{
    return t_bits_get_u32(e->flags, (t_u32)T_PAGE_STATE_LSB, (t_u32)T_PAGE_STATE_WIDTH);
}

/* The reference bit of an entry. */
static t_u32 ref_of(const t_page_entry_t *e)
{
    return t_bits_get_u32(e->flags, (t_u32)T_PAGE_REF_BIT, 1U);
}

/* Fill an entry for the victim tests: state, reference bit, pins, access. */
static void entry_set(t_page_entry_t *e, t_u32 state, t_u32 ref, t_u32 pins, t_u32 access)
{
    e->flags = t_bits_set_u32(state, (t_u32)T_PAGE_REF_BIT, 1U, ref);
    e->frame = 0U;
    e->pins = pins;
    e->access = count_of(0U, access);
}

/*
 * A foreign backend's load, never called. Its content differs from
 * T_PAGE_OPS_NONE, so no linker can merge the two tables.
 */
static t_page_status_t other_load(t_u32 page, t_u32 frame)
{
    (void)page;
    (void)frame;
    return T_PAGE_BACKEND_FAULT;
}

/* Init refuses bad arguments and NEEDS_BACKEND; a failed init changes nothing. */
static void test_init_args(void)
{
    static const t_page_ops_t other = { &other_load, NULL };
    static t_page_entry_t table[4];
    static t_page_space_t sp;

    status_is("i_nsp", t_page_space_init(NULL, 2U, table, 1U, &T_PAGE_OPS_NONE), 7U);
    status_is("i_ntb", t_page_space_init(&sp, 2U, NULL, 1U, &T_PAGE_OPS_NONE), 7U);
    status_is("i_nop", t_page_space_init(&sp, 2U, table, 1U, NULL), 7U);
    status_is("i_np0", t_page_space_init(&sp, 2U, table, 0U, &T_PAGE_OPS_NONE), 7U);
    status_is("i_nf0", t_page_space_init(&sp, 0U, table, 1U, &T_PAGE_OPS_NONE), 7U);
    status_is("i_oth", t_page_space_init(&sp, 3U, table, 3U, &other), 7U);
    status_is("i_nb", t_page_space_init(&sp, 3U, table, 4U, &T_PAGE_OPS_NONE), 6U);
    status_is("i_ok", t_page_space_init(&sp, 3U, table, 3U, &T_PAGE_OPS_NONE), 0U);
    status_is("i_bp", t_page_epoch_bump(&sp), 0U);
    status_is("i_fl", t_page_space_init(&sp, 2U, table, 3U, &T_PAGE_OPS_NONE), 6U);
    status_is("i_fl2", t_page_space_init(&sp, 2U, table, 1U, &other), 7U);
    u32_is("i_fnp", sp.n_pages, 3U);
    u32_is("i_fnf", sp.n_frames, 3U);
    count_is("i_fep", t_page_epoch(&sp), 0U, 1U);
    /* Exactly as many pages as frames is fine. */
    status_is("i_eq", t_page_space_init(&sp, 4U, table, 4U, &T_PAGE_OPS_NONE), 0U);
    status_is("i_less", t_page_space_init(&sp, 4U, table, 1U, &T_PAGE_OPS_NONE), 0U);
}

/* Init clears a table full of junk and zeroes the counters. */
static void test_init_clear(void)
{
    static t_page_entry_t table[3];
    t_page_space_t sp;
    t_page_stats_t st;
    t_u32 i;
    t_u32 sum = 0U;

    for (i = 0U; i < 3U; ++i) {
        table[i].flags = (t_u32)0xFFFFFFFFUL;
        table[i].frame = (t_u32)0xFFFFFFFFUL;
        table[i].pins = (t_u32)0xFFFFFFFFUL;
        table[i].access = count_of((t_u32)0xFFFFFFFFUL, (t_u32)0xFFFFFFFFUL);
    }
    status_is("c_ok", t_page_space_init(&sp, 3U, table, 3U, &T_PAGE_OPS_NONE), 0U);
    for (i = 0U; i < 3U; ++i) {
        t_assert((table[i].flags == 0U) ? T_TRUE : T_FALSE);
        t_assert((table[i].frame == 0U) ? T_TRUE : T_FALSE);
        t_assert((table[i].pins == 0U) ? T_TRUE : T_FALSE);
        t_assert(((table[i].access.hi == 0U) && (table[i].access.lo == 0U)) ? T_TRUE : T_FALSE);
        sum = sum + table[i].flags + table[i].frame + table[i].pins + table[i].access.lo;
    }
    u32_is("c_sum", sum, 0U);
    u32_is("c_used", sp.n_used, 0U);
    count_is("c_tick", sp.tick, 0U, 0U);
    count_is("c_ep", t_page_epoch(&sp), 0U, 0U);
    status_is("c_st", t_page_stats(&sp, &st), 0U);
    u32_is("c_h", st.hits, 0U);
    u32_is("c_m", st.misses, 0U);
    u32_is("c_e", st.evictions, 0U);
}

/* First pins hand out frames in pin order; a repeat pin is a hit. */
static void test_frames(void)
{
    static t_page_entry_t table[3];
    t_page_space_t sp;
    t_page_stats_t st;
    t_u32 frame = 99U;

    status_is("f_ok", t_page_space_init(&sp, 4U, table, 3U, &T_PAGE_OPS_NONE), 0U);
    status_is("f_p2a", t_page_pin(&sp, 2U, T_FALSE, &frame), 0U);
    u32_is("f_f2a", frame, 0U);
    status_is("f_p0a", t_page_pin(&sp, 0U, T_FALSE, &frame), 0U);
    u32_is("f_f0a", frame, 1U);
    status_is("f_p2h", t_page_pin(&sp, 2U, T_FALSE, &frame), 0U);
    u32_is("f_f2h", frame, 0U);
    status_is("f_p1a", t_page_pin(&sp, 1U, T_FALSE, &frame), 0U);
    u32_is("f_f1a", frame, 2U);
    u32_is("f_used", sp.n_used, 3U);
    status_is("f_st", t_page_stats(&sp, &st), 0U);
    u32_is("f_h", st.hits, 1U);
    u32_is("f_m", st.misses, 3U);
    u32_is("f_e", st.evictions, 0U);
    count_is("f_a2", table[2].access, 0U, 2U);
    count_is("f_a0", table[0].access, 0U, 1U);
    count_is("f_a1", table[1].access, 0U, 3U);
    u32_is("f_pin2", table[2].pins, 2U);
    count_is("f_tick", sp.tick, 0U, 4U);
    /* Unpinning keeps the frame: the next pin of page 2 is a hit on frame 0. */
    status_is("f_u2", t_page_unpin(&sp, 2U), 0U);
    status_is("f_u2b", t_page_unpin(&sp, 2U), 0U);
    status_is("f_p2c", t_page_pin(&sp, 2U, T_FALSE, &frame), 0U);
    u32_is("f_f2c", frame, 0U);
    u32_is("f_used2", sp.n_used, 3U);
}

/* Write pins make a page DIRTY, read pins keep its state, every pin sets the reference bit. */
static void test_write_state(void)
{
    static t_page_entry_t table[2];
    t_page_space_t sp;
    t_u32 frame = 99U;

    status_is("w_ok", t_page_space_init(&sp, 2U, table, 2U, &T_PAGE_OPS_NONE), 0U);
    u32_is("w_s0a", state_of(&table[0]), 0U);
    u32_is("w_r0a", ref_of(&table[0]), 0U);
    status_is("w_p0", t_page_pin(&sp, 0U, T_TRUE, &frame), 0U);
    u32_is("w_s0b", state_of(&table[0]), 2U);
    u32_is("w_r0b", ref_of(&table[0]), 1U);
    status_is("w_p0r", t_page_pin(&sp, 0U, T_FALSE, &frame), 0U);
    u32_is("w_s0c", state_of(&table[0]), 2U);
    status_is("w_p1", t_page_pin(&sp, 1U, T_FALSE, &frame), 0U);
    u32_is("w_s1a", state_of(&table[1]), 1U);
    u32_is("w_r1a", ref_of(&table[1]), 1U);
    u32_is("w_fl1", table[1].flags, 5U);
    status_is("w_p1w", t_page_pin(&sp, 1U, T_TRUE, &frame), 0U);
    u32_is("w_s1b", state_of(&table[1]), 2U);
    u32_is("w_fl1b", table[1].flags, 6U);
}

/* BAD_PAGE, NOT_PINNED and a NULL frame; no failure writes *frame. */
static void test_bad_args(void)
{
    static t_page_entry_t table[2];
    t_page_space_t sp;
    t_u32 frame = 99U;

    status_is("b_ok", t_page_space_init(&sp, 3U, table, 2U, &T_PAGE_OPS_NONE), 0U);
    status_is("b_pn", t_page_pin(&sp, 2U, T_FALSE, &frame), 1U);
    status_is("b_pmax", t_page_pin(&sp, (t_u32)0xFFFFFFFFUL, T_TRUE, &frame), 1U);
    status_is("b_un", t_page_unpin(&sp, 2U), 1U);
    status_is("b_umax", t_page_unpin(&sp, (t_u32)0xFFFFFFFFUL), 1U);
    status_is("b_np", t_page_unpin(&sp, 0U), 3U);
    status_is("b_null", t_page_pin(&sp, 0U, T_FALSE, NULL), 7U);
    u32_is("b_fr", frame, 99U);
    u32_is("b_used", sp.n_used, 0U);
    count_is("b_tick", sp.tick, 0U, 0U);
    status_is("b_p0", t_page_pin(&sp, 0U, T_FALSE, &frame), 0U);
    status_is("b_u0", t_page_unpin(&sp, 0U), 0U);
    status_is("b_u0b", t_page_unpin(&sp, 0U), 3U);
    u32_is("b_pins", table[0].pins, 0U);
}

/* A page at T_PAGE_PIN_MAX pins refuses one more and changes nothing. */
static void test_pin_limit(void)
{
    static t_page_entry_t table[2];
    t_page_space_t sp;
    t_page_stats_t st;
    t_u32 frame = 99U;

    status_is("l_ok", t_page_space_init(&sp, 2U, table, 2U, &T_PAGE_OPS_NONE), 0U);
    status_is("l_p1", t_page_pin(&sp, 1U, T_FALSE, &frame), 0U);
    table[1].pins = (t_u32)T_PAGE_PIN_MAX;
    frame = 99U;
    status_is("l_lim", t_page_pin(&sp, 1U, T_TRUE, &frame), 2U);
    u32_is("l_fr", frame, 99U);
    u32_is("l_pins", table[1].pins, (t_u32)T_PAGE_PIN_MAX);
    u32_is("l_st1", state_of(&table[1]), 1U);
    count_is("l_tick", sp.tick, 0U, 1U);
    status_is("l_st", t_page_stats(&sp, &st), 0U);
    u32_is("l_h", st.hits, 0U);
    u32_is("l_m", st.misses, 1U);
    status_is("l_un", t_page_unpin(&sp, 1U), 0U);
    status_is("l_p1b", t_page_pin(&sp, 1U, T_FALSE, &frame), 0U);
    u32_is("l_pins2", table[1].pins, (t_u32)T_PAGE_PIN_MAX);
    u32_is("l_fr2", frame, 0U);
}

/* A miss with every frame taken (table written behind the space's back) is ERR_ARG. */
static void test_corrupt(void)
{
    static t_page_entry_t table[2];
    t_page_space_t sp;
    t_u32 frame = 99U;

    status_is("x_ok", t_page_space_init(&sp, 2U, table, 2U, &T_PAGE_OPS_NONE), 0U);
    status_is("x_p0", t_page_pin(&sp, 0U, T_FALSE, &frame), 0U);
    status_is("x_p1", t_page_pin(&sp, 1U, T_FALSE, &frame), 0U);
    table[1].flags = 3U;
    frame = 99U;
    status_is("x_bad", t_page_pin(&sp, 1U, T_FALSE, &frame), 7U);
    u32_is("x_fr", frame, 99U);
    u32_is("x_used", sp.n_used, 2U);
    u32_is("x_pins", table[1].pins, 1U);
    /* A space whose counts are inconsistent is refused everywhere. */
    sp.n_used = 3U;
    status_is("x_inv", t_page_pin(&sp, 0U, T_FALSE, &frame), 7U);
    sp.n_used = 2U;
    sp.n_frames = 1U;
    status_is("x_inv2", t_page_unpin(&sp, 0U), 7U);
}

/* Every call on a space that was never initialised is refused. */
static void test_uninit(void)
{
    static t_page_space_t sp;
    t_page_stats_t st;
    t_u32 frame = 99U;

    status_is("z_pin", t_page_pin(&sp, 0U, T_FALSE, &frame), 7U);
    status_is("z_un", t_page_unpin(&sp, 0U), 7U);
    status_is("z_bump", t_page_epoch_bump(&sp), 7U);
    status_is("z_chk", t_page_check_epoch(&sp, count_of(0U, 0U)), 7U);
    status_is("z_st", t_page_stats(&sp, &st), 7U);
    count_is("z_ep", t_page_epoch(&sp), 0U, 0U);
    u32_is("z_fr", frame, 99U);
    status_is("z_nbump", t_page_epoch_bump(NULL), 7U);
    status_is("z_nchk", t_page_check_epoch(NULL, count_of(0U, 0U)), 7U);
    count_is("z_nep", t_page_epoch(NULL), 0U, 0U);
}

/* The epoch invalidates older values on every bump and refuses at its last value. */
static void test_epoch(void)
{
    static t_page_entry_t table[1];
    const t_u32 top = (t_u32)0xFFFFFFFFUL;
    t_page_space_t sp;

    status_is("e_ok", t_page_space_init(&sp, 1U, table, 1U, &T_PAGE_OPS_NONE), 0U);
    count_is("e_0", t_page_epoch(&sp), 0U, 0U);
    status_is("e_c0", t_page_check_epoch(&sp, count_of(0U, 0U)), 0U);
    status_is("e_b1", t_page_epoch_bump(&sp), 0U);
    count_is("e_1", t_page_epoch(&sp), 0U, 1U);
    status_is("e_c0b", t_page_check_epoch(&sp, count_of(0U, 0U)), 4U);
    status_is("e_c1", t_page_check_epoch(&sp, count_of(0U, 1U)), 0U);
    status_is("e_c2", t_page_check_epoch(&sp, count_of(0U, 2U)), 4U);
    sp.epoch = count_of(top, top - 1U);
    status_is("e_bm", t_page_epoch_bump(&sp), 0U);
    count_is("e_max", t_page_epoch(&sp), top, top);
    status_is("e_lim", t_page_epoch_bump(&sp), 8U);
    count_is("e_max2", t_page_epoch(&sp), top, top);
    status_is("e_cm", t_page_check_epoch(&sp, count_of(top, top)), 0U);
}

/*
 * The epoch goes on past 2^32: the low word starts again at 0 and the high
 * word counts. A value taken before the border is refused after it, also one
 * whose low word is the same again.
 */
static void test_epoch_carry(void)
{
    static t_page_entry_t table[1];
    const t_u32 top = (t_u32)0xFFFFFFFFUL;
    t_page_space_t sp;
    t_page_count_t old;

    status_is("b_ok", t_page_space_init(&sp, 1U, table, 1U, &T_PAGE_OPS_NONE), 0U);
    sp.epoch = count_of(0U, top - 1U);
    status_is("b_1", t_page_epoch_bump(&sp), 0U);
    old = t_page_epoch(&sp);
    count_is("b_old", old, 0U, top);
    status_is("b_same", t_page_check_epoch(&sp, old), 0U);
    status_is("b_2", t_page_epoch_bump(&sp), 0U);
    count_is("b_new", t_page_epoch(&sp), 1U, 0U);
    status_is("b_refused", t_page_check_epoch(&sp, old), 4U);
    status_is("b_low", t_page_check_epoch(&sp, count_of(0U, 0U)), 4U);
    status_is("b_now", t_page_check_epoch(&sp, count_of(1U, 0U)), 0U);
    status_is("b_3", t_page_epoch_bump(&sp), 0U);
    count_is("b_next", t_page_epoch(&sp), 1U, 1U);
    /* Every later border carries as the first one does. */
    sp.epoch = count_of(top - 1U, top);
    status_is("b_4", t_page_epoch_bump(&sp), 0U);
    count_is("b_last", t_page_epoch(&sp), top, 0U);
}

/* The access counter stops at its last value, the statistics at 0xFFFFFFFF. */
static void test_saturate(void)
{
    static t_page_entry_t table[2];
    const t_u32 top = (t_u32)0xFFFFFFFFUL;
    t_page_space_t sp;
    t_page_stats_t st;
    t_u32 frame = 99U;

    status_is("s_ok", t_page_space_init(&sp, 2U, table, 2U, &T_PAGE_OPS_NONE), 0U);
    status_is("s_p0", t_page_pin(&sp, 0U, T_FALSE, &frame), 0U);
    sp.tick = count_of(top, top);
    sp.stats.hits = top;
    sp.stats.misses = top;
    status_is("s_p0b", t_page_pin(&sp, 0U, T_FALSE, &frame), 0U);
    status_is("s_p1", t_page_pin(&sp, 1U, T_FALSE, &frame), 0U);
    count_is("s_a0", table[0].access, top, top);
    count_is("s_a1", table[1].access, top, top);
    count_is("s_tick", sp.tick, top, top);
    /* One step before the last value there is still one to take. */
    sp.tick = count_of(top, top - 1U);
    status_is("s_p0c", t_page_pin(&sp, 0U, T_FALSE, &frame), 0U);
    count_is("s_a0c", table[0].access, top, top - 1U);
    count_is("s_tickc", sp.tick, top, top);
    status_is("s_st", t_page_stats(&sp, &st), 0U);
    u32_is("s_h", st.hits, top);
    u32_is("s_m", st.misses, top);
    status_is("s_null", t_page_stats(&sp, NULL), 7U);
}

/* Bad arguments and tables with no candidate. */
static void test_victim_args(void)
{
    static t_page_entry_t t[4];
    t_u32 v = 99U;
    t_u32 i;

    for (i = 0U; i < 4U; ++i) {
        entry_set(&t[i], 0U, 0U, 0U, 0U);
    }
    status_is("v_nt", t_page_pick_victim(NULL, 4U, &v), 7U);
    status_is("v_nv", t_page_pick_victim(t, 4U, NULL), 7U);
    status_is("v_n0", t_page_pick_victim(t, 0U, &v), 7U);
    status_is("v_abs", t_page_pick_victim(t, 4U, &v), 2U);
    u32_is("v_v0", v, 99U);
    for (i = 0U; i < 4U; ++i) {
        entry_set(&t[i], 1U + (i % 2U), i % 2U, 1U + i, i);
    }
    status_is("v_pin", t_page_pick_victim(t, 4U, &v), 2U);
    u32_is("v_v1", v, 99U);
    /* State 3 (corrupt) is never a candidate, even unpinned and oldest. */
    entry_set(&t[0], 3U, 0U, 0U, 0U);
    status_is("v_s3", t_page_pick_victim(t, 4U, &v), 2U);
    u32_is("v_v2", v, 99U);
    entry_set(&t[1], 1U, 1U, 0U, 5U);
    status_is("v_s3b", t_page_pick_victim(t, 4U, &v), 0U);
    u32_is("v_v3", v, 1U);
}

/* The eviction order: reference bit, then access stamp, then lowest index. */
static void test_victim_order(void)
{
    static t_page_entry_t t[8];
    static t_page_entry_t copy[8];
    t_u32 v = 99U;
    t_u32 v2 = 98U;
    t_u32 i;
    t_u32 same = 0U;

    /* Page 1 referenced at stamp 1; page 5 unreferenced at stamp 9: 5 wins. */
    for (i = 0U; i < 8U; ++i) {
        entry_set(&t[i], 0U, 0U, 0U, 0U);
    }
    entry_set(&t[1], 1U, 1U, 0U, 1U);
    entry_set(&t[5], 1U, 0U, 0U, 9U);
    status_is("o_ref", t_page_pick_victim(t, 8U, &v), 0U);
    u32_is("o_vref", v, 5U);
    /* Both referenced: the older stamp (page 1) wins. */
    entry_set(&t[5], 2U, 1U, 0U, 9U);
    status_is("o_old", t_page_pick_victim(t, 8U, &v), 0U);
    u32_is("o_vold", v, 1U);
    /* The older stamp wins from a higher index too (page 7, stamp 0). */
    entry_set(&t[7], 1U, 1U, 0U, 0U);
    status_is("o_old7", t_page_pick_victim(t, 8U, &v), 0U);
    u32_is("o_vold7", v, 7U);
    entry_set(&t[7], 0U, 0U, 0U, 0U);
    /* Equal keys: the lowest index wins (DIRTY page 3 against RESIDENT 6). */
    entry_set(&t[1], 0U, 0U, 0U, 0U);
    entry_set(&t[3], 2U, 0U, 0U, 4U);
    entry_set(&t[6], 1U, 0U, 0U, 4U);
    status_is("o_tie", t_page_pick_victim(t, 8U, &v), 0U);
    u32_is("o_vtie", v, 3U);
    /* A pinned page is skipped even when it is first in order. */
    entry_set(&t[2], 1U, 0U, 1U, 0U);
    status_is("o_pin", t_page_pick_victim(t, 8U, &v), 0U);
    u32_is("o_vpin", v, 3U);
    /* n_pages below the table size ignores the later entries. */
    status_is("o_n4", t_page_pick_victim(t, 4U, &v), 0U);
    u32_is("o_v4", v, 3U);
    v = 99U;
    status_is("o_n3", t_page_pick_victim(t, 3U, &v), 2U);
    u32_is("o_v3", v, 99U);
    /* Pure: the table is unchanged and a second call agrees. */
    for (i = 0U; i < 8U; ++i) {
        copy[i] = t[i];
    }
    status_is("o_a", t_page_pick_victim(t, 8U, &v), 0U);
    status_is("o_b", t_page_pick_victim(t, 8U, &v2), 0U);
    u32_is("o_same", (v == v2) ? 1U : 0U, 1U);
    for (i = 0U; i < 8U; ++i) {
        if ((t[i].flags == copy[i].flags) && (t[i].frame == copy[i].frame)
            && (t[i].pins == copy[i].pins) && (t[i].access.hi == copy[i].access.hi)
            && (t[i].access.lo == copy[i].access.lo)) {
            same = same + 1U;
        }
    }
    u32_is("o_tbl", same, 8U);
}

/* Stamps are compared as whole 64-bit counts, in both directions. */
static void test_victim_wide(void)
{
    static t_page_entry_t t[2];
    const t_u32 top = (t_u32)0xFFFFFFFFUL;
    t_u32 v = 99U;

    entry_set(&t[0], 1U, 1U, 0U, 0U);
    entry_set(&t[1], 1U, 1U, 0U, 0U);
    /* 2^32 is younger than 2^32 - 1, though its low word is smaller. */
    t[0].access = count_of(1U, 0U);
    t[1].access = count_of(0U, top);
    status_is("w_a", t_page_pick_victim(t, 2U, &v), 0U);
    u32_is("w_va", v, 1U);
    t[0].access = count_of(0U, top);
    t[1].access = count_of(1U, 0U);
    status_is("w_b", t_page_pick_victim(t, 2U, &v), 0U);
    u32_is("w_vb", v, 0U);
    /* Equal low words: the high word decides. */
    t[0].access = count_of(2U, 7U);
    t[1].access = count_of(1U, 7U);
    status_is("w_c", t_page_pick_victim(t, 2U, &v), 0U);
    u32_is("w_vc", v, 1U);
    /* Equal high words: the low word decides. */
    t[1].access = count_of(2U, 8U);
    status_is("w_d", t_page_pick_victim(t, 2U, &v), 0U);
    u32_is("w_vd", v, 0U);
    /* The reference bit still comes before any stamp. */
    entry_set(&t[0], 1U, 1U, 0U, 0U);
    entry_set(&t[1], 1U, 0U, 0U, 0U);
    t[1].access = count_of(top, top);
    status_is("w_e", t_page_pick_victim(t, 2U, &v), 0U);
    u32_is("w_ve", v, 1U);
    /* The same stamp twice: the lowest index. */
    entry_set(&t[0], 1U, 0U, 0U, 0U);
    t[0].access = t[1].access;
    status_is("w_f", t_page_pick_victim(t, 2U, &v), 0U);
    u32_is("w_vf", v, 0U);
}

/* A space's own table, after real pins, gives the victim the rule predicts. */
static void test_victim_space(void)
{
    static t_page_entry_t table[4];
    t_page_space_t sp;
    t_u32 frame = 99U;
    t_u32 v = 99U;

    status_is("p_ok", t_page_space_init(&sp, 4U, table, 4U, &T_PAGE_OPS_NONE), 0U);
    status_is("p_none", t_page_pick_victim(table, 4U, &v), 2U);
    status_is("p_p0", t_page_pin(&sp, 0U, T_FALSE, &frame), 0U);
    status_is("p_p2", t_page_pin(&sp, 2U, T_TRUE, &frame), 0U);
    status_is("p_p3", t_page_pin(&sp, 3U, T_FALSE, &frame), 0U);
    status_is("p_all", t_page_pick_victim(table, 4U, &v), 2U);
    status_is("p_u2", t_page_unpin(&sp, 2U), 0U);
    status_is("p_u3", t_page_unpin(&sp, 3U), 0U);
    status_is("p_v", t_page_pick_victim(table, 4U, &v), 0U);
    u32_is("p_vv", v, 2U);
    status_is("p_u0", t_page_unpin(&sp, 0U), 0U);
    status_is("p_v2", t_page_pick_victim(table, 4U, &v), 0U);
    u32_is("p_vv2", v, 0U);
}

static t_page_status_t page_ok(t_u32 page, t_u32 frame)
{
    (void)page;
    (void)frame;
    return T_PAGE_OK;
}

static void test_backend(void)
{
    static const t_page_ops_t ok = { &page_ok, &page_ok };
    static const t_page_ops_t bad_write = { &page_ok, &other_load };
    static const t_page_ops_t bad_read = { &other_load, &page_ok };
    static t_page_entry_t table[2];
    static t_page_space_t sp;
    static t_u32 data[2] = { 42U, 43U };
    t_u32 f = 9U;

    status_is("secret", t_page_secret_init(&sp, 1U, table, &ok, data, 2U), 10U);
    status_is("sec", t_page_secret_init(&sp, 1U, table, &T_PAGE_OPS_NONE, data, 2U), 0U);
    u32_is("count", t_page_pages(&sp), 1U);
    status_is("hold", t_page_pin(&sp, 0U, T_FALSE, &f), 0U);
    status_is("pinned", t_page_release(&sp), 11U);
    u32_is("kept", data[0], 42U);
    status_is("unhold", t_page_unpin(&sp, 0U), 0U);
    f = 9U;
    status_is("release", t_page_release(&sp), 0U);
    u32_is("wipe0", data[0], 0U);
    u32_is("wipe1", data[1], 0U);
    status_is("load", t_page_space_init(&sp, 1U, table, 2U, &bad_read), 0U);
    status_is("read", t_page_pin(&sp, 0U, T_TRUE, &f), 5U);
    u32_is("unmoved", f, 9U);
    status_is("store", t_page_space_init(&sp, 1U, table, 2U, &bad_write), 0U);
    status_is("write", t_page_pin(&sp, 0U, T_TRUE, &f), 0U);
    status_is("held", t_page_pin(&sp, 1U, T_TRUE, &f), 11U);
    status_is("drop", t_page_unpin(&sp, 0U), 0U);
    status_is("fault", t_page_pin(&sp, 1U, T_TRUE, &f), 5U);
    u32_is("dirty", state_of(&table[0]), 2U);
    u32_is("miss", sp.stats.misses, 1U);
    status_is("ok", t_page_space_init(&sp, 1U, table, 2U, &ok), 0U);
    status_is("pin", t_page_pin(&sp, 0U, T_TRUE, &f), 0U);
    status_is("drop2", t_page_unpin(&sp, 0U), 0U);
    status_is("replace", t_page_pin(&sp, 1U, T_TRUE, &f), 0U);
    u32_is("evict", sp.stats.evictions, 1U);
    u32_is("absent", state_of(&table[0]), 0U);
}

/* Pin and unpin page once; the pin must succeed. */
static void touch(t_page_space_t *sp, t_u32 page)
{
    t_u32 f = 9U;

    status_is("k_pin", t_page_pin(sp, page, T_FALSE, &f), 0U);
    status_is("k_un", t_page_unpin(sp, page), 0U);
}

/*
 * Real evictions while the access counter passes 2^32: three pages share two
 * frames and are touched in turn, so each miss must evict the page touched
 * longest ago. The stamps alone decide every second eviction (the reference
 * bits are equal), once between 2^32 - 1 and 2^32.
 */
static void test_evict_carry(void)
{
    static const t_page_ops_t ok = { &page_ok, &page_ok };
    static t_page_entry_t table[3];
    t_page_space_t sp;
    t_u32 i;

    status_is("k_ok", t_page_space_init(&sp, 2U, table, 3U, &ok), 0U);
    sp.tick = count_of(0U, (t_u32)0xFFFFFFFBUL);
    touch(&sp, 0U);
    touch(&sp, 1U);
    for (i = 2U; i < 14U; ++i) {
        touch(&sp, i % 3U);
        u32_is("k_gone", state_of(&table[(i + 1U) % 3U]), 0U);
        u32_is("k_kept", state_of(&table[(i + 2U) % 3U]), 1U);
    }
    count_is("k_tick", sp.tick, 1U, 9U);
    count_is("k_last", table[1].access, 1U, 8U);
    u32_is("k_ev", sp.stats.evictions, 12U);
}

int main(void)
{
    test_init_args();
    test_backend();
    t_assert((t_page_lane()->frames > 0U) ? T_TRUE : T_FALSE);
    test_init_clear();
    test_frames();
    test_write_state();
    test_bad_args();
    test_pin_limit();
    test_corrupt();
    test_uninit();
    test_epoch();
    test_epoch_carry();
    test_saturate();
    test_victim_args();
    test_victim_order();
    test_victim_wide();
    test_evict_carry();
    test_victim_space();
    return 0;
}
