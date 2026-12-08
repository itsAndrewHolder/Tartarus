/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "t_pcheck.h"

static t_bool pcheck_is_ws(t_u8 ch)
{
    return ((ch == (t_u8)' ') || (ch == (t_u8)'\t')) ? T_TRUE : T_FALSE;
}

static t_bool pcheck_is_alnum(t_u8 ch)
{
    if (((ch >= (t_u8)'a') && (ch <= (t_u8)'z')) ||
        ((ch >= (t_u8)'A') && (ch <= (t_u8)'Z')) ||
        ((ch >= (t_u8)'0') && (ch <= (t_u8)'9'))) {
        return T_TRUE;
    }
    return T_FALSE;
}

static t_bool pcheck_is_word_end(const t_u8 *buf, t_u32 end_idx, t_u32 limit)
{
    t_u8 ch;
    if (end_idx >= limit) {
        return T_TRUE;
    }
    ch = buf[end_idx];
    return ((pcheck_is_ws(ch) == T_TRUE) ||
            (ch == (t_u8)'\r') || (ch == (t_u8)'/')) ? T_TRUE : T_FALSE;
}

static t_bool pcheck_match_at(const t_u8 *buf,
                              t_u32 start,
                              t_u32 limit,
                              const char *pat,
                              t_u32 pat_len)
{
    t_u32 i;
    t_assert(buf != NULL);
    if ((start > limit) || ((limit - start) < pat_len)) {
        return T_FALSE;
    }
    for (i = (t_u32)0U; i < pat_len; ++i) {
        if (buf[start + i] != (t_u8)pat[i]) {
            return T_FALSE;
        }
    }
    return T_TRUE;
}

static t_bool pcheck_contains(const t_u8 *buf,
                              t_u32 start,
                              t_u32 end,
                              const char *pat,
                              t_u32 pat_len)
{
    t_u32 i;
    t_u32 last;
    t_assert(start <= end);
    if ((pat_len == (t_u32)0U) || ((end - start) < pat_len)) {
        return T_FALSE;
    }
    last = end - pat_len;
    for (i = start; i <= last; ++i) {
        if (pcheck_match_at(buf, i, end, pat, pat_len) == T_TRUE) {
            return T_TRUE;
        }
    }
    return T_FALSE;
}

static t_u32 pcheck_skip_ws(const t_u8 *buf, t_u32 pos, t_u32 end)
{
    t_u32 cur = pos;
    while ((cur < end) && (pcheck_is_ws(buf[cur]) == T_TRUE)) {
        ++cur;
    }
    return cur;
}

static t_u32 pcheck_trim_end(const t_u8 *buf, t_u32 start, t_u32 end)
{
    t_u32 cur = end;
    t_assert(start <= end);
    while (cur > start) {
        t_u8 ch = buf[cur - (t_u32)1U];
        if ((pcheck_is_ws(ch) == T_TRUE) || (ch == (t_u8)'\r')) {
            --cur;
        } else {
            return cur;
        }
    }
    return cur;
}

typedef struct pcheck_out_s {
    t_pcheck_finding_t *findings;
    t_u32 max_findings;
    t_pcheck_summary_t *summary;
} pcheck_out_t;

static void pcheck_record(pcheck_out_t *out,
                          t_pcheck_kind_t kind,
                          t_u32 line,
                          t_u32 column,
                          t_u32 value)
{
    t_assert(line >= (t_u32)1U);
    if (out->summary->finding_count < out->max_findings) {
        t_u32 idx = out->summary->finding_count;
        out->findings[idx].kind = (t_u32)kind;
        out->findings[idx].line = line;
        out->findings[idx].column = column;
        out->findings[idx].value = value;
        out->summary->finding_count = out->summary->finding_count + (t_u32)1U;
    } else {
        out->summary->dropped_findings = out->summary->dropped_findings + (t_u32)1U;
    }
}

t_bool t_pcheck_has_provenance_stamp(const t_u8 *buf, t_u32 len)
{
    t_u32 line_end = (t_u32)0U;
    if ((buf == NULL) || (len == (t_u32)0U)) {
        return T_FALSE;
    }
    t_assert(len > (t_u32)0U);
    while ((line_end < len) && (buf[line_end] != (t_u8)'\n')) {
        ++line_end;
    }
    if ((line_end > (t_u32)0U) && (buf[line_end - (t_u32)1U] == (t_u8)'\r')) {
        line_end = line_end - (t_u32)1U;
    }
    if (pcheck_match_at(buf, (t_u32)0U, line_end,
            "/* @tartarus-file ", (t_u32)18U) == T_FALSE) {
        return T_FALSE;
    }
    if (pcheck_contains(buf, (t_u32)0U, line_end, "version=", (t_u32)8U) == T_FALSE) {
        return T_FALSE;
    }
    if (pcheck_contains(buf, (t_u32)0U, line_end, "schema=1", (t_u32)8U) == T_FALSE) {
        return T_FALSE;
    }
    if (pcheck_contains(buf, (t_u32)0U, line_end, "env=", (t_u32)4U) == T_FALSE) {
        return T_FALSE;
    }
    if (pcheck_contains(buf, (t_u32)0U, line_end, "mem=", (t_u32)4U) == T_FALSE) {
        return T_FALSE;
    }
    return pcheck_contains(buf, (t_u32)0U, line_end, "*/", (t_u32)2U);
}

/* Length of the stamp prefix "/" "* @tartarus-file ". */
enum { PCHECK_STAMP_PREFIX_LEN = 18 };

static void pcheck_span_clear(t_pcheck_span_t *sp)
{
    sp->offset = (t_u32)0U;
    sp->length = (t_u32)0U;
    t_assert(sp->length == (t_u32)0U);
}

static void pcheck_stamp_clear(t_pcheck_stamp_t *out)
{
    t_pcheck_stamp_kind_t none = T_PCHECK_STAMP_KIND_NONE;
    out->schema = (t_u32)0U;
    out->kind = (t_u32)none;
    pcheck_span_clear(&out->version);
    pcheck_span_clear(&out->env);
    pcheck_span_clear(&out->mem);
    pcheck_span_clear(&out->compliance);
    pcheck_span_clear(&out->profile);
    pcheck_span_clear(&out->reason);
    t_assert(out->schema == (t_u32)0U);
}

/*
 * Locate the field list of line 1: on success *body_start / *body_end bound
 * the text between the prefix and the closing " " "* /".
 */
static t_i32 pcheck_stamp_frame(const t_u8 *buf, t_u32 len,
                                t_u32 *body_start, t_u32 *body_end)
{
    t_u32 line_end = (t_u32)0U;
    t_u32 close;
    while ((line_end < len) && (buf[line_end] != (t_u8)'\n')) {
        ++line_end;
    }
    t_assert(line_end <= len);
    if (pcheck_match_at(buf, (t_u32)0U, line_end,
            "/* @tartarus-file ", (t_u32)PCHECK_STAMP_PREFIX_LEN) == T_FALSE) {
        return (t_i32)T_PCHECK_STAMP_MISSING;
    }
    line_end = pcheck_trim_end(buf, (t_u32)0U, line_end);
    if (line_end < ((t_u32)PCHECK_STAMP_PREFIX_LEN + (t_u32)3U)) {
        return (t_i32)T_PCHECK_STAMP_MALFORMED;
    }
    close = line_end - (t_u32)2U;
    if ((pcheck_match_at(buf, close, line_end, "*/", (t_u32)2U) == T_FALSE) ||
        (buf[close - (t_u32)1U] != (t_u8)' ') ||
        (pcheck_contains(buf, (t_u32)0U, close, "*/", (t_u32)2U) == T_TRUE)) {
        return (t_i32)T_PCHECK_STAMP_MALFORMED;
    }
    *body_start = (t_u32)PCHECK_STAMP_PREFIX_LEN;
    *body_end = close - (t_u32)1U;
    return (t_i32)T_PCHECK_STAMP_OK;
}

/*
 * Read "key=value" at *pos (value: one or more non-space bytes), store the
 * value span, and step past it and one separating space. T_FALSE if absent.
 */
static t_bool pcheck_stamp_field(const t_u8 *buf, t_u32 *pos, t_u32 end,
                                 const char *key, t_u32 key_len,
                                 t_pcheck_span_t *val)
{
    t_u32 cur;
    t_assert(key_len > (t_u32)0U);
    if (pcheck_match_at(buf, *pos, end, key, key_len) == T_FALSE) {
        return T_FALSE;
    }
    cur = *pos + key_len;
    val->offset = cur;
    while ((cur < end) && (buf[cur] != (t_u8)' ')) {
        ++cur;
    }
    val->length = cur - val->offset;
    if (val->length == (t_u32)0U) {
        return T_FALSE;
    }
    if (cur < end) {
        ++cur;
    }
    *pos = cur;
    return T_TRUE;
}

static t_bool pcheck_span_is(const t_u8 *buf, const t_pcheck_span_t *sp,
                             const char *lit, t_u32 lit_len)
{
    t_assert(lit_len > (t_u32)0U);
    if (sp->length != lit_len) {
        return T_FALSE;
    }
    return pcheck_match_at(buf, sp->offset, sp->offset + sp->length, lit, lit_len);
}

/* Parse the schema=2 tail (compliance, and for non_portable profile/reason). */
static t_i32 pcheck_stamp_tail(const t_u8 *buf, t_u32 pos, t_u32 end,
                               t_pcheck_stamp_t *out)
{
    t_u32 cur = pos;
    t_assert(pos <= end);
    if (pcheck_stamp_field(buf, &cur, end, "compliance=", (t_u32)11U,
            &out->compliance) == T_FALSE) {
        return (t_i32)T_PCHECK_STAMP_MALFORMED;
    }
    if (pcheck_span_is(buf, &out->compliance, "portable", (t_u32)8U) == T_TRUE) {
        out->kind = (t_u32)T_PCHECK_STAMP_KIND_PORTABLE;
        return (cur == end) ? (t_i32)T_PCHECK_STAMP_OK : (t_i32)T_PCHECK_STAMP_MALFORMED;
    }
    if (pcheck_span_is(buf, &out->compliance, "non_portable", (t_u32)12U) == T_FALSE) {
        return (t_i32)T_PCHECK_STAMP_MALFORMED;
    }
    out->kind = (t_u32)T_PCHECK_STAMP_KIND_NON_PORTABLE;
    if ((cur == end) ||
        (pcheck_stamp_field(buf, &cur, end, "profile=", (t_u32)8U,
            &out->profile) == T_FALSE) ||
        (pcheck_match_at(buf, cur, end, "reason=", (t_u32)7U) == T_FALSE)) {
        return (t_i32)T_PCHECK_STAMP_MALFORMED;
    }
    out->reason.offset = cur + (t_u32)7U;
    out->reason.length = end - out->reason.offset;
    return (t_i32)T_PCHECK_STAMP_OK;
}

/* Parse version, schema, env and mem; returns the position after mem. */
static t_i32 pcheck_stamp_head(const t_u8 *buf, t_u32 *pos, t_u32 end,
                               t_pcheck_stamp_t *out)
{
    t_pcheck_span_t schema;
    pcheck_span_clear(&schema);
    t_assert(schema.length == (t_u32)0U);
    if ((pcheck_stamp_field(buf, pos, end, "version=", (t_u32)8U, &out->version) == T_FALSE) ||
        (pcheck_stamp_field(buf, pos, end, "schema=", (t_u32)7U, &schema) == T_FALSE) ||
        (pcheck_stamp_field(buf, pos, end, "env=", (t_u32)4U, &out->env) == T_FALSE) ||
        (pcheck_stamp_field(buf, pos, end, "mem=", (t_u32)4U, &out->mem) == T_FALSE)) {
        return (t_i32)T_PCHECK_STAMP_MALFORMED;
    }
    if (pcheck_span_is(buf, &schema, "1", (t_u32)1U) == T_TRUE) {
        out->schema = (t_u32)1U;
    } else if (pcheck_span_is(buf, &schema, "2", (t_u32)1U) == T_TRUE) {
        out->schema = (t_u32)2U;
    } else {
        return (t_i32)T_PCHECK_STAMP_MALFORMED;
    }
    return (t_i32)T_PCHECK_STAMP_OK;
}

t_i32 t_pcheck_parse_stamp(const t_u8 *buf, t_u32 len, t_pcheck_stamp_t *out)
{
    t_u32 pos = (t_u32)0U;
    t_u32 end = (t_u32)0U;
    t_pcheck_stamp_status_t bad_arg = T_PCHECK_STAMP_ERR_ARG;
    t_i32 rc;
    if ((buf == NULL) || (out == NULL)) {
        return (t_i32)bad_arg;
    }
    pcheck_stamp_clear(out);
    rc = pcheck_stamp_frame(buf, len, &pos, &end);
    if (rc == (t_i32)T_PCHECK_STAMP_OK) {
        rc = pcheck_stamp_head(buf, &pos, end, out);
    }
    if (rc == (t_i32)T_PCHECK_STAMP_OK) {
        if (out->schema == (t_u32)1U) {
            rc = (pos == end) ? (t_i32)T_PCHECK_STAMP_OK : (t_i32)T_PCHECK_STAMP_MALFORMED;
        } else {
            rc = pcheck_stamp_tail(buf, pos, end, out);
        }
    }
    if (rc != (t_i32)T_PCHECK_STAMP_OK) {
        pcheck_stamp_clear(out);
    }
    t_assert((rc != (t_i32)T_PCHECK_STAMP_OK) || (out->version.length > (t_u32)0U));
    return rc;
}

t_bool t_pcheck_has_safety_comment(const t_u8 *buf, t_u32 len, t_u32 target_line)
{
    t_u32 start_line;
    t_u32 cur_line = (t_u32)1U;
    t_u32 line_start = (t_u32)0U;
    t_u32 i = (t_u32)0U;

    if ((buf == NULL) || (len == (t_u32)0U) || (target_line == (t_u32)0U)) {
        return T_FALSE;
    }
    t_assert(target_line >= (t_u32)1U);
    start_line = (target_line > (t_u32)2U) ? (target_line - (t_u32)2U) : (t_u32)1U;

    while (i <= len) {
        t_bool at_end = (i == len) ? T_TRUE : T_FALSE;
        t_bool is_nl = ((at_end == T_FALSE) && (buf[i] == (t_u8)'\n')) ? T_TRUE : T_FALSE;
        if ((at_end == T_TRUE) || (is_nl == T_TRUE)) {
            if ((cur_line >= start_line) && (cur_line <= target_line)) {
                if (pcheck_contains(buf, line_start, i, "SAFETY:", (t_u32)7U) == T_TRUE) {
                    return T_TRUE;
                }
            }
            if (cur_line >= target_line) {
                return T_FALSE;
            }
            cur_line = cur_line + (t_u32)1U;
            line_start = i + (t_u32)1U;
        }
        ++i;
    }
    return T_FALSE;
}

static t_bool pcheck_find_line_bounds(const t_u8 *buf,
                                      t_u32 len,
                                      t_u32 target_line,
                                      t_u32 *out_start,
                                      t_u32 *out_end)
{
    t_u32 cur_line = (t_u32)1U;
    t_u32 line_start = (t_u32)0U;
    t_u32 i = (t_u32)0U;

    t_assert(out_start != NULL);
    t_assert(out_end != NULL);
    while (i <= len) {
        t_bool at_end = (i == len) ? T_TRUE : T_FALSE;
        t_bool is_nl = ((at_end == T_FALSE) && (buf[i] == (t_u8)'\n')) ? T_TRUE : T_FALSE;
        if ((at_end == T_TRUE) || (is_nl == T_TRUE)) {
            if (cur_line == target_line) {
                *out_start = line_start;
                *out_end = i;
                return T_TRUE;
            }
            cur_line = cur_line + (t_u32)1U;
            line_start = i + (t_u32)1U;
        }
        ++i;
    }
    return T_FALSE;
}

static t_bool pcheck_find_comment_open(const t_u8 *buf,
                                       t_u32 close_idx,
                                       t_u32 *out_open)
{
    t_u32 i = close_idx;
    t_assert(out_open != NULL);
    while (i > (t_u32)0U) {
        --i;
        if ((buf[i] == (t_u8)'/') && (buf[i + (t_u32)1U] == (t_u8)'*')) {
            *out_open = i;
            return T_TRUE;
        }
    }
    return T_FALSE;
}

static t_bool pcheck_only_ws_before_on_line(const t_u8 *buf, t_u32 idx)
{
    t_u32 i = idx;
    t_assert(buf != NULL);
    while (i > (t_u32)0U) {
        t_u8 ch = buf[i - (t_u32)1U];
        if (ch == (t_u8)'\n') {
            return T_TRUE;
        }
        if (pcheck_is_ws(ch) == T_FALSE) {
            return T_FALSE;
        }
        --i;
    }
    return T_TRUE;
}

static t_bool pcheck_has_alnum_in_range(const t_u8 *buf, t_u32 start, t_u32 end)
{
    t_u32 i;
    t_assert(start <= end);
    for (i = start; i < end; ++i) {
        if (pcheck_is_alnum(buf[i]) == T_TRUE) {
            return T_TRUE;
        }
    }
    return T_FALSE;
}

t_bool t_pcheck_has_doc_comment_above(const t_u8 *buf, t_u32 len, t_u32 decl_line)
{
    t_u32 prev_start = (t_u32)0U;
    t_u32 prev_end = (t_u32)0U;
    t_u32 trim_end;
    t_u32 trim_start;
    t_u32 open_idx = (t_u32)0U;

    if ((buf == NULL) || (len == (t_u32)0U) || (decl_line < (t_u32)2U)) {
        return T_FALSE;
    }
    t_assert(decl_line >= (t_u32)2U);
    if (pcheck_find_line_bounds(buf, len, decl_line - (t_u32)1U,
            &prev_start, &prev_end) == T_FALSE) {
        return T_FALSE;
    }
    trim_end = pcheck_trim_end(buf, prev_start, prev_end);
    trim_start = pcheck_skip_ws(buf, prev_start, trim_end);
    if ((trim_end <= trim_start) || ((trim_end - trim_start) < (t_u32)2U)) {
        return T_FALSE;
    }
    if ((buf[trim_start] == (t_u8)'#') ||
        (buf[trim_end - (t_u32)2U] != (t_u8)'*') ||
        (buf[trim_end - (t_u32)1U] != (t_u8)'/')) {
        return T_FALSE;
    }
    if (pcheck_find_comment_open(buf, trim_end - (t_u32)2U, &open_idx) == T_FALSE) {
        return T_FALSE;
    }
    if (pcheck_only_ws_before_on_line(buf, open_idx) == T_FALSE) {
        return T_FALSE;
    }
    if (pcheck_match_at(buf, open_idx, trim_end, "/* @tartarus-file", (t_u32)17U) == T_TRUE) {
        return T_FALSE;
    }
    return pcheck_has_alnum_in_range(buf, open_idx + (t_u32)2U, trim_end - (t_u32)2U);
}

t_u32 t_pcheck_check_pp_line(const t_u8 *line, t_u32 line_len)
{
    t_u32 pos;
    if ((line == NULL) || (line_len == (t_u32)0U)) {
        return (t_u32)T_PCHECK_KIND_NONE;
    }
    t_assert(line_len > (t_u32)0U);
    pos = pcheck_skip_ws(line, (t_u32)0U, line_len);
    if ((pos >= line_len) || (line[pos] != (t_u8)'#')) {
        return (t_u32)T_PCHECK_KIND_NONE;
    }
    pos = pcheck_skip_ws(line, pos + (t_u32)1U, line_len);

    if ((pcheck_match_at(line, pos, line_len, "undef", (t_u32)5U) == T_TRUE) &&
        (pcheck_is_word_end(line, pos + (t_u32)5U, line_len) == T_TRUE)) {
        return (t_u32)T_PCHECK_KIND_UNDEF;
    }
    if ((pcheck_match_at(line, pos, line_len, "pragma", (t_u32)6U) == T_TRUE) &&
        (pcheck_is_word_end(line, pos + (t_u32)6U, line_len) == T_TRUE)) {
        t_u32 arg = pcheck_skip_ws(line, pos + (t_u32)6U, line_len);
        if ((pcheck_match_at(line, arg, line_len, "once", (t_u32)4U) == T_TRUE) &&
            (pcheck_is_word_end(line, arg + (t_u32)4U, line_len) == T_TRUE)) {
            return (t_u32)T_PCHECK_KIND_PRAGMA_ONCE;
        }
        if ((pcheck_match_at(line, arg, line_len, "pack", (t_u32)4U) == T_TRUE) &&
            ((pcheck_is_word_end(line, arg + (t_u32)4U, line_len) == T_TRUE) ||
             (((arg + (t_u32)4U) < line_len) &&
              (line[arg + (t_u32)4U] == (t_u8)'(')))) {
            return (t_u32)T_PCHECK_KIND_PRAGMA_PACK;
        }
    }
    return (t_u32)T_PCHECK_KIND_NONE;
}

static t_bool pcheck_scan_block_comments(const t_u8 *buf,
                                         t_u32 start,
                                         t_u32 end,
                                         t_bool in_comment)
{
    t_bool state = in_comment;
    t_u32 i = start;
    t_assert(start <= end);
    while (i < end) {
        if (state == T_TRUE) {
            if ((buf[i] == (t_u8)'*') && ((i + (t_u32)1U) < end) &&
                (buf[i + (t_u32)1U] == (t_u8)'/')) {
                state = T_FALSE;
                i = i + (t_u32)2U;
            } else {
                i = i + (t_u32)1U;
            }
        } else if ((buf[i] == (t_u8)'/') && ((i + (t_u32)1U) < end) &&
                   (buf[i + (t_u32)1U] == (t_u8)'*')) {
            state = T_TRUE;
            i = i + (t_u32)2U;
        } else {
            i = i + (t_u32)1U;
        }
    }
    return state;
}

typedef struct pcheck_hdr_seen_s {
    t_bool has_ifndef;
    t_bool has_define;
    t_bool has_endif;
    t_bool has_cplusplus;
    t_bool has_extern_c;
} pcheck_hdr_seen_t;

static void pcheck_scan_header_line(const t_u8 *buf,
                                    t_u32 line_start,
                                    t_u32 line_end,
                                    pcheck_hdr_seen_t *hdr)
{
    t_assert(hdr != NULL);
    if (pcheck_contains(buf, line_start, line_end, "#ifndef", (t_u32)7U) == T_TRUE) {
        hdr->has_ifndef = T_TRUE;
    }
    if (pcheck_contains(buf, line_start, line_end, "#define", (t_u32)7U) == T_TRUE) {
        hdr->has_define = T_TRUE;
    }
    if (pcheck_contains(buf, line_start, line_end, "#endif", (t_u32)6U) == T_TRUE) {
        hdr->has_endif = T_TRUE;
    }
    if (pcheck_contains(buf, line_start, line_end, "__cplusplus", (t_u32)11U) == T_TRUE) {
        hdr->has_cplusplus = T_TRUE;
    }
    if (pcheck_contains(buf, line_start, line_end, "extern \"C\"", (t_u32)10U) == T_TRUE) {
        hdr->has_extern_c = T_TRUE;
    }
}

static t_bool pcheck_scan_single_line(const t_u8 *buf,
                                      t_u32 line_start,
                                      t_u32 raw_end,
                                      t_u32 line_no,
                                      t_bool in_comment,
                                      pcheck_out_t *out)
{
    t_u32 line_end = raw_end;
    t_u32 line_len;
    t_assert(line_start <= raw_end);
    if ((line_end > line_start) && (buf[line_end - (t_u32)1U] == (t_u8)'\r')) {
        line_end = line_end - (t_u32)1U;
    }
    line_len = line_end - line_start;
    out->summary->total_lines = line_no;

    if (line_len > (t_u32)T_PCHECK_MAX_LINE_LEN) {
        pcheck_record(out, T_PCHECK_KIND_LINE_LEN, line_no,
            (t_u32)T_PCHECK_MAX_LINE_LEN + (t_u32)1U, line_len);
    }
    if ((in_comment == T_FALSE) && (line_len > (t_u32)0U)) {
        t_u32 pp_kind = t_pcheck_check_pp_line(&buf[line_start], line_len);
        if (pp_kind != (t_u32)T_PCHECK_KIND_NONE) {
            pcheck_record(out, (t_pcheck_kind_t)pp_kind, line_no, (t_u32)1U, (t_u32)0U);
        }
    }
    return pcheck_scan_block_comments(buf, line_start, line_end, in_comment);
}

static void pcheck_finalize_header(const pcheck_hdr_seen_t *hdr, pcheck_out_t *out)
{
    if ((hdr->has_ifndef == T_FALSE) || (hdr->has_define == T_FALSE) ||
        (hdr->has_endif == T_FALSE)) {
        pcheck_record(out, T_PCHECK_KIND_HEADER_GUARD, (t_u32)1U, (t_u32)1U, (t_u32)0U);
    }
    if ((hdr->has_cplusplus == T_FALSE) || (hdr->has_extern_c == T_FALSE)) {
        pcheck_record(out, T_PCHECK_KIND_HEADER_EXTERN_C, (t_u32)1U, (t_u32)1U, (t_u32)0U);
    }
}

t_i32 t_pcheck_scan_file(const t_u8 *buf,
                         t_u32 len,
                         t_bool is_header,
                         t_pcheck_finding_t *findings,
                         t_u32 max_findings,
                         t_pcheck_summary_t *out_summary)
{
    t_pcheck_status_t status = T_PCHECK_OK;
    t_u32 line_no = (t_u32)1U;
    t_u32 line_start = (t_u32)0U;
    t_u32 i = (t_u32)0U;
    t_bool in_comment = T_FALSE;
    pcheck_hdr_seen_t hdr;
    pcheck_out_t out;

    if ((out_summary == NULL) || ((buf == NULL) && (len > (t_u32)0U)) ||
        ((findings == NULL) && (max_findings > (t_u32)0U))) {
        return (t_i32)T_PCHECK_ERR_ARG;
    }
    t_assert(out_summary != NULL);

    hdr.has_ifndef = T_FALSE;
    hdr.has_define = T_FALSE;
    hdr.has_endif = T_FALSE;
    hdr.has_cplusplus = T_FALSE;
    hdr.has_extern_c = T_FALSE;

    out.findings = findings;
    out.max_findings = max_findings;
    out.summary = out_summary;
    out_summary->total_lines = (t_u32)0U;
    out_summary->finding_count = (t_u32)0U;
    out_summary->dropped_findings = (t_u32)0U;
    out_summary->has_provenance_stamp = t_pcheck_has_provenance_stamp(buf, len);

    if (out_summary->has_provenance_stamp == T_FALSE) {
        pcheck_record(&out, T_PCHECK_KIND_PROVENANCE_STAMP,
            (t_u32)1U, (t_u32)1U, (t_u32)0U);
    }

    while (i <= len) {
        if ((i == len) || (buf[i] == (t_u8)'\n')) {
            if ((in_comment == T_FALSE) && (is_header == T_TRUE) && (i > line_start)) {
                pcheck_scan_header_line(buf, line_start, i, &hdr);
            }
            in_comment = pcheck_scan_single_line(buf, line_start, i, line_no, in_comment, &out);
            line_no = line_no + (t_u32)1U;
            line_start = i + (t_u32)1U;
        }
        ++i;
    }

    if (is_header == T_TRUE) {
        pcheck_finalize_header(&hdr, &out);
    }

    return (t_i32)status;
}
