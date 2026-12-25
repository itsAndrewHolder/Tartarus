/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "t_diff.h"

/*
 * CBMC proof of the comparison of one line "T_DIFF:x" with one "T_DIFF:A" (CP
 * 9.13m). For any payload byte x from '!' to '`' the traces match exactly when
 * x is 'A', and otherwise the report names event 0 and both spans. Two events,
 * blanks and line endings are in formal_t_diff.c, with written-out bytes.
 */

/* Bytes of the line. */
enum { EVENT_BYTES = 8 };

/* "T_DIFF:" and one payload byte at at[0 .. EVENT_BYTES-1]. */
static void put_event(t_u8 *at, t_u8 payload)
{
    static const char marker[] = "T_DIFF:";
    t_u32 i;

    for (i = 0U; i < ((t_u32)EVENT_BYTES - 1U); ++i) {
        at[i] = (t_u8)marker[i];
    }
    at[EVENT_BYTES - 1] = payload;
}

/* Any payload byte that is neither a blank nor a line ending. */
static t_u8 any_payload(void)
{
    return (t_u8)(0x21U + (t_nondet_u32() & 0x3FU));
}

static void prove_compare(void)
{
    t_u8 buf_a[EVENT_BYTES];
    t_u8 buf_b[EVENT_BYTES];
    t_diff_trace_t tr_a;
    t_diff_trace_t tr_b;
    t_diff_result_t res;
    t_i32 got;

    put_event(buf_a, (t_u8)'A');
    put_event(buf_b, any_payload());
    tr_a.buf = buf_a;
    tr_a.len = (t_u32)EVENT_BYTES;
    tr_a.exit_code = (t_i32)0;
    tr_b.buf = buf_b;
    tr_b.len = (t_u32)EVENT_BYTES;
    tr_b.exit_code = (t_i32)0;
    got = t_diff_compare_traces(&tr_a, &tr_b, &res);
    t_assert((got == res.status) ? T_TRUE : T_FALSE);
    t_assert(((res.ref_events == 1U) && (res.cand_events == 1U)) ? T_TRUE : T_FALSE);
    if (buf_b[EVENT_BYTES - 1] == (t_u8)'A') {
        t_assert((got == (t_i32)T_DIFF_OK) ? T_TRUE : T_FALSE);
    } else {
        t_assert((got == (t_i32)T_DIFF_ERR_MISMATCH) ? T_TRUE : T_FALSE);
        t_assert((res.mismatch_index == 0U) ? T_TRUE : T_FALSE);
        t_assert((res.ref_span.offset == 0U) ? T_TRUE : T_FALSE);
        t_assert((res.ref_span.len == (t_u32)EVENT_BYTES) ? T_TRUE : T_FALSE);
        t_assert((res.cand_span.offset == 0U) ? T_TRUE : T_FALSE);
        t_assert((res.cand_span.len == (t_u32)EVENT_BYTES) ? T_TRUE : T_FALSE);
    }
}

int main(void)
{
    prove_compare();
    return 0;
}
