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

/* Compare at each candidate start whose whole pattern fits in the input. */
static t_bool pcheck_match_range(const t_u8 *buf,
                                  t_u32 start,
                                  t_u32 last,
                                  const char *pat,
                                  t_u32 pat_len)
{
    t_u32 pos;
    t_assert(start <= last);
    for (pos = start; pos <= last; ++pos) {
        t_u32 i = (t_u32)0U;
        while ((i < pat_len) && (buf[pos + i] == (t_u8)pat[i])) {
            ++i;
        }
        if (i == pat_len) {
            return T_TRUE;
        }
    }
    return T_FALSE;
}

static t_bool pcheck_match_at(const t_u8 *buf,
                              t_u32 start,
                              t_u32 limit,
                              const char *pat,
                              t_u32 pat_len)
{
    if ((buf == NULL) || (start > limit) || ((limit - start) < pat_len)) {
        return T_FALSE;
    }
    return pcheck_match_range(buf, start, start, pat, pat_len);
}

static t_bool pcheck_contains(const t_u8 *buf,
                              t_u32 start,
                              t_u32 end,
                              const char *pat,
                              t_u32 pat_len)
{
    if ((buf == NULL) || (start > end) || (pat_len == (t_u32)0U) || ((end - start) < pat_len)) {
        return T_FALSE;
    }
    return pcheck_match_range(buf, start, end - pat_len, pat, pat_len);
}

/* A blank of a line's end: also the carriage return of a Windows line end. */
static t_bool pcheck_is_blank(t_u8 ch)
{
    return ((pcheck_is_ws(ch) == T_TRUE) || (ch == (t_u8)'\r')) ? T_TRUE : T_FALSE;
}

static t_u32 pcheck_trim_end(const t_u8 *buf, t_u32 start, t_u32 end)
{
    t_u32 cur = end;
    t_assert(start <= end);
    while (cur > start) {
        t_u8 ch = buf[cur - (t_u32)1U];
        if (pcheck_is_blank(ch) == T_TRUE) {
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

/* Length of the stamp prefix "/" "* @tartarus-file ". */
enum { PCHECK_STAMP_PREFIX_LEN = 18 };

static void pcheck_stamp_clear(t_pcheck_stamp_t *out)
{
    static const t_pcheck_stamp_t empty = {
        0U, (t_u32)T_PCHECK_STAMP_KIND_NONE,
        {0U, 0U}, {0U, 0U}, {0U, 0U}, {0U, 0U}, {0U, 0U}, {0U, 0U}
    };
    t_pcheck_stamp_kind_t none = T_PCHECK_STAMP_KIND_NONE;
    t_assert(out != NULL);
    *out = empty;
    out->kind = (t_u32)none;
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
    static const char keys[4][9] = {"version=", "schema=", "env=", "mem="};
    static const t_u32 lengths[4] = {8U, 7U, 4U, 4U};
    t_pcheck_span_t fields[4] = {{0U, 0U}, {0U, 0U}, {0U, 0U}, {0U, 0U}};
    t_u32 i;

    t_assert(out != NULL);
    for (i = (t_u32)0U; i < (t_u32)4U; ++i) {
        if (pcheck_stamp_field(buf, pos, end, keys[i], lengths[i], &fields[i]) == T_FALSE) {
            return (t_i32)T_PCHECK_STAMP_MALFORMED;
        }
    }
    if (fields[1].length != (t_u32)1U) {
        return (t_i32)T_PCHECK_STAMP_MALFORMED;
    }
    switch (buf[fields[1].offset]) {
    case (t_u8)'1':
        out->schema = (t_u32)1U;
        break;
    case (t_u8)'2':
        out->schema = (t_u32)2U;
        break;
    default:
        return (t_i32)T_PCHECK_STAMP_MALFORMED;
    }
    out->version = fields[0];
    out->env = fields[2];
    out->mem = fields[3];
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

t_bool t_pcheck_has_provenance_stamp(const t_u8 *buf, t_u32 len)
{
    t_pcheck_stamp_t stamp;
    const t_i32 st = t_pcheck_parse_stamp(buf, len, &stamp);

    return ((st == (t_i32)T_PCHECK_STAMP_OK) && (stamp.schema == (t_u32)1U)) ? T_TRUE : T_FALSE;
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
        if ((i == len) || (buf[i] == (t_u8)'\n')) {
            if ((cur_line >= start_line) && (cur_line <= target_line)) {
                if (pcheck_contains(buf, line_start, i, "SAFETY:", (t_u32)7U) == T_TRUE) {
                    return T_TRUE;
                }
            }
            /* At the end of the text i may be the largest t_u32: no step past it. */
            if ((i == len) || (cur_line >= target_line)) {
                return T_FALSE;
            }
            cur_line = cur_line + (t_u32)1U;
            line_start = i + (t_u32)1U;
        }
        ++i;
    }
    return T_FALSE;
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

/*
 * The one reader of C text in this core. It gives the characters that C sees
 * after translation phases 2 and 3: a joined line end (backslash, new-line) is
 * gone, a comment is one space, and the text of a literal is marked. Every
 * search for a word or a directive goes through it (CP 9.13j).
 */
typedef struct pcheck_reader_s {
    const t_u8 *buf;
    t_u32 len;
    t_u32 next;     /* the first byte not read yet */
    t_u32 line;      /* its line, from 1 */
    t_u32 ch_line;   /* the line of ch */
    t_u8 ch;         /* the last character */
    t_u8 held;       /* a character that the next byte explains, or 0 */
    t_u8 quote;      /* the end of the open literal, or 0 */
    t_u8 comment;    /* the second character of the open comment, or 0 */
    t_u8 last;       /* the byte before, in a comment */
    t_u8 run;        /* what ch goes on with: PCHECK_RUN_* */
    t_bool literal;  /* ch is text of a literal, or its end */
    t_bool escaped;  /* the character before was a backslash that escapes */
} pcheck_reader_t;

enum { PCHECK_RUN_NONE = 0, PCHECK_RUN_WORD = 1, PCHECK_RUN_NUMBER = 2 };

static t_bool pcheck_is_ident(t_u8 ch)
{
    return ((pcheck_is_alnum(ch) == T_TRUE) || (ch == (t_u8)'_')) ? T_TRUE : T_FALSE;
}

/* Length of a joined line end at the next byte, or 0. */
static t_u32 pcheck_join_len(const pcheck_reader_t *r)
{
    t_u32 left;

    t_assert(r->next <= r->len);
    left = r->len - r->next;
    if ((left < (t_u32)2U) || (r->buf[r->next] != (t_u8)'\\')) {
        return (t_u32)0U;
    }
    if (r->buf[r->next + (t_u32)1U] == (t_u8)'\n') {
        return (t_u32)2U;
    }
    return ((left > (t_u32)2U) && (r->buf[r->next + (t_u32)1U] == (t_u8)'\r') &&
            (r->buf[r->next + (t_u32)2U] == (t_u8)'\n')) ? (t_u32)3U : (t_u32)0U;
}

/* A number may hold a dot, and since C23 a quote between two digits. */
static t_u8 pcheck_next_run(t_u8 run, t_u8 ch)
{
    t_u8 next = (t_u8)PCHECK_RUN_NONE;

    t_assert(run <= (t_u8)PCHECK_RUN_NUMBER);
    if (pcheck_is_ident(ch) == T_TRUE) {
        next = run;
        if (run == (t_u8)PCHECK_RUN_NONE) {
            next = ((ch >= (t_u8)'0') && (ch <= (t_u8)'9')) ? (t_u8)PCHECK_RUN_NUMBER
                                                             : (t_u8)PCHECK_RUN_WORD;
        }
    } else if ((run == (t_u8)PCHECK_RUN_NUMBER) &&
               ((ch == (t_u8)'.') || (ch == (t_u8)'\''))) {
        next = run;
    } else {
        /* Any other character ends a word or number. */
    }
    return next;
}

/* A byte of the open comment: T_TRUE when the comment ends with it. */
static t_bool pcheck_read_comment(pcheck_reader_t *r, t_u8 byte)
{
    t_bool ends = (r->comment == (t_u8)'*')
                      ? (((r->last == (t_u8)'*') && (byte == (t_u8)'/')) ? T_TRUE : T_FALSE)
                      : ((byte == (t_u8)'\n') ? T_TRUE : T_FALSE);

    t_assert((r->comment == (t_u8)'*') || (r->comment == (t_u8)'/'));
    r->last = byte;
    if (ends == T_TRUE) {
        r->ch = (r->comment == (t_u8)'*') ? (t_u8)' ' : byte;
        r->comment = (t_u8)0U;
        r->run = (t_u8)PCHECK_RUN_NONE;
    }
    return ends;
}

/* The next byte explains the held character: T_TRUE when it is one itself. */
static t_bool pcheck_release(pcheck_reader_t *r, t_u8 byte)
{
    r->ch = r->held;
    r->held = (t_u8)0U;
    t_assert((r->ch == (t_u8)'/') || (r->ch == (t_u8)'\''));
    if ((r->ch == (t_u8)'/') && ((byte == (t_u8)'*') || (byte == (t_u8)'/'))) {
        r->next = r->next + (t_u32)1U;
        r->comment = byte;
        r->last = (t_u8)0U;
        return T_FALSE;
    }
    if ((r->ch == (t_u8)'\'') && (pcheck_is_ident(byte) == T_FALSE)) {
        r->quote = r->ch;
    }
    r->run = pcheck_next_run(r->run, r->ch);
    return T_TRUE;
}

/* A byte of the open literal. */
static void pcheck_read_literal(pcheck_reader_t *r, t_u8 byte)
{
    t_assert(r->quote != (t_u8)0U);
    if (r->escaped == T_TRUE) {
        r->escaped = T_FALSE;
    } else if (byte == r->quote) {
        r->quote = (t_u8)0U;
    } else {
        r->escaped = ((byte == (t_u8)'\\') && (r->quote != (t_u8)'>')) ? T_TRUE : T_FALSE;
    }
    r->ch = byte;
    r->literal = T_TRUE;
    r->run = (t_u8)PCHECK_RUN_NONE;
}

/*
 * Read one byte or one joined line end; past the end, read a new-line. T_TRUE
 * when a character is complete: it is then in ch.
 */
static t_bool pcheck_read(pcheck_reader_t *r)
{
    t_u32 join = pcheck_join_len(r);
    t_u8 byte = (r->next < r->len) ? r->buf[r->next] : (t_u8)'\n';

    t_assert(r->next <= r->len);
    if (join > (t_u32)0U) {
        r->next = r->next + join;
        r->line = r->line + (t_u32)1U;
        return T_FALSE;
    }
    r->literal = T_FALSE;
    if (r->held != (t_u8)0U) {
        return pcheck_release(r, byte);
    }
    r->ch_line = r->line;
    if (r->next < r->len) {
        r->next = r->next + (t_u32)1U;
        if (byte == (t_u8)'\n') {
            r->line = r->line + (t_u32)1U;
        }
    }
    if (r->comment != (t_u8)0U) {
        return pcheck_read_comment(r, byte);
    }
    if ((r->quote != (t_u8)0U) && (byte != (t_u8)'\n')) {
        pcheck_read_literal(r, byte);
        return T_TRUE;
    }
    r->quote = (t_u8)0U;
    r->escaped = T_FALSE;
    if ((byte == (t_u8)'/') || ((byte == (t_u8)'\'') && (r->run == (t_u8)PCHECK_RUN_NUMBER))) {
        r->held = byte;
        return T_FALSE;
    }
    if ((byte == (t_u8)'"') || (byte == (t_u8)'\'')) {
        r->quote = byte;
    }
    r->run = pcheck_next_run(r->run, byte);
    r->ch = byte;
    return T_TRUE;
}

/* Start to read buf[0..len). */
static void pcheck_open_reader(pcheck_reader_t *r, const t_u8 *buf, t_u32 len)
{
    t_assert(buf != NULL);
    r->buf = buf;
    r->len = len;
    r->next = (t_u32)0U;
    r->line = (t_u32)1U;
    r->ch_line = (t_u32)1U;
    r->ch = (t_u8)0U;
    r->held = (t_u8)0U;
    r->quote = (t_u8)0U;
    r->comment = (t_u8)0U;
    r->last = (t_u8)0U;
    r->run = (t_u8)PCHECK_RUN_NONE;
    r->literal = T_FALSE;
    r->escaped = T_FALSE;
}

/* T_TRUE for the text buf[start..end) of a comment that documents: it is not a
 * stamp, and it holds a letter or a digit. */
static t_bool pcheck_documents(const t_u8 *buf, t_u32 start, t_u32 end)
{
    t_assert(start <= end);
    return ((pcheck_match_at(buf, start, end, " @tartarus-file", (t_u32)15U) == T_FALSE) &&
            (pcheck_has_alnum_in_range(buf, start, end) == T_TRUE)) ? T_TRUE : T_FALSE;
}

/* What the search for a comment above a line remembers. */
typedef struct pcheck_above_s {
    t_u32 text;     /* where the text of the open comment begins */
    t_bool fresh;   /* only blanks on this line so far */
    t_bool found;   /* a comment that documents, then only blanks */
} pcheck_above_t;

/* Take a character outside comments. */
static void pcheck_pass(pcheck_above_t *a, const pcheck_reader_t *r)
{
    if ((r->literal == T_FALSE) && (r->ch == (t_u8)'\n')) {
        a->fresh = T_TRUE;
    } else if ((r->literal == T_TRUE) || (pcheck_is_blank(r->ch) == T_FALSE)) {
        a->found = T_FALSE;
        a->fresh = T_FALSE;
    } else {
        /* A blank changes nothing. */
    }
    t_assert((a->fresh == T_TRUE) || (r->ch != (t_u8)'\n') || (r->literal == T_TRUE));
}

t_bool t_pcheck_has_doc_comment_above(const t_u8 *buf, t_u32 len, t_u32 decl_line)
{
    pcheck_reader_t r;
    pcheck_above_t a = {0U, T_TRUE, T_FALSE};
    t_u32 found_line = (t_u32)0U; /* the line on which the comment ends */

    if ((buf == NULL) || (len == (t_u32)0U) || (decl_line < (t_u32)2U)) {
        return T_FALSE;
    }
    pcheck_open_reader(&r, buf, len);
    while ((r.line < decl_line) && (r.next < len)) {
        const t_u8 open = r.comment;
        const t_bool whole = pcheck_read(&r);

        if ((open == (t_u8)0U) && (r.comment != (t_u8)0U)) {
            a.text = r.next;
            a.found = T_FALSE;
        } else if ((open == (t_u8)'*') && (r.comment == (t_u8)0U)) {
            t_assert(r.next >= (a.text + (t_u32)2U));
            a.found = (a.fresh == T_TRUE) ? pcheck_documents(buf, a.text, r.next - (t_u32)2U)
                                          : T_FALSE;
            a.fresh = T_FALSE;
            found_line = r.line;
        } else if ((whole == T_TRUE) && (r.comment == (t_u8)0U)) {
            pcheck_pass(&a, &r);
        } else {
            /* The text of a comment, or a character that the next byte explains. */
        }
    }
    t_assert(r.next <= len);
    return ((a.found == T_TRUE) && (r.line == decl_line) &&
            (found_line == (decl_line - (t_u32)1U))) ? T_TRUE : T_FALSE;
}

/* The words this core looks for. The first three make a header guard. */
enum {
    PCHECK_IFNDEF,
    PCHECK_DEFINE,
    PCHECK_ENDIF,
    PCHECK_UNDEF,
    PCHECK_PRAGMA,
    PCHECK_INCLUDE,
    PCHECK_ONCE,
    PCHECK_PACK,
    PCHECK_EXTERN,
    PCHECK_OTHER
};

/* Bytes kept of a word: one more than the longest word above needs. */
enum { PCHECK_WORD_CAP = 8 };

/* What the next word of a directive is. */
enum { PCHECK_AT_CODE, PCHECK_AT_HASH, PCHECK_AT_PRAGMA, PCHECK_AT_INCLUDE };

/* What a scan remembers between two characters. */
typedef struct pcheck_scan_s {
    t_u8 word[PCHECK_WORD_CAP]; /* the open word, cut to its first bytes */
    t_u32 word_len;             /* 0: no word is open */
    t_u32 word_line;
    t_u32 at;                   /* PCHECK_AT_* */
    t_u32 hash_line;            /* the line of the last directive's '#' */
    t_u32 linkage;              /* how many parts of extern "C" were read */
    t_u32 extern_c_line;        /* the line of the first extern "C", or 0 */
    t_bool fresh;               /* only blanks and comments on this line */
    t_bool spaced;              /* a blank followed the '#' */
} pcheck_scan_t;

/* Start to scan buf[0..len). */
static void pcheck_open(pcheck_reader_t *r, pcheck_scan_t *s, const t_u8 *buf, t_u32 len)
{
    t_u32 i;

    t_assert(buf != NULL);
    pcheck_open_reader(r, buf, len);
    for (i = (t_u32)0U; i < (t_u32)PCHECK_WORD_CAP; ++i) {
        s->word[i] = (t_u8)0U;
    }
    s->word_len = (t_u32)0U;
    s->word_line = (t_u32)0U;
    s->at = (t_u32)PCHECK_AT_CODE;
    s->hash_line = (t_u32)0U;
    s->linkage = (t_u32)0U;
    s->extern_c_line = (t_u32)0U;
    s->fresh = T_TRUE;
    s->spaced = T_FALSE;
}

/* The open word has ended: which one it is. */
static t_u32 pcheck_close_word(pcheck_scan_t *s)
{
    static const char names[PCHECK_OTHER][PCHECK_WORD_CAP] = {
        "ifndef", "define", "endif", "undef", "pragma", "include", "once", "pack", "extern"
    };
    t_u32 name = (t_u32)PCHECK_OTHER;
    t_u32 i;

    t_assert(s->word_len > (t_u32)0U);
    for (i = (t_u32)0U; i < (t_u32)PCHECK_OTHER; ++i) {
        if (pcheck_match_at(s->word, (t_u32)0U, (t_u32)PCHECK_WORD_CAP, names[i],
                (t_u32)PCHECK_WORD_CAP) == T_TRUE) {
            name = i;
        }
    }
    for (i = (t_u32)0U; i < (t_u32)PCHECK_WORD_CAP; ++i) {
        s->word[i] = (t_u8)0U;
    }
    s->word_len = (t_u32)0U;
    return name;
}

/*
 * A word of a directive or of code. Return the directive that it completes:
 * its word, or the word after pragma. The words of a header guard follow the
 * '#' at once, or they do not count.
 */
static t_u32 pcheck_take_word(pcheck_scan_t *s, t_u32 name)
{
    t_u32 at = s->at;
    t_u32 found = (t_u32)PCHECK_OTHER;

    t_assert(name <= (t_u32)PCHECK_OTHER);
    s->at = (t_u32)PCHECK_AT_CODE;
    s->linkage = (name == (t_u32)PCHECK_EXTERN) ? (t_u32)1U : (t_u32)0U;
    if (at == (t_u32)PCHECK_AT_HASH) {
        if (name == (t_u32)PCHECK_PRAGMA) {
            s->at = (t_u32)PCHECK_AT_PRAGMA;
        } else if (name == (t_u32)PCHECK_INCLUDE) {
            s->at = (t_u32)PCHECK_AT_INCLUDE;
        } else if ((name == (t_u32)PCHECK_UNDEF) ||
                   ((name < (t_u32)PCHECK_UNDEF) && (s->spaced == T_FALSE))) {
            found = name;
        } else {
            /* A directive that no check asks for. */
        }
    } else if ((at == (t_u32)PCHECK_AT_PRAGMA) &&
               ((name == (t_u32)PCHECK_ONCE) || (name == (t_u32)PCHECK_PACK))) {
        found = name;
    } else {
        /* A word of code. */
    }
    return found;
}

/* A character that is no part of a word. */
static void pcheck_take_mark(pcheck_scan_t *s, pcheck_reader_t *r)
{
    static const t_u8 linkage[4] = {(t_u8)0U, (t_u8)'"', (t_u8)'C', (t_u8)'"'};
    const t_u8 ch = r->ch;
    const t_bool blank = ((r->literal == T_FALSE) &&
                          ((pcheck_is_ws(ch) == T_TRUE) || (ch == (t_u8)'\n') ||
                           (ch == (t_u8)'\r') || (ch == (t_u8)'\v') || (ch == (t_u8)'\f')))
                             ? T_TRUE : T_FALSE;

    t_assert(s->linkage < (t_u32)4U);
    if ((s->linkage > (t_u32)0U) && (ch == linkage[s->linkage])) {
        if ((s->linkage == (t_u32)3U) && (s->extern_c_line == (t_u32)0U)) {
            s->extern_c_line = s->word_line;
        }
        s->linkage = (s->linkage + (t_u32)1U) % (t_u32)4U;
    } else if ((blank == T_FALSE) || (s->linkage != (t_u32)1U)) {
        s->linkage = (t_u32)0U;
    } else {
        /* extern, then a blank: the string may follow. */
    }
    if (blank == T_TRUE) {
        s->spaced = T_TRUE;
        if (ch == (t_u8)'\n') {
            s->fresh = T_TRUE;
            s->at = (t_u32)PCHECK_AT_CODE;
        }
    } else {
        if ((ch == (t_u8)'<') && (s->at == (t_u32)PCHECK_AT_INCLUDE)) {
            r->quote = (t_u8)'>'; /* a header name holds no comment */
        }
        s->at = (t_u32)PCHECK_AT_CODE;
        if ((ch == (t_u8)'#') && (s->fresh == T_TRUE)) {
            s->at = (t_u32)PCHECK_AT_HASH;
            s->hash_line = r->ch_line;
            s->spaced = T_FALSE;
        }
        s->fresh = T_FALSE;
    }
}

/*
 * Read on by one byte. T_TRUE while there is text, *found is then the
 * directive that ended here, or PCHECK_OTHER.
 */
static t_bool pcheck_scan(pcheck_scan_t *s, pcheck_reader_t *r, t_u32 *found)
{
    const t_bool more = ((r->next < r->len) || (r->held != (t_u8)0U)) ? T_TRUE : T_FALSE;

    t_assert(found != NULL);
    *found = (t_u32)PCHECK_OTHER;
    if (pcheck_read(r) == T_FALSE) {
        return more;
    }
    if ((r->literal == T_FALSE) && (pcheck_is_ident(r->ch) == T_TRUE)) {
        if (s->word_len == (t_u32)0U) {
            s->word_line = r->ch_line;
            s->fresh = T_FALSE;
        }
        if (s->word_len < (t_u32)PCHECK_WORD_CAP) {
            s->word[s->word_len] = r->ch;
            s->word_len = s->word_len + (t_u32)1U;
        }
        return more;
    }
    if (s->word_len > (t_u32)0U) {
        *found = pcheck_take_word(s, pcheck_close_word(s));
    }
    pcheck_take_mark(s, r);
    return more;
}

/* The finding that a directive gives, or none. */
static t_pcheck_kind_t pcheck_directive_kind(t_u32 name)
{
    t_pcheck_kind_t kind = T_PCHECK_KIND_NONE;

    t_assert(name <= (t_u32)PCHECK_OTHER);
    if (name == (t_u32)PCHECK_UNDEF) {
        kind = T_PCHECK_KIND_UNDEF;
    } else if (name == (t_u32)PCHECK_ONCE) {
        kind = T_PCHECK_KIND_PRAGMA_ONCE;
    } else if (name == (t_u32)PCHECK_PACK) {
        kind = T_PCHECK_KIND_PRAGMA_PACK;
    } else {
        /* Allowed here. */
    }
    return kind;
}

t_u32 t_pcheck_check_pp_line(const t_u8 *line, t_u32 line_len)
{
    pcheck_reader_t r;
    pcheck_scan_t s;
    t_pcheck_kind_t kind = T_PCHECK_KIND_NONE;
    t_bool more = T_TRUE;

    if ((line == NULL) || (line_len == (t_u32)0U)) {
        return (t_u32)kind;
    }
    t_assert(line_len > (t_u32)0U);
    pcheck_open(&r, &s, line, line_len);
    while ((more == T_TRUE) && (kind == T_PCHECK_KIND_NONE)) {
        t_u32 found;

        more = pcheck_scan(&s, &r, &found);
        kind = pcheck_directive_kind(found);
    }
    return (t_u32)kind;
}

/* Record a line of n bytes, a carriage return at its end included. */
static void pcheck_check_line(const t_u8 *start, t_u32 n, t_u32 line, pcheck_out_t *out)
{
    t_u32 columns = n;

    if ((n > (t_u32)0U) && (start[n - (t_u32)1U] == (t_u8)'\r')) {
        --columns;
    }
    if (columns > (t_u32)T_PCHECK_MAX_LINE_LEN) {
        pcheck_record(out, T_PCHECK_KIND_LINE_LEN, line,
            (t_u32)T_PCHECK_MAX_LINE_LEN + (t_u32)1U, columns);
    }
    t_assert(columns <= n);
}

/*
 * Record the long lines and the forbidden directives in the order of the text,
 * then what the header lacks or must not have.
 */
static void pcheck_check_text(const t_u8 *buf, t_u32 len, t_bool is_header, pcheck_out_t *out)
{
    t_bool guards[PCHECK_UNDEF] = {T_FALSE, T_FALSE, T_FALSE};
    pcheck_reader_t r;
    pcheck_scan_t s;
    t_u32 start = (t_u32)0U; /* where the line of the next byte begins */
    t_bool more = T_TRUE;

    t_assert(out != NULL);
    pcheck_open(&r, &s, buf, len);
    while (more == T_TRUE) {
        const t_u32 line = r.line;
        t_u32 found;
        t_pcheck_kind_t kind;

        more = pcheck_scan(&s, &r, &found);
        kind = pcheck_directive_kind(found);
        if (kind != T_PCHECK_KIND_NONE) {
            pcheck_record(out, kind, s.hash_line, (t_u32)1U, (t_u32)0U);
        }
        if (found < (t_u32)PCHECK_UNDEF) {
            guards[found] = T_TRUE;
        }
        if (r.line != line) {
            pcheck_check_line(&buf[start], (r.next - start) - (t_u32)1U, line, out);
            start = r.next;
        }
    }
    if (start < len) {
        pcheck_check_line(&buf[start], len - start, r.line, out);
    }
    out->summary->total_lines = r.line;
    if ((is_header == T_TRUE) &&
        ((guards[PCHECK_IFNDEF] == T_FALSE) || (guards[PCHECK_DEFINE] == T_FALSE) ||
         (guards[PCHECK_ENDIF] == T_FALSE))) {
        pcheck_record(out, T_PCHECK_KIND_HEADER_GUARD, (t_u32)1U, (t_u32)1U, (t_u32)0U);
    }
    if ((is_header == T_TRUE) && (s.extern_c_line != (t_u32)0U)) {
        pcheck_record(out, T_PCHECK_KIND_HEADER_EXTERN_C, s.extern_c_line,
            (t_u32)1U, (t_u32)0U);
    }
}

t_i32 t_pcheck_scan_file(const t_u8 *buf,
                         t_u32 len,
                         t_bool is_header,
                         t_pcheck_finding_t *findings,
                         t_u32 max_findings,
                         t_pcheck_summary_t *out_summary)
{
    static const t_u8 no_text = 0U; /* what a NULL buffer of no bytes points to */
    t_pcheck_status_t status = T_PCHECK_OK;
    pcheck_out_t out;

    if ((out_summary == NULL) || ((buf == NULL) && (len > (t_u32)0U)) ||
        ((findings == NULL) && (max_findings > (t_u32)0U))) {
        return (t_i32)T_PCHECK_ERR_ARG;
    }
    t_assert(out_summary != NULL);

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

    pcheck_check_text((buf == NULL) ? &no_text : buf, len, is_header, &out);

    return (t_i32)status;
}

/* First and last of a range of characters. */
typedef struct pcheck_range_s {
    t_u32 first;
    t_u32 last;
} pcheck_range_t;

/* First bytes that UTF-8 treats alike, the second bytes they allow, and how
 * many bytes follow the first (The Unicode Standard, table 3-7). */
typedef struct pcheck_form_s {
    t_u32 first;
    t_u32 last;
    t_u32 low;
    t_u32 high;
    t_u32 more;
} pcheck_form_t;

enum { PCHECK_HIDDEN_RANGES = 20, PCHECK_FORMS = 8 };

/* The last code point, and what pcheck_char_at answers for bytes that are none. */
static const t_u32 pcheck_last_char = 0x10FFFFU;
static const t_u32 pcheck_no_char = 0xFFFFFFFFU;

/*
 * The character that begins at buf[pos], or pcheck_no_char. *size is the number
 * of its bytes, or of the bytes that could still have become a character.
 */
static t_u32 pcheck_char_at(const t_u8 *buf, t_u32 len, t_u32 pos, t_u32 *size)
{
    static const pcheck_form_t forms[PCHECK_FORMS] = {
        {0xC2U, 0xDFU, 0x80U, 0xBFU, 1U}, {0xE0U, 0xE0U, 0xA0U, 0xBFU, 2U},
        {0xE1U, 0xECU, 0x80U, 0xBFU, 2U}, {0xEDU, 0xEDU, 0x80U, 0x9FU, 2U},
        {0xEEU, 0xEFU, 0x80U, 0xBFU, 2U}, {0xF0U, 0xF0U, 0x90U, 0xBFU, 3U},
        {0xF1U, 0xF3U, 0x80U, 0xBFU, 3U}, {0xF4U, 0xF4U, 0x80U, 0x8FU, 3U}
    };
    const t_u32 lead = (t_u32)buf[pos];
    t_u32 form = (t_u32)0U;
    t_u32 low;
    t_u32 high;
    t_u32 point;
    t_u32 i;

    t_assert(pos < len);
    *size = (t_u32)1U;
    if (lead < 0x80U) {
        return lead;
    }
    while ((form < (t_u32)PCHECK_FORMS) &&
           ((lead < forms[form].first) || (lead > forms[form].last))) {
        ++form;
    }
    if (form == (t_u32)PCHECK_FORMS) {
        return pcheck_no_char;
    }
    low = forms[form].low;
    high = forms[form].high;
    point = lead & (0x3FU >> forms[form].more);
    for (i = (t_u32)1U; i <= forms[form].more; ++i) {
        t_u32 next;

        *size = i;
        if ((len - pos) <= i) {
            return pcheck_no_char;
        }
        next = (t_u32)buf[pos + i];
        if ((next < low) || (next > high)) {
            return pcheck_no_char;
        }
        point = (point << 6U) | (next & 0x3FU);
        low = 0x80U;
        high = 0xBFU;
    }
    *size = forms[form].more + (t_u32)1U;
    return point;
}

/*
 * T_TRUE iff the character shows as nothing, or makes an editor or a terminal
 * show other text in another order or place: the controls but the tab and the
 * line feed, the line separators, and the Unicode properties Bidi_Control and
 * Default_Ignorable_Code_Point, with the marks of an annotation (U+FFF9).
 */
static t_bool pcheck_is_hidden(t_u32 point)
{
    /* In order, for a search by halves: the first range that does not end before
     * the character decides. */
    static const pcheck_range_t hidden[PCHECK_HIDDEN_RANGES] = {
        {0x0001U, 0x0008U}, {0x000BU, 0x001FU}, {0x007FU, 0x009FU}, {0x00ADU, 0x00ADU},
        {0x034FU, 0x034FU}, {0x061CU, 0x061CU}, {0x115FU, 0x1160U}, {0x17B4U, 0x17B5U},
        {0x180BU, 0x180FU}, {0x200BU, 0x200FU}, {0x2028U, 0x202EU}, {0x2060U, 0x206FU},
        {0x3164U, 0x3164U}, {0xFE00U, 0xFE0FU}, {0xFEFFU, 0xFEFFU}, {0xFFA0U, 0xFFA0U},
        {0xFFF0U, 0xFFFBU}, {0x1BCA0U, 0x1BCA3U}, {0x1D173U, 0x1D17AU}, {0xE0000U, 0xE0FFFU}
    };
    t_u32 low = (t_u32)0U;
    t_u32 high = (t_u32)PCHECK_HIDDEN_RANGES;

    t_assert(point <= pcheck_last_char);
    while (low < high) {
        const t_u32 mid = low + ((high - low) / 2U);

        if (point > hidden[mid].last) {
            low = mid + (t_u32)1U;
        } else {
            high = mid;
        }
    }
    return ((low < (t_u32)PCHECK_HIDDEN_RANGES) && (point >= hidden[low].first)) ? T_TRUE : T_FALSE;
}

/* What is wrong with a character: itself, a status below 0, or T_PCHECK_OK. */
static t_i32 pcheck_judge(t_u32 point, t_u32 before, t_bool line_ends)
{
    t_assert((before <= pcheck_last_char) || (before == pcheck_no_char));
    if ((point >= (t_u32)' ') && (point <= (t_u32)'~')) {
        return (t_i32)T_PCHECK_OK; /* most of every C text */
    }
    if (point == pcheck_no_char) {
        return (t_i32)T_PCHECK_ERR_UTF8;
    }
    if (point == (t_u32)0U) {
        return (t_i32)T_PCHECK_ERR_NUL;
    }
    if ((point == (t_u32)'\r') && (line_ends == T_TRUE)) {
        return (t_i32)T_PCHECK_OK;
    }
    /* U+FE0F asks for the coloured form of the picture before it. */
    if ((point == 0xFE0FU) && (before >= 0x80U) && (before != pcheck_no_char) &&
        (pcheck_is_hidden(before) == T_FALSE)) {
        return (t_i32)T_PCHECK_OK;
    }
    return (pcheck_is_hidden(point) == T_TRUE) ? (t_i32)point : (t_i32)T_PCHECK_OK;
}

t_i32 t_pcheck_find_bidi(const t_u8 *buf, t_u32 len, t_u32 *line, t_u32 *col)
{
    t_u32 row = (t_u32)1U;
    t_u32 start = (t_u32)0U; /* where the line of the next character begins */
    t_u32 before = (t_u32)0U;
    t_u32 pos = (t_u32)0U;

    if ((line == NULL) || (col == NULL) || ((buf == NULL) && (len > (t_u32)0U))) {
        return (t_i32)T_PCHECK_ERR_ARG;
    }
    while (pos < len) {
        t_u32 size = (t_u32)0U;
        const t_u32 point = pcheck_char_at(buf, len, pos, &size);
        const t_u32 next = pos + size;
        const t_u32 at = (pos - start) + (t_u32)1U;

        t_assert((start <= pos) && (next > pos) && (next <= len));
        if (((row > *line) || ((row == *line) && (at > *col))) &&
            ((pos > (t_u32)0U) || (point != 0xFEFFU))) {
            const t_bool line_ends = ((next < len) && (buf[next] == (t_u8)'\n')) ? T_TRUE : T_FALSE;
            const t_i32 found = pcheck_judge(point, before, line_ends);

            if (found != (t_i32)T_PCHECK_OK) {
                *line = row;
                *col = at;
                return found;
            }
        }
        if (point == (t_u32)'\n') {
            row = row + (t_u32)1U;
            start = next;
        }
        before = point;
        pos = next;
    }
    return (t_i32)T_PCHECK_OK;
}
