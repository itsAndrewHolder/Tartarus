/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "t_diff.h"

/*
 * CBMC proof of the trace parser on short traces. One line "T_DIFF:x" with
 * any digit x from 0 to 7 is one event, and two such spans are equal exactly when their
 * bytes are. t_diff_count_events and t_diff_compare_traces (CP 9.13m) run on
 * written-out traces of up to two events: with blanks around an event, the
 * three line endings, a line that is no event, a last line without an end,
 * another payload and an event too few. The exit codes are any two numbers
 * of 16 bits. Free bytes in a line: formal_t_diff_events.c.
 */

/* Bytes of an event, of the reference trace and of the written-out candidate. */
enum { EVENT_BYTES = 8, REF_BYTES = 18, CAND_BYTES = 25 };

/* Where the second event starts in each, and the candidate's line "note". */
enum { REF_SECOND = 9, CAND_SECOND = 16, NOTE_LINE = 11 };

/* The first n chars of text, without its NUL, at at[0 .. n-1]. */
static void put_text(t_u8 *at, const char *text, t_u32 n)
{
    t_u32 i;

    for (i = 0U; i < n; ++i) {
        at[i] = (t_u8)text[i];
    }
}

/* "T_DIFF:" and one payload byte at at[0 .. EVENT_BYTES-1]. */
static void put_event(t_u8 *at, t_u8 payload)
{
    put_text(at, "T_DIFF:", (t_u32)EVENT_BYTES - 1U);
    at[EVENT_BYTES - 1] = payload;
}

/* The reference: two events, each with its LF. */
static void put_reference(t_u8 *buf)
{
    put_text(buf, "T_DIFF:1\n", (t_u32)REF_SECOND);
    put_text(&buf[REF_SECOND], "T_DIFF:2\n", (t_u32)REF_BYTES - (t_u32)REF_SECOND);
}

/* The candidate: a blank, event 1, CR LF, "note", CR, event last, a tab. */
static void put_candidate(t_u8 *buf, t_u8 last)
{
    put_text(buf, " T_DIFF:1", (t_u32)NOTE_LINE - 2U);
    put_text(&buf[NOTE_LINE - 2], "\r\nnote\r", 7U);
    put_event(&buf[CAND_SECOND], last);
    buf[CAND_BYTES - 1] = (t_u8)'\t';
}

static t_diff_trace_t trace_of(const t_u8 *buf, t_u32 len, t_i32 exit_code)
{
    t_diff_trace_t tr;

    tr.buf = buf;
    tr.len = len;
    tr.exit_code = exit_code;
    return tr;
}

/* Any number of 16 bits. */
static t_i32 any_exit(void)
{
    t_u32 bits = t_nondet_u32() & 0xFFFFU;

    return (t_i32)bits - (t_i32)32768L;
}

/* res says status, and the two counts. */
static void check_counts(const t_diff_result_t *res, t_diff_status_t status, t_u32 refs,
                         t_u32 cands)
{
    t_assert((res->status == (t_i32)status) ? T_TRUE : T_FALSE);
    t_assert((res->ref_events == refs) ? T_TRUE : T_FALSE);
    t_assert((res->cand_events == cands) ? T_TRUE : T_FALSE);
}

static void check_span(t_diff_span_t sp, t_u32 offset, t_u32 len)
{
    t_assert((sp.offset == offset) ? T_TRUE : T_FALSE);
    t_assert((sp.len == len) ? T_TRUE : T_FALSE);
}

/* One event with any digit from 0 to 7, and the comparison of two of them. */
static void prove_spans(void)
{
    t_u8 buf_a[EVENT_BYTES];
    t_u8 buf_b[EVENT_BYTES];
    t_u8 ca = (t_u8)(0x30U + (t_nondet_u32() & 7U));
    t_u8 cb = (t_u8)(0x30U + (t_nondet_u32() & 7U));
    t_u32 cursor = 0U;
    t_diff_span_t sp = { 0U, 0U };
    t_diff_trace_t tr_a;
    t_diff_trace_t tr_b;

    put_event(buf_a, ca);
    put_event(buf_b, cb);
    t_assert(t_diff_next_event(buf_a, (t_u32)EVENT_BYTES, &cursor, &sp));
    t_assert((cursor == (t_u32)EVENT_BYTES) ? T_TRUE : T_FALSE);
    check_span(sp, 0U, (t_u32)EVENT_BYTES);
    tr_a = trace_of(buf_a, (t_u32)EVENT_BYTES, (t_i32)0);
    tr_b = trace_of(buf_b, (t_u32)EVENT_BYTES, (t_i32)0);
    t_assert((t_diff_spans_equal(&tr_a, sp, &tr_b, sp) == ((ca == cb) ? T_TRUE : T_FALSE))
                 ? T_TRUE : T_FALSE);
    t_assert((t_diff_spans_equal(NULL, sp, &tr_b, sp) == T_FALSE) ? T_TRUE : T_FALSE);
}

/* Without a buffer only the empty span of an empty trace is valid. */
static void prove_no_buffer(void)
{
    t_diff_trace_t tr = trace_of(NULL, t_nondet_u32(), (t_i32)0);
    t_diff_span_t sp;
    t_bool empty;

    sp.offset = t_nondet_u32();
    sp.len = t_nondet_u32();
    empty = ((tr.len == 0U) && (sp.offset == 0U) && (sp.len == 0U)) ? T_TRUE : T_FALSE;
    t_assert((t_diff_spans_equal(&tr, sp, &tr, sp) == empty) ? T_TRUE : T_FALSE);
}

static void prove_count(const t_u8 *ref, const t_u8 *cand)
{
    t_u32 count = 99U;

    t_assert((t_diff_count_events(ref, (t_u32)REF_BYTES, &count) == (t_i32)T_DIFF_OK)
                 ? T_TRUE : T_FALSE);
    t_assert((count == 2U) ? T_TRUE : T_FALSE);
    count = 99U;
    t_assert((t_diff_count_events(cand, (t_u32)CAND_BYTES, &count) == (t_i32)T_DIFF_OK)
                 ? T_TRUE : T_FALSE);
    t_assert((count == 2U) ? T_TRUE : T_FALSE);
    /* The line "note" alone holds no event. */
    t_assert((t_diff_count_events(&cand[NOTE_LINE], 5U, &count) == (t_i32)T_DIFF_OK)
                 ? T_TRUE : T_FALSE);
    t_assert((count == 0U) ? T_TRUE : T_FALSE);
    count = 99U;
    t_assert((t_diff_count_events(NULL, 0U, &count) == (t_i32)T_DIFF_OK) ? T_TRUE : T_FALSE);
    t_assert((count == 0U) ? T_TRUE : T_FALSE);
    t_assert((t_diff_count_events(NULL, 1U, &count) == (t_i32)T_DIFF_ERR_ARG) ? T_TRUE
                                                                              : T_FALSE);
    t_assert((t_diff_count_events(ref, (t_u32)REF_BYTES, NULL) == (t_i32)T_DIFF_ERR_ARG)
                 ? T_TRUE : T_FALSE);
}

/* The same events under any two exit codes: these are compared first. */
static void prove_exit_codes(const t_u8 *ref, const t_u8 *cand)
{
    t_diff_trace_t tr_a = trace_of(ref, (t_u32)REF_BYTES, any_exit());
    t_diff_trace_t tr_b = trace_of(cand, (t_u32)CAND_BYTES, any_exit());
    t_diff_result_t res;
    t_i32 got = t_diff_compare_traces(&tr_a, &tr_b, &res);

    t_assert((got == res.status) ? T_TRUE : T_FALSE);
    t_assert((res.ref_exit == tr_a.exit_code) ? T_TRUE : T_FALSE);
    t_assert((res.cand_exit == tr_b.exit_code) ? T_TRUE : T_FALSE);
    if (tr_a.exit_code == tr_b.exit_code) {
        check_counts(&res, T_DIFF_OK, 2U, 2U);
    } else {
        check_counts(&res, T_DIFF_ERR_EXIT_CODE, 0U, 0U);
    }
}

/* A second event that differs, and one that is missing on either side. */
static void prove_differences(const t_u8 *ref, const t_u8 *other)
{
    t_diff_trace_t tr_ref = trace_of(ref, (t_u32)REF_BYTES, (t_i32)0);
    t_diff_trace_t tr_other = trace_of(other, (t_u32)CAND_BYTES, (t_i32)0);
    t_diff_trace_t tr_short = trace_of(ref, (t_u32)REF_SECOND, (t_i32)0);
    t_diff_result_t res;

    t_assert((t_diff_compare_traces(&tr_ref, &tr_other, &res) == (t_i32)T_DIFF_ERR_MISMATCH)
                 ? T_TRUE : T_FALSE);
    check_counts(&res, T_DIFF_ERR_MISMATCH, 2U, 2U);
    t_assert((res.mismatch_index == 1U) ? T_TRUE : T_FALSE);
    check_span(res.ref_span, (t_u32)REF_SECOND, (t_u32)EVENT_BYTES);
    check_span(res.cand_span, (t_u32)CAND_SECOND, (t_u32)EVENT_BYTES);

    t_assert((t_diff_compare_traces(&tr_ref, &tr_short, &res) == (t_i32)T_DIFF_ERR_COUNT)
                 ? T_TRUE : T_FALSE);
    check_counts(&res, T_DIFF_ERR_COUNT, 2U, 1U);
    t_assert((res.mismatch_index == 1U) ? T_TRUE : T_FALSE);
    check_span(res.ref_span, (t_u32)REF_SECOND, (t_u32)EVENT_BYTES);

    t_assert((t_diff_compare_traces(&tr_short, &tr_ref, &res) == (t_i32)T_DIFF_ERR_COUNT)
                 ? T_TRUE : T_FALSE);
    check_counts(&res, T_DIFF_ERR_COUNT, 1U, 2U);
    t_assert((res.mismatch_index == 1U) ? T_TRUE : T_FALSE);
    check_span(res.cand_span, (t_u32)REF_SECOND, (t_u32)EVENT_BYTES);
}

/* The comparison is refused, and the result says so too. */
static void check_refused(const t_diff_trace_t *ref, const t_diff_trace_t *cand)
{
    t_diff_result_t res;
    const t_i32 refused = (t_i32)T_DIFF_ERR_ARG;

    t_assert((t_diff_compare_traces(ref, cand, &res) == refused) ? T_TRUE : T_FALSE);
    t_assert((res.status == refused) ? T_TRUE : T_FALSE);
}

/* Two empty traces match without a buffer; bad arguments are refused. */
static void prove_edges(const t_u8 *ref)
{
    t_diff_trace_t tr_ref = trace_of(ref, (t_u32)REF_BYTES, (t_i32)0);
    t_diff_trace_t tr_empty = trace_of(NULL, 0U, (t_i32)0);
    t_diff_trace_t tr_bad = trace_of(NULL, 1U, (t_i32)0);
    t_diff_result_t res;
    const t_i32 refused = (t_i32)T_DIFF_ERR_ARG;

    t_assert((t_diff_compare_traces(&tr_empty, &tr_empty, &res) == (t_i32)T_DIFF_OK) ? T_TRUE
                                                                                     : T_FALSE);
    check_counts(&res, T_DIFF_OK, 0U, 0U);
    check_refused(&tr_bad, &tr_ref);
    check_refused(&tr_ref, &tr_bad);
    check_refused(NULL, &tr_ref);
    check_refused(&tr_ref, NULL);
    t_assert((t_diff_compare_traces(&tr_ref, &tr_ref, NULL) == refused) ? T_TRUE : T_FALSE);
}

int main(void)
{
    t_u8 ref[REF_BYTES];
    t_u8 same[CAND_BYTES];
    t_u8 other[CAND_BYTES];

    prove_spans();
    prove_no_buffer();
    put_reference(ref);
    put_candidate(same, (t_u8)'2');
    put_candidate(other, (t_u8)'3');
    prove_count(ref, same);
    prove_exit_codes(ref, same);
    prove_differences(ref, other);
    prove_edges(ref);
    return 0;
}
