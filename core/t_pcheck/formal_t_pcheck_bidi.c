/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "t_pcheck.h"

/*
 * CBMC proof of t_pcheck_find_bidi (CP 9.15) on every text of up to TEXT_BYTES
 * bytes and from every place where a search may begin. The text ends where its
 * object ends, so a read past len fails the proof. The answer is the first
 * refused place behind that one. This file reads UTF-8 by the number that the
 * bytes say, where the core has a table of the bytes that may follow. Longer
 * texts are left to the unit tests.
 */

/* Bytes of the longest text, and the answer for bytes that are no character. */
enum { TEXT_BYTES = 6, FOLLOWERS = 3 };
static const t_u32 no_char = 0xFFFFFFFFU;

typedef struct read_s {
    t_u32 point;
    t_u32 size;
} read_t;

/* The number of a character whose first `have` followers are at[1..have], when
 * each of the other ones says fill. */
static t_u32 number(const t_u8 *at, t_u32 have, t_u32 more, t_u32 fill)
{
    t_u32 point = (t_u32)at[0] & (0x3FU >> more);
    t_u32 k;

    for (k = 1U; k <= (t_u32)FOLLOWERS; ++k) {
        if (k <= more) {
            point = (point << 6U) | ((k <= have) ? ((t_u32)at[k] & 0x3FU) : fill);
        }
    }
    return point;
}

/* The character at at[0], of which left bytes are there. */
static read_t character(const t_u8 *at, t_u32 left)
{
    const t_u32 lead = (t_u32)at[0];
    const t_u32 more = (lead >= 0xF0U) ? 3U : ((lead >= 0xE0U) ? 2U : 1U);
    const t_u32 least = (more == 1U) ? 0x80U : ((more == 2U) ? 0x800U : 0x10000U);
    read_t r;
    t_bool good = ((lead >= 0xC0U) && (lead < 0xF8U)) ? T_TRUE : T_FALSE;
    t_u32 k;

    r.point = no_char;
    r.size = 1U;
    if (lead < 0x80U) {
        r.point = lead;
        return r;
    }
    /* Followers count while some character begins with the bytes so far. */
    for (k = 1U; k <= (t_u32)FOLLOWERS; ++k) {
        if ((good == T_TRUE) && (k <= more)) {
            good = T_FALSE;
            if ((k < left) && ((at[k] & 0xC0U) == 0x80U)) {
                const t_u32 low = number(at, k, more, 0U);
                const t_u32 high = number(at, k, more, 0x3FU);

                if ((high >= least) && (low <= 0x10FFFFU) &&
                    ((low < 0xD800U) || (high > 0xDFFFU))) {
                    good = T_TRUE;
                    r.size = k + 1U;
                }
            }
        }
    }
    if (good == T_TRUE) {
        r.point = number(at, more, more, 0U);
    }
    return r;
}

static t_bool within(t_u32 point, t_u32 first, t_u32 last)
{
    return ((point >= first) && (point <= last)) ? T_TRUE : T_FALSE;
}

/* What Unicode calls a control, a line separator, Bidi_Control or
 * Default_Ignorable_Code_Point, and the marks of an annotation. */
static t_bool refused(t_u32 p)
{
    t_bool yes = T_FALSE;

    if (p < 0x20U) {
        yes = ((p != 0x09U) && (p != 0x0AU)) ? T_TRUE : T_FALSE;
    } else if (p < 0x2000U) {
        yes = ((within(p, 0x7FU, 0x9FU) == T_TRUE) || (p == 0xADU) || (p == 0x34FU) ||
               (p == 0x61CU) || (within(p, 0x115FU, 0x1160U) == T_TRUE) ||
               (within(p, 0x17B4U, 0x17B5U) == T_TRUE) ||
               (within(p, 0x180BU, 0x180FU) == T_TRUE)) ? T_TRUE : T_FALSE;
    } else if (p < 0x10000U) {
        yes = ((within(p, 0x200BU, 0x200FU) == T_TRUE) ||
               (within(p, 0x2028U, 0x202EU) == T_TRUE) ||
               (within(p, 0x2060U, 0x206FU) == T_TRUE) || (p == 0x3164U) ||
               (within(p, 0xFE00U, 0xFE0FU) == T_TRUE) || (p == 0xFEFFU) ||
               (p == 0xFFA0U) || (within(p, 0xFFF0U, 0xFFFBU) == T_TRUE)) ? T_TRUE : T_FALSE;
    } else {
        yes = ((within(p, 0x1BCA0U, 0x1BCA3U) == T_TRUE) ||
               (within(p, 0x1D173U, 0x1D17AU) == T_TRUE) ||
               (within(p, 0xE0000U, 0xE0FFFU) == T_TRUE)) ? T_TRUE : T_FALSE;
    }
    return yes;
}

/* The answer for a character: where may stand what is refused elsewhere. */
static t_i32 answer(t_u32 point, t_u32 before, t_bool first, t_bool line_feed_next)
{
    t_i32 say = (t_i32)T_PCHECK_OK;

    if (point == no_char) {
        say = (t_i32)T_PCHECK_ERR_UTF8;
    } else if (point == 0U) {
        say = (t_i32)T_PCHECK_ERR_NUL;
    } else if (refused(point) == T_TRUE) {
        const t_bool allowed = (((point == 0x0DU) && (line_feed_next == T_TRUE)) ||
                                ((point == 0xFEFFU) && (first == T_TRUE)) ||
                                ((point == 0xFE0FU) && (before > 0x7FU) && (before != no_char) &&
                                 (refused(before) == T_FALSE))) ? T_TRUE : T_FALSE;

        say = (allowed == T_TRUE) ? (t_i32)T_PCHECK_OK : (t_i32)point;
    } else {
        /* A character that a person sees. */
    }
    return say;
}

int main(void)
{
    const t_u32 begin = t_nondet_u32();
    const t_u32 from_line = t_nondet_u32();
    const t_u32 from_col = t_nondet_u32();
    t_u8 buf[TEXT_BYTES];
    t_i32 want = (t_i32)T_PCHECK_OK;
    t_u32 want_line = from_line;
    t_u32 want_col = from_col;
    t_u32 line = 1U;
    t_u32 col = 1U;
    t_u32 got_line = from_line;
    t_u32 got_col = from_col;
    t_u32 before = 0U;
    t_u32 next;
    t_u32 i;
    t_i32 got;

    t_assume(begin < (t_u32)TEXT_BYTES);
    for (i = 0U; i < (t_u32)TEXT_BYTES; ++i) {
        buf[i] = t_nondet_u8();
    }
    /* The text is buf[begin .. TEXT_BYTES): its end is the end of the object. */
    next = begin;
    for (i = begin; i < (t_u32)TEXT_BYTES; ++i) {
        if (i == next) {
            const read_t r = character(&buf[i], (t_u32)TEXT_BYTES - i);
            const t_bool behind = ((line > from_line) || ((line == from_line) && (col > from_col)))
                                      ? T_TRUE : T_FALSE;

            next = i + r.size;
            if ((want == (t_i32)T_PCHECK_OK) && (behind == T_TRUE)) {
                const t_bool line_feed_next = ((next < (t_u32)TEXT_BYTES) && (buf[next] == 0x0AU))
                                                  ? T_TRUE : T_FALSE;

                want = answer(r.point, before, (i == begin) ? T_TRUE : T_FALSE, line_feed_next);
                if (want != (t_i32)T_PCHECK_OK) {
                    want_line = line;
                    want_col = col;
                }
            }
            before = r.point;
        }
        col = col + 1U;
        if (buf[i] == 0x0AU) {
            line = line + 1U;
            col = 1U;
        }
    }
    got = t_pcheck_find_bidi(&buf[begin], (t_u32)TEXT_BYTES - begin, &got_line, &got_col);
    t_assert(got == want);
    t_assert((got_line == want_line) && (got_col == want_col));

    t_assert(t_pcheck_find_bidi(NULL, 1U, &got_line, &got_col) == (t_i32)T_PCHECK_ERR_ARG);
    t_assert(t_pcheck_find_bidi(NULL, 0U, &got_line, &got_col) == (t_i32)T_PCHECK_OK);
    t_assert(t_pcheck_find_bidi(buf, 1U, NULL, &got_col) == (t_i32)T_PCHECK_ERR_ARG);
    t_assert(t_pcheck_find_bidi(buf, 1U, &got_line, NULL) == (t_i32)T_PCHECK_ERR_ARG);
    t_assert(t_pcheck_find_bidi(buf, 0U, NULL, NULL) == (t_i32)T_PCHECK_ERR_ARG);
    t_assert((got_line == want_line) && (got_col == want_col));
    return 0;
}
