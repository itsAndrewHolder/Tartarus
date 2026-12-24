/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "t_diff.h"

static t_bool diff_is_space(t_u8 c)
{
    if ((c == (t_u8)' ') || (c == (t_u8)'\t')) {
        return T_TRUE;
    }
    return T_FALSE;
}

static t_bool diff_has_prefix(const t_u8 *buf, t_u32 start, t_u32 end)
{
    static const char prefix[7] = { 'T', '_', 'D', 'I', 'F', 'F', ':' };
    t_u32 i;

    if ((end - start) < (t_u32)7U) {
        return T_FALSE;
    }
    for (i = (t_u32)0U; i < (t_u32)7U; ++i) {
        if (buf[start + i] != (t_u8)prefix[i]) {
            return T_FALSE;
        }
    }
    t_assert(i == (t_u32)7U);
    return T_TRUE;
}

static t_u32 diff_next_line(const t_u8 *buf,
                            t_u32 len,
                            t_u32 pos,
                            t_diff_span_t *out_trimmed)
{
    t_u32 line_start = pos;
    t_u32 line_end;
    t_u32 ts;
    t_u32 te;
    t_u32 cur = pos;

    while ((cur < len) && (buf[cur] != (t_u8)'\n') && (buf[cur] != (t_u8)'\r')) {
        ++cur;
    }
    line_end = cur;
    if ((cur < len) && (buf[cur] == (t_u8)'\r')) {
        ++cur;
    }
    if ((cur < len) && (buf[cur] == (t_u8)'\n')) {
        ++cur;
    }
    ts = line_start;
    while ((ts < line_end) && (diff_is_space(buf[ts]) == T_TRUE)) {
        ++ts;
    }
    te = line_end;
    while ((te > ts) && (diff_is_space(buf[te - (t_u32)1U]) == T_TRUE)) {
        --te;
    }
    out_trimmed->offset = ts;
    out_trimmed->len = te - ts;
    t_assert(cur >= pos);
    return cur;
}

t_bool t_diff_next_event(const t_u8 *buf,
                         t_u32 len,
                         t_u32 *cursor,
                         t_diff_span_t *out_span)
{
    t_u32 pos;
    t_bool found = T_FALSE;

    if ((buf == NULL) || (cursor == NULL) || (out_span == NULL)) {
        return T_FALSE;
    }
    pos = *cursor;
    if (pos >= len) {
        return T_FALSE;
    }
    t_assert(pos < len);

    while ((pos < len) && (found == T_FALSE)) {
        t_diff_span_t line_sp;
        pos = diff_next_line(buf, len, pos, &line_sp);
        if (diff_has_prefix(buf, line_sp.offset, line_sp.offset + line_sp.len) == T_TRUE) {
            *out_span = line_sp;
            found = T_TRUE;
        }
    }

    *cursor = pos;
    return found;
}

t_i32 t_diff_count_events(const t_u8 *buf, t_u32 len, t_u32 *out_count)
{
    t_u32 cursor = (t_u32)0U;
    t_u32 count = (t_u32)0U;
    t_diff_span_t sp;

    if ((out_count == NULL) || ((buf == NULL) && (len > (t_u32)0U))) {
        return (t_i32)T_DIFF_ERR_ARG;
    }
    if (len == (t_u32)0U) {
        *out_count = (t_u32)0U;
        return (t_i32)T_DIFF_OK;
    }
    while (cursor < len) {
        if (t_diff_next_event(buf, len, &cursor, &sp) == T_TRUE) {
            t_assert(count < (t_u32)0xFFFFFFFFUL);
            ++count;
        } else {
            cursor = len;
        }
    }
    *out_count = count;
    return (t_i32)T_DIFF_OK;
}

t_bool t_diff_spans_equal(const t_diff_trace_t *a,
                          t_diff_span_t sa,
                          const t_diff_trace_t *b,
                          t_diff_span_t sb)
{
    t_u32 i;

    if ((a == NULL) || (b == NULL)) {
        return T_FALSE;
    }
    if (((a->buf == NULL) && (a->len > (t_u32)0U)) ||
        ((b->buf == NULL) && (b->len > (t_u32)0U))) {
        return T_FALSE;
    }
    if (sa.len != sb.len) {
        return T_FALSE;
    }
    if ((sa.offset > a->len) || (sa.len > (a->len - sa.offset))) {
        return T_FALSE;
    }
    if ((sb.offset > b->len) || (sb.len > (b->len - sb.offset))) {
        return T_FALSE;
    }
    t_assert(sa.len == sb.len);
    for (i = (t_u32)0U; i < sa.len; ++i) {
        if (a->buf[sa.offset + i] != b->buf[sb.offset + i]) {
            return T_FALSE;
        }
    }
    return T_TRUE;
}

static void diff_init_result(t_diff_result_t *out_res,
                             t_i32 ref_exit,
                             t_i32 cand_exit)
{
    out_res->status = (t_i32)T_DIFF_OK;
    out_res->ref_exit = ref_exit;
    out_res->cand_exit = cand_exit;
    out_res->ref_events = (t_u32)0U;
    out_res->cand_events = (t_u32)0U;
    out_res->mismatch_index = (t_u32)0U;
    out_res->ref_span.offset = (t_u32)0U;
    out_res->ref_span.len = (t_u32)0U;
    out_res->cand_span.offset = (t_u32)0U;
    out_res->cand_span.len = (t_u32)0U;
    t_assert(out_res->status == (t_i32)T_DIFF_OK);
}

t_i32 t_diff_compare_traces(const t_diff_trace_t *ref_trace,
                            const t_diff_trace_t *cand_trace,
                            t_diff_result_t *out_res)
{
    t_diff_status_t status = T_DIFF_OK;
    t_u32 ref_cur = (t_u32)0U;
    t_u32 cand_cur = (t_u32)0U;
    t_u32 idx = (t_u32)0U;
    t_bool done = T_FALSE;

    if (out_res == NULL) {
        return (t_i32)T_DIFF_ERR_ARG;
    }
    /* Defined result on every return path, including argument errors. */
    diff_init_result(out_res, (t_i32)0, (t_i32)0);
    out_res->status = (t_i32)T_DIFF_ERR_ARG;
    if ((ref_trace == NULL) || (cand_trace == NULL)) {
        return (t_i32)T_DIFF_ERR_ARG;
    }
    if (((ref_trace->buf == NULL) && (ref_trace->len > (t_u32)0U)) ||
        ((cand_trace->buf == NULL) && (cand_trace->len > (t_u32)0U))) {
        return (t_i32)T_DIFF_ERR_ARG;
    }
    diff_init_result(out_res, ref_trace->exit_code, cand_trace->exit_code);
    t_assert(out_res->status == (t_i32)T_DIFF_OK);

    if (ref_trace->exit_code != cand_trace->exit_code) {
        out_res->status = (t_i32)T_DIFF_ERR_EXIT_CODE;
        return out_res->status;
    }

    while (done == T_FALSE) {
        t_diff_span_t rs;
        t_diff_span_t cs;
        t_bool has_r = t_diff_next_event(ref_trace->buf, ref_trace->len, &ref_cur, &rs);
        t_bool has_c = t_diff_next_event(cand_trace->buf, cand_trace->len, &cand_cur, &cs);

        if ((has_r == T_FALSE) && (has_c == T_FALSE)) {
            done = T_TRUE;
        } else if (has_r != has_c) {
            status = T_DIFF_ERR_COUNT;
            out_res->mismatch_index = idx;
            if (has_r == T_TRUE) {
                out_res->ref_events = idx + (t_u32)1U;
                out_res->cand_events = idx;
                out_res->ref_span = rs;
            } else {
                out_res->ref_events = idx;
                out_res->cand_events = idx + (t_u32)1U;
                out_res->cand_span = cs;
            }
            done = T_TRUE;
        } else if (t_diff_spans_equal(ref_trace, rs, cand_trace, cs) == T_FALSE) {
            status = T_DIFF_ERR_MISMATCH;
            out_res->mismatch_index = idx;
            out_res->ref_events = idx + (t_u32)1U;
            out_res->cand_events = idx + (t_u32)1U;
            out_res->ref_span = rs;
            out_res->cand_span = cs;
            done = T_TRUE;
        } else {
            ++idx;
            out_res->ref_events = idx;
            out_res->cand_events = idx;
        }
    }

    out_res->status = (t_i32)status;
    return out_res->status;
}
