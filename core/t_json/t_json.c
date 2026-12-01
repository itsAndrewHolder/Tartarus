/* @tartarus-file version=0.2.0 schema=1 env=freestanding mem=no_alloc */
#include "t_json.h"

static t_bool is_hex_digit(t_u8 c)
{
    if (((c >= (t_u8)'0') && (c <= (t_u8)'9')) ||
        ((c >= (t_u8)'a') && (c <= (t_u8)'f')) ||
        ((c >= (t_u8)'A') && (c <= (t_u8)'F'))) {
        return T_TRUE;
    }
    return T_FALSE;
}

static t_bool is_ws_or_delim(t_u8 c)
{
    if ((c == (t_u8)'\t') || (c == (t_u8)'\r') || (c == (t_u8)'\n') ||
        (c == (t_u8)' ') || (c == (t_u8)',') || (c == (t_u8)']') ||
        (c == (t_u8)'}')) {
        return T_TRUE;
    }
    return T_FALSE;
}

static t_bool is_prim_start(t_u8 c)
{
    if ((c == (t_u8)'-') || ((c >= (t_u8)'0') && (c <= (t_u8)'9')) ||
        (c == (t_u8)'t') || (c == (t_u8)'f') || (c == (t_u8)'n')) {
        return T_TRUE;
    }
    return T_FALSE;
}

static t_bool is_simple_escape(t_u8 c)
{
    if ((c == (t_u8)'"') || (c == (t_u8)'\\') || (c == (t_u8)'/') ||
        (c == (t_u8)'b') || (c == (t_u8)'f') || (c == (t_u8)'r') ||
        (c == (t_u8)'n') || (c == (t_u8)'t')) {
        return T_TRUE;
    }
    return T_FALSE;
}

static t_i32 check_hex4(const t_u8 *buf, t_u32 len, t_u32 u_pos)
{
    t_u32 i;

    T_ASSERT(buf != NULL);
    T_ASSERT(u_pos < len);
    /* BOUND: RFC 8259 \uXXXX escape requires exactly 4 ASCII hex digits. */
    for (i = (t_u32)1U; i <= (t_u32)4U; i = i + (t_u32)1U) {
        t_u32 idx = u_pos + i;
        if ((idx >= len) || (buf[idx] == (t_u8)0U)) {
            return T_JSON_ERR_PART;
        }
        if (is_hex_digit(buf[idx]) == T_FALSE) {
            return T_JSON_ERR_INVAL;
        }
    }
    return (t_i32)0;
}

static t_json_tok_t *alloc_tok(t_json_parser_t *p,
                               t_json_tok_t *tokens,
                               t_u32 max_tokens)
{
    t_json_tok_t *tok;

    T_ASSERT(p != NULL);
    T_ASSERT(tokens != NULL);
    if (p->toknext >= max_tokens) {
        return NULL;
    }
    tok = &tokens[p->toknext];
    p->toknext = p->toknext + (t_u32)1U;
    tok->type = T_JSON_UNDEFINED;
    tok->start = T_JSON_NONE;
    tok->end = T_JSON_NONE;
    tok->size = (t_u32)0U;
    tok->parent = T_JSON_NONE;
    return tok;
}

static t_i32 parse_string_scan(const t_u8 *buf,
                               t_u32 len,
                               t_u32 start,
                               t_u32 *out_end)
{
    t_u32 step;
    t_u32 cur;

    T_ASSERT(buf != NULL);
    T_ASSERT(out_end != NULL);
    T_ASSERT(start < len);
    cur = start + (t_u32)1U;
    /* BOUND: Each iteration advances cur by >= 1 and step by 1, at most len times. */
    for (step = (t_u32)0U; (step < len) && (cur < len); step = step + (t_u32)1U) {
        t_u8 c = buf[cur];
        if (c == (t_u8)0U) {
            return T_JSON_ERR_PART;
        }
        if (c == (t_u8)'"') {
            *out_end = cur;
            return (t_i32)0;
        }
        if (c == (t_u8)'\\') {
            cur = cur + (t_u32)1U;
            if ((cur >= len) || (buf[cur] == (t_u8)0U)) {
                return T_JSON_ERR_PART;
            }
            if (buf[cur] == (t_u8)'u') {
                t_i32 hex_rc = check_hex4(buf, len, cur);
                if (hex_rc != (t_i32)0) {
                    return hex_rc;
                }
                cur = cur + (t_u32)5U;
            } else if (is_simple_escape(buf[cur]) == T_FALSE) {
                return T_JSON_ERR_INVAL;
            } else {
                cur = cur + (t_u32)1U;
            }
        } else {
            cur = cur + (t_u32)1U;
        }
    }
    return T_JSON_ERR_PART;
}

static t_i32 parse_string(t_json_parser_t *p,
                          const t_u8 *buf,
                          t_u32 len,
                          t_json_tok_t *tokens,
                          t_u32 max_tokens)
{
    t_u32 start;
    t_u32 end_pos = (t_u32)0U;
    t_i32 scan_rc;

    T_ASSERT(p != NULL);
    T_ASSERT(buf != NULL);
    T_ASSERT(p->pos < len);
    start = p->pos;
    scan_rc = parse_string_scan(buf, len, start, &end_pos);
    if (scan_rc != (t_i32)0) {
        return scan_rc;
    }
    if (tokens != NULL) {
        t_json_tok_t *tok;
        t_u32 str_start;

        if ((p->toksuper != T_JSON_NONE) &&
            (tokens[p->toksuper].type == T_JSON_STRING) &&
            (tokens[p->toksuper].size != (t_u32)0U)) {
            return T_JSON_ERR_INVAL;
        }
        tok = alloc_tok(p, tokens, max_tokens);
        if (tok == NULL) {
            return T_JSON_ERR_NOMEM;
        }
        str_start = start + (t_u32)1U;
        tok->type = T_JSON_STRING;
        tok->start = (t_i32)str_start;
        tok->end = (t_i32)end_pos;
        tok->parent = p->toksuper;
        if (p->toksuper != T_JSON_NONE) {
            tokens[p->toksuper].size = tokens[p->toksuper].size + (t_u32)1U;
        }
    }
    p->pos = end_pos;
    return (t_i32)0;
}

static t_i32 parse_primitive_scan(const t_u8 *buf,
                                  t_u32 len,
                                  t_u32 start,
                                  t_u32 *out_end)
{
    t_u32 cur;
    t_i32 status = T_JSON_ERR_PART;

    T_ASSERT(buf != NULL);
    T_ASSERT(out_end != NULL);
    T_ASSERT(start < len);
    /* BOUND: Scans forward from start up to len bytes until delimiter or NUL. */
    for (cur = start;
         (cur < len) && (buf[cur] != (t_u8)0U) && (status == T_JSON_ERR_PART);
         cur = cur + (t_u32)1U) {
        t_u8 c = buf[cur];
        if (is_ws_or_delim(c) == T_TRUE) {
            *out_end = cur;
            status = (t_i32)0;
        } else if ((c < (t_u8)0x20U) || (c >= (t_u8)0x7FU)) {
            status = T_JSON_ERR_INVAL;
        } else {
            /* Valid printable ASCII body byte; continue scanning. */
        }
    }
    return status;
}

static t_i32 parse_primitive(t_json_parser_t *p,
                             const t_u8 *buf,
                             t_u32 len,
                             t_json_tok_t *tokens,
                             t_u32 max_tokens)
{
    t_u32 start;
    t_u32 end_pos = (t_u32)0U;
    t_i32 scan_rc;

    T_ASSERT(p != NULL);
    T_ASSERT(buf != NULL);
    T_ASSERT(p->pos < len);
    start = p->pos;
    scan_rc = parse_primitive_scan(buf, len, start, &end_pos);
    if (scan_rc != (t_i32)0) {
        return scan_rc;
    }
    if (tokens != NULL) {
        t_json_tok_t *tok;

        if ((p->toksuper != T_JSON_NONE) &&
            ((tokens[p->toksuper].type == T_JSON_OBJECT) ||
             ((tokens[p->toksuper].type == T_JSON_STRING) &&
              (tokens[p->toksuper].size != (t_u32)0U)))) {
            return T_JSON_ERR_INVAL;
        }
        tok = alloc_tok(p, tokens, max_tokens);
        if (tok == NULL) {
            return T_JSON_ERR_NOMEM;
        }
        tok->type = T_JSON_PRIMITIVE;
        tok->start = (t_i32)start;
        tok->end = (t_i32)end_pos;
        tok->parent = p->toksuper;
        if (p->toksuper != T_JSON_NONE) {
            tokens[p->toksuper].size = tokens[p->toksuper].size + (t_u32)1U;
        }
    }
    T_ASSERT(end_pos > start);
    p->pos = end_pos - (t_u32)1U;
    return (t_i32)0;
}

static t_i32 handle_open(t_json_parser_t *p,
                         t_u8 c,
                         t_json_tok_t *tokens,
                         t_u32 max_tokens)
{
    t_json_tok_t *tok;
    t_u32 idx;

    T_ASSERT(p != NULL);
    if (tokens == NULL) {
        return (t_i32)0;
    }
    if ((p->toksuper != T_JSON_NONE) &&
        ((tokens[p->toksuper].type == T_JSON_OBJECT) ||
         ((tokens[p->toksuper].type == T_JSON_STRING) &&
          (tokens[p->toksuper].size != (t_u32)0U)))) {
        return T_JSON_ERR_INVAL;
    }
    idx = p->toknext;
    tok = alloc_tok(p, tokens, max_tokens);
    if (tok == NULL) {
        return T_JSON_ERR_NOMEM;
    }
    if (p->toksuper != T_JSON_NONE) {
        tokens[p->toksuper].size = tokens[p->toksuper].size + (t_u32)1U;
        tok->parent = p->toksuper;
    }
    tok->type = (c == (t_u8)'{') ? T_JSON_OBJECT : T_JSON_ARRAY;
    tok->start = (t_i32)p->pos;
    p->toksuper = (t_i32)idx;
    return (t_i32)0;
}

static t_i32 handle_close(t_json_parser_t *p,
                          t_u8 c,
                          t_json_tok_t *tokens)
{
    t_u32 close_type;
    t_i32 cur;
    t_json_tok_t *tok;
    t_u32 end_pos;

    T_ASSERT(p != NULL);
    if (tokens == NULL) {
        return (t_i32)0;
    }
    if ((p->toknext == (t_u32)0U) || (p->toksuper == T_JSON_NONE)) {
        return T_JSON_ERR_INVAL;
    }
    close_type = (c == (t_u8)'}') ? T_JSON_OBJECT : T_JSON_ARRAY;
    cur = p->toksuper;
    if ((tokens[cur].end != T_JSON_NONE) && (tokens[cur].type == T_JSON_STRING)) {
        if (tokens[cur].size == (t_u32)0U) {
            return T_JSON_ERR_INVAL;
        }
        cur = tokens[cur].parent;
    }
    if (cur == T_JSON_NONE) {
        return T_JSON_ERR_INVAL;
    }
    tok = &tokens[cur];
    if ((tok->start == T_JSON_NONE) || (tok->end != T_JSON_NONE) ||
        (tok->type != close_type)) {
        return T_JSON_ERR_INVAL;
    }
    end_pos = p->pos + (t_u32)1U;
    tok->end = (t_i32)end_pos;
    p->toksuper = tok->parent;
    return (t_i32)0;
}

static t_i32 handle_colon(t_json_parser_t *p, const t_json_tok_t *tokens)
{
    t_u32 prev;

    T_ASSERT(p != NULL);
    if (tokens == NULL) {
        return (t_i32)0;
    }
    if ((p->toknext == (t_u32)0U) || (p->toksuper == T_JSON_NONE)) {
        return T_JSON_ERR_INVAL;
    }
    if (tokens[p->toksuper].type != T_JSON_OBJECT) {
        return T_JSON_ERR_INVAL;
    }
    prev = p->toknext - (t_u32)1U;
    if ((tokens[prev].type != T_JSON_STRING) ||
        (tokens[prev].parent != p->toksuper) ||
        (tokens[prev].size != (t_u32)0U)) {
        return T_JSON_ERR_INVAL;
    }
    p->toksuper = (t_i32)prev;
    return (t_i32)0;
}

static t_i32 handle_comma(t_json_parser_t *p, const t_json_tok_t *tokens)
{
    T_ASSERT(p != NULL);
    if ((tokens == NULL) || (p->toksuper == T_JSON_NONE)) {
        return (t_i32)0;
    }
    if (tokens[p->toksuper].type == T_JSON_OBJECT) {
        return T_JSON_ERR_INVAL;
    }
    if (tokens[p->toksuper].type == T_JSON_STRING) {
        if (tokens[p->toksuper].size == (t_u32)0U) {
            return T_JSON_ERR_INVAL;
        }
        p->toksuper = tokens[p->toksuper].parent;
    }
    return (t_i32)0;
}

static t_bool validate_parse_state(const t_json_parser_t *p,
                                   t_u32 len,
                                   const t_json_tok_t *tokens,
                                   t_u32 max_tokens)
{
    T_ASSERT(p != NULL);
    if ((len > T_JSON_MAX_LIMIT) || (p->pos > len) ||
        (p->toknext > T_JSON_MAX_LIMIT) || (p->toksuper < T_JSON_NONE)) {
        return T_FALSE;
    }
    if ((tokens != NULL) &&
        ((max_tokens > T_JSON_MAX_LIMIT) || (p->toknext > max_tokens) ||
         (p->toksuper >= (t_i32)p->toknext))) {
        return T_FALSE;
    }
    return T_TRUE;
}

static t_i32 parse_step(t_json_parser_t *p,
                        const t_u8 *buf,
                        t_u32 len,
                        t_json_tok_t *tokens,
                        t_u32 max_tokens)
{
    t_u8 c;
    t_i32 rc;
    t_i32 res = (t_i32)0;

    T_ASSERT(p != NULL);
    T_ASSERT(buf != NULL);
    T_ASSERT(p->pos < len);
    c = buf[p->pos];
    switch (c) {
        case (t_u8)'{':
        case (t_u8)'[':
            rc = handle_open(p, c, tokens, max_tokens);
            res = (rc == (t_i32)0) ? (t_i32)1 : rc;
            break;
        case (t_u8)'}':
        case (t_u8)']':
            res = handle_close(p, c, tokens);
            break;
        case (t_u8)'"':
            rc = parse_string(p, buf, len, tokens, max_tokens);
            res = (rc == (t_i32)0) ? (t_i32)1 : rc;
            break;
        case (t_u8)':':
            res = handle_colon(p, tokens);
            break;
        case (t_u8)',':
            res = handle_comma(p, tokens);
            break;
        case (t_u8)'\t':
        case (t_u8)'\r':
        case (t_u8)'\n':
        case (t_u8)' ':
            res = (t_i32)0;
            break;
        default:
            if (is_prim_start(c) == T_TRUE) {
                rc = parse_primitive(p, buf, len, tokens, max_tokens);
                res = (rc == (t_i32)0) ? (t_i32)1 : rc;
            } else {
                res = T_JSON_ERR_INVAL;
            }
            break;
    }
    return res;
}

void t_json_init(t_json_parser_t *p)
{
    if (p == NULL) {
        return;
    }
    p->pos = (t_u32)0U;
    p->toknext = (t_u32)0U;
    p->toksuper = T_JSON_NONE;
}

t_i32 t_json_parse(t_json_parser_t *p,
                   const t_u8 *buf,
                   t_u32 len,
                   t_json_tok_t *tokens,
                   t_u32 max_tokens)
{
    t_u32 count;
    t_u32 step;

    if ((p == NULL) || (buf == NULL)) {
        return T_JSON_ERR_ARG;
    }
    if (validate_parse_state(p, len, tokens, max_tokens) != T_TRUE) {
        return T_JSON_ERR_ARG;
    }
    T_ASSERT(p->pos <= len);
    count = p->toknext;
    /* BOUND: Each step advances p->pos by >= 1, scanning at most len bytes. */
    for (step = (t_u32)0U; (step < len) && (p->pos < len); step = step + (t_u32)1U) {
        t_i32 step_rc;
        if (buf[p->pos] == (t_u8)0U) {
            break;
        }
        step_rc = parse_step(p, buf, len, tokens, max_tokens);
        if (step_rc < (t_i32)0) {
            return step_rc;
        }
        if (step_rc > (t_i32)0) {
            count = count + (t_u32)1U;
        }
        p->pos = p->pos + (t_u32)1U;
    }
    if ((tokens != NULL) && (p->toksuper != T_JSON_NONE)) {
        return T_JSON_ERR_PART;
    }
    return (t_i32)count;
}

static t_u8 hex_nibble(t_u8 nib)
{
    static const t_u8 hex_lut[16] = {
        (t_u8)'0', (t_u8)'1', (t_u8)'2', (t_u8)'3',
        (t_u8)'4', (t_u8)'5', (t_u8)'6', (t_u8)'7',
        (t_u8)'8', (t_u8)'9', (t_u8)'a', (t_u8)'b',
        (t_u8)'c', (t_u8)'d', (t_u8)'e', (t_u8)'f'
    };

    return hex_lut[nib & (t_u8)0x0FU];
}

static t_bool short_escape_char(t_u8 b, t_u8 *out_esc)
{
    t_bool matched = T_TRUE;

    T_ASSERT(out_esc != NULL);
    switch (b) {
        case (t_u8)'"':
            *out_esc = (t_u8)'"';
            break;
        case (t_u8)'\\':
            *out_esc = (t_u8)'\\';
            break;
        case (t_u8)0x08U:
            *out_esc = (t_u8)'b';
            break;
        case (t_u8)0x0CU:
            *out_esc = (t_u8)'f';
            break;
        case (t_u8)0x0AU:
            *out_esc = (t_u8)'n';
            break;
        case (t_u8)0x0DU:
            *out_esc = (t_u8)'r';
            break;
        case (t_u8)0x09U:
            *out_esc = (t_u8)'t';
            break;
        default:
            *out_esc = (t_u8)0U;
            matched = T_FALSE;
            break;
    }
    return matched;
}

t_bool t_json_escape_str(const t_u8 *src,
                         t_u32 src_len,
                         t_u8 *dst,
                         t_u32 dst_cap,
                         t_u32 *out_len)
{
    t_u32 i;
    t_u32 w = (t_u32)0U;

    if (out_len == NULL) {
        return T_FALSE;
    }
    *out_len = (t_u32)0U;
    if ((src == NULL) || (dst == NULL) ||
        (src_len > T_JSON_MAX_LIMIT) || (dst_cap > T_JSON_MAX_LIMIT)) {
        return T_FALSE;
    }
    T_ASSERT(w <= dst_cap);
    /* BOUND: Processes each of the src_len input bytes exactly once. */
    for (i = (t_u32)0U; i < src_len; i = i + (t_u32)1U) {
        t_u8 b = src[i];
        t_u8 esc = (t_u8)0U;
        if (short_escape_char(b, &esc) == T_TRUE) {
            if ((dst_cap - w) < (t_u32)2U) {
                return T_FALSE;
            }
            dst[w] = (t_u8)'\\';
            dst[w + (t_u32)1U] = esc;
            w = w + (t_u32)2U;
        } else if (b < (t_u8)0x20U) {
            if ((dst_cap - w) < (t_u32)6U) {
                return T_FALSE;
            }
            dst[w] = (t_u8)'\\';
            dst[w + (t_u32)1U] = (t_u8)'u';
            dst[w + (t_u32)2U] = (t_u8)'0';
            dst[w + (t_u32)3U] = (t_u8)'0';
            dst[w + (t_u32)4U] = hex_nibble((t_u8)(b >> 4U));
            dst[w + (t_u32)5U] = hex_nibble(b);
            w = w + (t_u32)6U;
        } else {
            if ((dst_cap - w) < (t_u32)1U) {
                return T_FALSE;
            }
            dst[w] = b;
            w = w + (t_u32)1U;
        }
    }
    *out_len = w;
    return T_TRUE;
}
