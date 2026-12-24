/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "t_diff.h"

int main(void)
{
    t_u8 buf_a[8];
    t_u8 buf_b[8];
    t_u32 i;
    t_u32 cursor = (t_u32)0U;
    t_diff_span_t sp;
    t_diff_trace_t tr_a;
    t_diff_trace_t tr_b;
    t_u8 ca = (t_u8)((t_u8)'0' + (t_nondet_u8() & (t_u8)7U));
    t_u8 cb = (t_u8)((t_u8)'0' + (t_nondet_u8() & (t_u8)7U));

    buf_a[0] = (t_u8)'T';
    buf_a[1] = (t_u8)'_';
    buf_a[2] = (t_u8)'D';
    buf_a[3] = (t_u8)'I';
    buf_a[4] = (t_u8)'F';
    buf_a[5] = (t_u8)'F';
    buf_a[6] = (t_u8)':';
    buf_a[7] = ca;

    for (i = (t_u32)0U; i < (t_u32)8U; ++i) {
        buf_b[i] = buf_a[i];
    }
    buf_b[7] = cb;

    t_assert(t_diff_next_event(buf_a, (t_u32)8U, &cursor, &sp) == T_TRUE);
    t_assert(cursor == (t_u32)8U);
    t_assert(sp.offset == (t_u32)0U);
    t_assert(sp.len == (t_u32)8U);

    tr_a.buf = buf_a;
    tr_a.len = (t_u32)8U;
    tr_a.exit_code = (t_i32)0;
    tr_b.buf = buf_b;
    tr_b.len = (t_u32)8U;
    tr_b.exit_code = (t_i32)0;
    t_assert(t_diff_spans_equal(&tr_a, sp, &tr_b, sp) == ((ca == cb) ? T_TRUE : T_FALSE));
    t_assert(t_diff_spans_equal(NULL, sp, &tr_b, sp) == T_FALSE);

    /* Without a buffer only the empty span of an empty trace is valid. */
    tr_a.buf = NULL;
    tr_a.len = t_nondet_u32();
    sp.offset = t_nondet_u32();
    sp.len = t_nondet_u32();
    t_assert(t_diff_spans_equal(&tr_a, sp, &tr_a, sp) ==
             (((tr_a.len == (t_u32)0U) && (sp.offset == (t_u32)0U) && (sp.len == (t_u32)0U))
                  ? T_TRUE : T_FALSE));
    return 0;
}
