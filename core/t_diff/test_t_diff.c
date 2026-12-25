/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "t_diff.h"

static t_u32 test_str_len(const char *s)
{
    t_u32 n = (t_u32)0U;
    while (s[n] != '\0') {
        ++n;
    }
    return n;
}

static void test_next_and_count(void)
{
    const char *raw =
        "booting...\r\n"
        "  \tT_DIFF:a=10  \r\n"
        "noise line\r"
        "T_DIFF:b=20\n"
        "\tT_DIFF:c=30\t\n";
    /* SAFETY: string literal byte view for t_diff parser test. */
    const t_u8 *buf = (const t_u8 *)raw;
    t_u32 len = test_str_len(raw);
    t_u32 cursor = (t_u32)0U;
    t_u32 count = (t_u32)0U;
    t_diff_span_t sp;

    t_assert(t_diff_count_events(buf, len, &count) == (t_i32)T_DIFF_OK);
    t_assert(count == (t_u32)3U);
    t_emit_u32("diff_cnt", count);

    t_assert(t_diff_next_event(buf, len, &cursor, &sp) == T_TRUE);
    t_assert(sp.len == (t_u32)11U);
    t_assert(buf[sp.offset] == (t_u8)'T');
    t_assert(buf[sp.offset + (t_u32)10U] == (t_u8)'0');

    t_assert(t_diff_next_event(buf, len, &cursor, &sp) == T_TRUE);
    t_assert(sp.len == (t_u32)11U);
    t_assert(t_diff_next_event(buf, len, &cursor, &sp) == T_TRUE);
    t_assert(sp.len == (t_u32)11U);
    t_assert(t_diff_next_event(buf, len, &cursor, &sp) == T_FALSE);
}

static void test_compare_and_errors(void)
{
    const char *ref_s = "T_DIFF:x=1\r\nT_DIFF:y=2\r\n";
    const char *ok_s = "  T_DIFF:x=1\nother\nT_DIFF:y=2\t\n";
    const char *bad_val_s = "T_DIFF:x=1\nT_DIFF:y=9\n";
    const char *short_s = "T_DIFF:x=1\n";
    t_diff_trace_t tr_ref;
    t_diff_trace_t tr_ok;
    t_diff_trace_t tr_bad;
    t_diff_trace_t tr_short;
    t_diff_trace_t tr_exit;
    t_diff_result_t res;
    t_diff_span_t s1;
    t_diff_span_t s2;

    /* SAFETY: string literal byte views for trace fixtures. */
    tr_ref.buf = (const t_u8 *)ref_s;
    tr_ref.len = test_str_len(ref_s);
    tr_ref.exit_code = (t_i32)0;

    /* SAFETY: string literal byte view for matching candidate trace. */
    tr_ok.buf = (const t_u8 *)ok_s;
    tr_ok.len = test_str_len(ok_s);
    tr_ok.exit_code = (t_i32)0;

    /* SAFETY: string literal byte view for mismatched candidate trace. */
    tr_bad.buf = (const t_u8 *)bad_val_s;
    tr_bad.len = test_str_len(bad_val_s);
    tr_bad.exit_code = (t_i32)0;

    /* SAFETY: string literal byte view for truncated candidate trace. */
    tr_short.buf = (const t_u8 *)short_s;
    tr_short.len = test_str_len(short_s);
    tr_short.exit_code = (t_i32)0;

    tr_exit = tr_ok;
    tr_exit.exit_code = (t_i32)2;

    t_assert(t_diff_compare_traces(&tr_ref, &tr_ok, &res) == (t_i32)T_DIFF_OK);
    t_assert(res.ref_events == (t_u32)2U);
    t_assert(res.cand_events == (t_u32)2U);
    t_emit_u32("diff_ok", (t_u32)res.ref_events);

    s1.offset = (t_u32)0U;
    s1.len = (t_u32)10U;
    s2.offset = (t_u32)2U;
    s2.len = (t_u32)10U;
    t_assert(t_diff_spans_equal(&tr_ref, s1, &tr_ok, s2) == T_TRUE);
    t_assert(t_diff_spans_equal(NULL, s1, &tr_ok, s2) == T_FALSE);

    t_assert(t_diff_compare_traces(&tr_ref, &tr_exit, &res) == (t_i32)T_DIFF_ERR_EXIT_CODE);
    t_assert(res.ref_exit == (t_i32)0);
    t_assert(res.cand_exit == (t_i32)2);

    t_assert(t_diff_compare_traces(&tr_ref, &tr_bad, &res) == (t_i32)T_DIFF_ERR_MISMATCH);
    t_assert(res.mismatch_index == (t_u32)1U);
    t_assert(res.ref_span.len == (t_u32)10U);
    t_assert(res.cand_span.len == (t_u32)10U);
    t_assert((res.ref_span.offset == (t_u32)12U) && (res.cand_span.offset == (t_u32)11U));

    t_assert(t_diff_compare_traces(&tr_ref, &tr_short, &res) == (t_i32)T_DIFF_ERR_COUNT);
    t_assert(res.mismatch_index == (t_u32)1U);
    /* The event too many may be on either side (CP 9.13m). */
    t_assert(t_diff_compare_traces(&tr_short, &tr_ref, &res) == (t_i32)T_DIFF_ERR_COUNT);
    t_assert(res.mismatch_index == (t_u32)1U);

    t_assert(t_diff_compare_traces(NULL, &tr_ok, &res) == (t_i32)T_DIFF_ERR_ARG);
    t_assert(t_diff_compare_traces(&tr_ok, NULL, &res) == (t_i32)T_DIFF_ERR_ARG);
    t_assert(t_diff_compare_traces(&tr_ok, &tr_ok, NULL) == (t_i32)T_DIFF_ERR_ARG);
    t_assert(t_diff_count_events(NULL, (t_u32)1U, &res.ref_events) == (t_i32)T_DIFF_ERR_ARG);
}

/* CP 0.10: an argument error must still leave every result field defined. */
static void test_arg_error_initializes_result(void)
{
    t_diff_trace_t tr_null;
    t_diff_trace_t tr_ok;
    t_diff_result_t res;
    /* SAFETY: byte view of a local struct to poison it before the call. */
    t_u8 *raw = (t_u8 *)&res;
    t_u32 i;

    for (i = (t_u32)0U; i < (t_u32)sizeof(res); ++i) {
        raw[i] = (t_u8)0xA5U;
    }
    tr_null.buf = NULL;
    tr_null.len = (t_u32)4U;
    tr_null.exit_code = (t_i32)0;
    tr_ok.buf = NULL;
    tr_ok.len = (t_u32)0U;
    tr_ok.exit_code = (t_i32)0;

    t_assert(t_diff_compare_traces(&tr_null, &tr_ok, &res) == (t_i32)T_DIFF_ERR_ARG);
    t_assert(res.status == (t_i32)T_DIFF_ERR_ARG);
    t_assert(res.ref_exit == (t_i32)0);
    t_assert(res.cand_exit == (t_i32)0);
    t_assert(res.ref_events == (t_u32)0U);
    t_assert(res.cand_events == (t_u32)0U);
    t_assert(res.mismatch_index == (t_u32)0U);
    t_assert(res.ref_span.offset == (t_u32)0U);
    t_assert(res.ref_span.len == (t_u32)0U);
    t_assert(res.cand_span.offset == (t_u32)0U);
    t_assert(res.cand_span.len == (t_u32)0U);

    for (i = (t_u32)0U; i < (t_u32)sizeof(res); ++i) {
        raw[i] = (t_u8)0xA5U;
    }
    t_assert(t_diff_compare_traces(NULL, &tr_ok, &res) == (t_i32)T_DIFF_ERR_ARG);
    t_assert(res.status == (t_i32)T_DIFF_ERR_ARG);
    t_assert(res.mismatch_index == (t_u32)0U);
}

/* CP 9.13m: a span past the end of the second trace, two spans of which one
 * is the start of the other, and a line that ends inside the marker. */
static void test_span_ends(void)
{
    static const t_u8 text[8] = { 'T', '_', 'D', 'I', 'F', 'F', ':', 'x' };
    t_diff_trace_t whole;
    t_diff_trace_t part;
    t_diff_span_t sa;
    t_diff_span_t sb;
    t_u32 count = (t_u32)9U;

    whole.buf = text;
    whole.len = (t_u32)8U;
    whole.exit_code = (t_i32)0;
    part = whole;
    part.len = (t_u32)4U;
    sa.offset = (t_u32)0U;
    sa.len = (t_u32)6U;
    sb = sa;
    t_assert(t_diff_spans_equal(&whole, sa, &whole, sb) == T_TRUE);
    t_assert(t_diff_spans_equal(&whole, sa, &part, sb) == T_FALSE);
    t_assert(t_diff_spans_equal(&part, sa, &whole, sb) == T_FALSE);
    sb.len = (t_u32)5U;
    t_assert(t_diff_spans_equal(&whole, sa, &whole, sb) == T_FALSE);
    t_assert(t_diff_spans_equal(&whole, sb, &whole, sa) == T_FALSE);
    t_assert(t_diff_spans_equal(&whole, sa, NULL, sa) == T_FALSE);
    t_assert(t_diff_count_events(text, (t_u32)6U, &count) == (t_i32)T_DIFF_OK);
    t_assert(count == (t_u32)0U);
    t_assert(t_diff_count_events(text, (t_u32)8U, &count) == (t_i32)T_DIFF_OK);
    t_assert(count == (t_u32)1U);
}

/* CP 9.13j: a trace without bytes needs no buffer, in every function. */
static void test_empty_traces(void)
{
    t_diff_trace_t none;
    t_diff_trace_t empty;
    t_diff_trace_t bad;
    t_diff_span_t sp;
    t_diff_result_t res;
    t_u8 byte[1];
    t_u32 count = (t_u32)9U;

    byte[0] = (t_u8)0U;
    none.buf = NULL;
    none.len = (t_u32)0U;
    none.exit_code = (t_i32)0;
    empty = none;
    empty.buf = byte;
    bad = none;
    bad.len = (t_u32)1U;
    sp.offset = (t_u32)0U;
    sp.len = (t_u32)0U;
    t_assert(t_diff_count_events(NULL, (t_u32)0U, &count) == (t_i32)T_DIFF_OK);
    t_assert(count == (t_u32)0U);
    t_assert(t_diff_compare_traces(&none, &empty, &res) == (t_i32)T_DIFF_OK);
    t_assert(t_diff_spans_equal(&empty, sp, &empty, sp) == T_TRUE);
    t_assert(t_diff_spans_equal(&none, sp, &none, sp) == T_TRUE);
    t_assert(t_diff_spans_equal(&none, sp, &empty, sp) == T_TRUE);
    t_assert(t_diff_spans_equal(&empty, sp, &none, sp) == T_TRUE);
    t_assert(t_diff_spans_equal(&bad, sp, &empty, sp) == T_FALSE);
    t_assert(t_diff_spans_equal(&empty, sp, &bad, sp) == T_FALSE);
    sp.offset = (t_u32)1U;
    t_assert(t_diff_spans_equal(&none, sp, &none, sp) == T_FALSE);
    t_emit_u32("diff_empty", count);
}

int main(void)
{
    test_next_and_count();
    test_compare_and_errors();
    test_arg_error_initializes_result();
    test_span_ends();
    test_empty_traces();
    return 0;
}
