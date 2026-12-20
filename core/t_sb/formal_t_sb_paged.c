/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_sb.h"

/*
 * CBMC proof of the string builder in paged mode (CP 7.11), over a space
 * of 1 or 2 pages (symbolic; cap 16 or 32) of the reference instance's
 * T_SB_PER_PAGE chars, one frame per page; the page table is the
 * harness's own object, as for any caller. OPS appends, each a symbolic
 * choice of append_bytes of up to SRC chars, append_bytes from NULL and
 * append_char, with fresh symbolic chars per call, reach the capacity of
 * one page and the boundary between two. After every call: the returned
 * status is the model's (first failure, sticky), len <= cap, every page's
 * frame holds the model's chars (page p in frame p, the order pages are
 * first touched) and no page is left pinned. Then copy_out of a symbolic
 * range is RANGE exactly when the range is not inside the content and
 * otherwise equals the model, and view refuses a paged builder. PAGE_FAULT
 * (a space that hands the builder a frame it does not own) and longer
 * appends are covered by the unit tests, TestFmtPagedEqualsFixed and the
 * fuzz model.
 */

/* Appends, and source chars per append. */
enum { OPS = 2, SRC = 9 };

/* The capacity of the reference instance. */
enum { CAPACITY = T_SB_PAGES * T_SB_PER_PAGE };

static t_sb_t sb;
static t_page_space_t space;
static t_page_entry_t table[T_SB_PAGES];

/* The model: content, length and recorded status. */
static char m_buf[CAPACITY];
static t_u32 m_len;
static t_u32 m_cap;
static t_sb_status_t m_st;

/* The model's effect of appending src[0 .. n-1]. */
static void model_put(const char *src, t_u32 n)
{
    t_u32 k;

    if (m_st == T_SB_OK) {
        if (n > (m_cap - m_len)) {
            m_st = T_SB_OVERFLOW;
        } else {
            for (k = 0U; k < n; ++k) {
                m_buf[m_len + k] = src[k];
            }
            m_len = m_len + n;
        }
    }
}

/*
 * The builder equals the model and holds no pin. Pages get frames in the
 * order they are first touched, which is page order here, so page p is in
 * frame p; the content is read from the frames directly (copy_out is
 * checked once, at the end).
 */
static void check_state(t_sb_status_t got)
{
    t_u32 p;
    t_u32 k;

    t_assert((got == m_st) ? T_TRUE : T_FALSE);
    t_assert((t_sb_status(&sb) == m_st) ? T_TRUE : T_FALSE);
    t_assert(((t_sb_len(&sb) == m_len) && (m_len <= m_cap)) ? T_TRUE : T_FALSE);
    for (p = 0U; p < (t_u32)T_SB_PAGES; ++p) {
        if (m_len > (p * (t_u32)T_SB_PER_PAGE)) {
            t_assert((table[p].frame == p) ? T_TRUE : T_FALSE);
        }
        /* Two halves of a page per pass keep the loop within the unwind bound. */
        for (k = 0U; k < ((t_u32)T_SB_PER_PAGE / 2U); ++k) {
            t_u32 i = (p * (t_u32)T_SB_PER_PAGE) + k;
            t_u32 j = i + ((t_u32)T_SB_PER_PAGE / 2U);

            if (i < m_len) {
                t_assert((sb.frames[p][k] == m_buf[i]) ? T_TRUE : T_FALSE);
            }
            if (j < m_len) {
                t_assert((sb.frames[p][k + ((t_u32)T_SB_PER_PAGE / 2U)] == m_buf[j]) ? T_TRUE
                                                                                   : T_FALSE);
            }
        }
        t_assert((table[p].pins == 0U) ? T_TRUE : T_FALSE);
    }
}

/* One symbolic append. */
static void one_op(void)
{
    char src[SRC];
    t_u32 n = t_nondet_u32();
    t_u32 kind = t_nondet_u32();
    t_u32 k;
    t_sb_status_t st;

    t_assume(((n <= (t_u32)SRC) && (kind < 3U)) ? T_TRUE : T_FALSE);
    for (k = 0U; k < (t_u32)SRC; ++k) {
        src[k] = (char)t_nondet_u8();
    }
    if (kind == 0U) {
        st = t_sb_append_bytes(&sb, src, n);
        model_put(src, n);
    } else if (kind == 1U) {
        st = t_sb_append_char(&sb, src[0]);
        model_put(src, 1U);
    } else {
        st = t_sb_append_bytes(&sb, NULL, n);
        if ((n > 0U) && (m_st == T_SB_OK)) {
            m_st = T_SB_ERR_ARG;
        }
    }
    check_state(st);
}

int main(void)
{
    static char out[SRC];
    t_u32 n = t_nondet_u32();
    t_u32 off = t_nondet_u32();
    t_u32 len = t_nondet_u32();
    t_u32 k;
    const char *ptr = NULL;
    t_u32 vlen = 0U;
    t_sb_status_t st;

    t_assume(((n >= 1U) && (n <= (t_u32)T_SB_PAGES)) ? T_TRUE : T_FALSE);
    m_cap = n * (t_u32)T_SB_PER_PAGE;
    t_assert((t_page_space_init(&space, n, table, n, &T_PAGE_OPS_NONE) == T_PAGE_OK) ? T_TRUE
                                                                                     : T_FALSE);
    t_assert((t_sb_init_paged(&sb, NULL) == T_SB_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_sb_init_paged(&sb, &space) == T_SB_OK) ? T_TRUE : T_FALSE);
    t_assert((t_sb_cap(&sb) == m_cap) ? T_TRUE : T_FALSE);
    m_len = 0U;
    m_st = T_SB_OK;
    for (k = 0U; k < (t_u32)OPS; ++k) {
        one_op();
    }
    t_assume((len <= (t_u32)SRC) ? T_TRUE : T_FALSE);
    st = t_sb_copy_out(&sb, off, out, len);
    if ((off > m_len) || (len > (m_len - off))) {
        t_assert((st == T_SB_RANGE) ? T_TRUE : T_FALSE);
    } else {
        t_assert((st == T_SB_OK) ? T_TRUE : T_FALSE);
        for (k = 0U; k < len; ++k) {
            t_assert((out[k] == m_buf[off + k]) ? T_TRUE : T_FALSE);
        }
    }
    t_assert((t_sb_view(&sb, &ptr, &vlen) == T_SB_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_sb_clear(&sb) == T_SB_OK) ? T_TRUE : T_FALSE);
    t_assert(((t_sb_len(&sb) == 0U) && (t_sb_status(&sb) == T_SB_OK)) ? T_TRUE : T_FALSE);
    return 0;
}
