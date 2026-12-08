/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "t_cscan.h"

enum { CSCAN_TOK_CAP = 64 };

const t_u32 T_CSCAN_FEAT_POSIX_HDR = 0x00010000U;
const t_u32 T_CSCAN_FEAT_WIN32_HDR = 0x00020000U;
const t_u32 T_CSCAN_FEAT_ICONV_LOCALE = 0x00040000U;
const t_u32 T_CSCAN_FEAT_PTHREAD_HDR = 0x00080000U;
const t_u32 T_CSCAN_FEAT_SIGNAL_HDR = 0x00100000U;
const t_u32 T_CSCAN_FEAT_CPP_HDR = 0x01000000U;
const t_u32 T_CSCAN_FEAT_CPP_KW = 0x02000000U;
const t_u32 T_CSCAN_FEAT_CPP_SCOPE_OP = 0x04000000U;
const t_u32 T_CSCAN_FEAT_MASK_GNU = 0x0000FF00U;
const t_u32 T_CSCAN_FEAT_MASK_FOREIGN_OS = 0x00FF0000U;
const t_u32 T_CSCAN_FEAT_MASK_CPP = 0x0F000000U;

typedef struct cscan_state_s {
    t_bool at_line_start;
    t_bool line_has_code;
    t_bool saw_extern_kw;
    t_bool prev_was_dot;
    t_u32 brace_depth;
} cscan_state_t;

static t_bool cscan_is_space(t_u8 ch)
{
    if ((ch == (t_u8)' ') || (ch == (t_u8)'\t') ||
        (ch == (t_u8)'\r') || (ch == (t_u8)'\v') ||
        (ch == (t_u8)'\f')) {
        return T_TRUE;
    }
    return T_FALSE;
}

static t_bool cscan_is_ident_start(t_u8 ch)
{
    if (((ch >= (t_u8)'a') && (ch <= (t_u8)'z')) ||
        ((ch >= (t_u8)'A') && (ch <= (t_u8)'Z')) ||
        (ch == (t_u8)'_')) {
        return T_TRUE;
    }
    return T_FALSE;
}

static t_bool cscan_is_ident_char(t_u8 ch)
{
    if ((cscan_is_ident_start(ch) == T_TRUE) ||
        ((ch >= (t_u8)'0') && (ch <= (t_u8)'9'))) {
        return T_TRUE;
    }
    return T_FALSE;
}

static void cscan_inc_counter(t_u32 *val)
{
    static const t_u32 CSCAN_CAP_COUNT = 0x7FFFFFFFU;
    if ((val != NULL) && (*val < CSCAN_CAP_COUNT)) {
        *val = *val + (t_u32)1U;
    }
}

static t_bool cscan_tok_eq(const char *a, size_t a_len, const char *b)
{
    size_t i;

    t_assert(a_len <= CSCAN_TOK_CAP);
    for (i = 0U; (i < a_len) && (b[i] != '\0'); ++i) {
        if (a[i] != b[i]) {
            return T_FALSE;
        }
    }
    if (i < a_len) {
        return T_FALSE;
    }
    return (b[i] == '\0') ? T_TRUE : T_FALSE;
}

static t_bool cscan_tok_starts_with(const char *a, size_t a_len, const char *pfx, size_t pfx_len)
{
    size_t i;

    t_assert(a_len <= CSCAN_TOK_CAP);
    if (a_len < pfx_len) {
        return T_FALSE;
    }
    for (i = 0U; i < pfx_len; ++i) {
        if (a[i] != pfx[i]) {
            return T_FALSE;
        }
    }
    return T_TRUE;
}

static t_bool cscan_tok_ends_with(const char *a, size_t a_len, const char *sfx, size_t sfx_len)
{
    size_t start;
    size_t i;

    t_assert(a_len <= CSCAN_TOK_CAP);
    if (a_len < sfx_len) {
        return T_FALSE;
    }
    start = a_len - sfx_len;
    for (i = 0U; i < sfx_len; ++i) {
        if (a[start + i] != sfx[i]) {
            return T_FALSE;
        }
    }
    return T_TRUE;
}

static t_u32 cscan_kw_underscore_a(const char *tok, size_t tok_len)
{
    t_assert(tok_len <= CSCAN_TOK_CAP);
    if (cscan_tok_starts_with(tok, tok_len, "__builtin_", 10U) == T_TRUE) {
        return T_CSCAN_FEAT_GNU_BUILTIN;
    }
    if ((cscan_tok_eq(tok, tok_len, "__attribute__") == T_TRUE) ||
        (cscan_tok_eq(tok, tok_len, "__attribute") == T_TRUE) ||
        (cscan_tok_eq(tok, tok_len, "__extension__") == T_TRUE) ||
        (cscan_tok_eq(tok, tok_len, "__inline__") == T_TRUE) ||
        (cscan_tok_eq(tok, tok_len, "__restrict__") == T_TRUE)) {
        return T_CSCAN_FEAT_GNU_ATTR;
    }
    if ((cscan_tok_eq(tok, tok_len, "__typeof__") == T_TRUE) ||
        (cscan_tok_eq(tok, tok_len, "__typeof") == T_TRUE)) {
        return T_CSCAN_FEAT_GNU_TYPEOF;
    }
    if ((cscan_tok_eq(tok, tok_len, "__asm__") == T_TRUE) ||
        (cscan_tok_eq(tok, tok_len, "__asm") == T_TRUE)) {
        return T_CSCAN_FEAT_GNU_ASM;
    }
    return 0UL;
}

static t_u32 cscan_kw_underscore_b(const char *tok, size_t tok_len)
{
    t_assert(tok_len <= CSCAN_TOK_CAP);
    if (cscan_tok_eq(tok, tok_len, "_Bool") == T_TRUE) {
        return T_CSCAN_FEAT_STDINT_STDBOOL;
    }
    if (cscan_tok_eq(tok, tok_len, "_Complex") == T_TRUE) {
        return T_CSCAN_FEAT_INLINE_RESTRICT;
    }
    if (cscan_tok_eq(tok, tok_len, "_Static_assert") == T_TRUE) {
        return T_CSCAN_FEAT_STATIC_ASSERT_KW;
    }
    if ((cscan_tok_eq(tok, tok_len, "_Thread_local") == T_TRUE) ||
        (cscan_tok_eq(tok, tok_len, "_Atomic") == T_TRUE)) {
        return T_CSCAN_FEAT_C11_THR_ATOMIC;
    }
    if ((cscan_tok_eq(tok, tok_len, "_Generic") == T_TRUE) ||
        (cscan_tok_eq(tok, tok_len, "_Alignas") == T_TRUE) ||
        (cscan_tok_eq(tok, tok_len, "_Alignof") == T_TRUE) ||
        (cscan_tok_eq(tok, tok_len, "_Noreturn") == T_TRUE)) {
        return T_CSCAN_FEAT_C23_KW;
    }
    return 0UL;
}

static t_u32 cscan_kw_plain(const char *tok, size_t tok_len)
{
    t_assert(tok_len <= CSCAN_TOK_CAP);
    if ((cscan_tok_eq(tok, tok_len, "inline") == T_TRUE) ||
        (cscan_tok_eq(tok, tok_len, "restrict") == T_TRUE)) {
        return T_CSCAN_FEAT_INLINE_RESTRICT;
    }
    if (cscan_tok_eq(tok, tok_len, "static_assert") == T_TRUE) {
        return T_CSCAN_FEAT_STATIC_ASSERT_KW;
    }
    if (cscan_tok_eq(tok, tok_len, "thread_local") == T_TRUE) {
        return T_CSCAN_FEAT_C11_THR_ATOMIC;
    }
    if (cscan_tok_eq(tok, tok_len, "typeof") == T_TRUE) {
        return T_CSCAN_FEAT_GNU_TYPEOF;
    }
    if ((cscan_tok_eq(tok, tok_len, "constexpr") == T_TRUE) ||
        (cscan_tok_eq(tok, tok_len, "nullptr") == T_TRUE)) {
        return T_CSCAN_FEAT_C23_KW;
    }
    return 0UL;
}

static t_u32 cscan_kw_cpp_a(const char *tok, size_t tok_len)
{
    t_assert(tok_len <= CSCAN_TOK_CAP);
    if ((cscan_tok_eq(tok, tok_len, "class") == T_TRUE) ||
        (cscan_tok_eq(tok, tok_len, "namespace") == T_TRUE) ||
        (cscan_tok_eq(tok, tok_len, "template") == T_TRUE) ||
        (cscan_tok_eq(tok, tok_len, "typename") == T_TRUE) ||
        (cscan_tok_eq(tok, tok_len, "public") == T_TRUE) ||
        (cscan_tok_eq(tok, tok_len, "private") == T_TRUE) ||
        (cscan_tok_eq(tok, tok_len, "protected") == T_TRUE) ||
        (cscan_tok_eq(tok, tok_len, "virtual") == T_TRUE)) {
        return T_CSCAN_FEAT_CPP_KW;
    }
    return 0UL;
}

static t_u32 cscan_kw_cpp_b(const char *tok, size_t tok_len)
{
    t_assert(tok_len <= CSCAN_TOK_CAP);
    if ((cscan_tok_eq(tok, tok_len, "override") == T_TRUE) ||
        (cscan_tok_eq(tok, tok_len, "using") == T_TRUE) ||
        (cscan_tok_eq(tok, tok_len, "new") == T_TRUE) ||
        (cscan_tok_eq(tok, tok_len, "delete") == T_TRUE) ||
        (cscan_tok_eq(tok, tok_len, "try") == T_TRUE) ||
        (cscan_tok_eq(tok, tok_len, "catch") == T_TRUE) ||
        (cscan_tok_eq(tok, tok_len, "throw") == T_TRUE) ||
        (cscan_tok_eq(tok, tok_len, "noexcept") == T_TRUE)) {
        return T_CSCAN_FEAT_CPP_KW;
    }
    return 0UL;
}

static void cscan_match_keyword(const char *tok, size_t tok_len, t_cscan_result_t *out)
{
    t_u32 f = (t_u32)0U;

    t_assert(tok_len <= CSCAN_TOK_CAP);
    if (tok_len < 3U) {
        return;
    }
    if (tok[0] == '_') {
        f |= cscan_kw_underscore_a(tok, tok_len);
        f |= cscan_kw_underscore_b(tok, tok_len);
    } else {
        f |= cscan_kw_plain(tok, tok_len);
        f |= cscan_kw_cpp_a(tok, tok_len);
        f |= cscan_kw_cpp_b(tok, tok_len);
    }
    out->feature_flags |= f;
}

static t_u32 cscan_hdr_os_a(const char *hdr, size_t hdr_len)
{
    t_assert(hdr_len <= CSCAN_TOK_CAP);
    if ((cscan_tok_eq(hdr, hdr_len, "unistd.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "fcntl.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "sys/types.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "sys/stat.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "sys/socket.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "sys/mman.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "sys/wait.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "sys/epoll.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "dirent.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "dlfcn.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "poll.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "termios.h") == T_TRUE)) {
        return T_CSCAN_FEAT_POSIX_HDR;
    }
    return 0UL;
}

static t_u32 cscan_hdr_os_b(const char *hdr, size_t hdr_len)
{
    t_assert(hdr_len <= CSCAN_TOK_CAP);
    if ((cscan_tok_eq(hdr, hdr_len, "windows.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "winsock2.h") == T_TRUE)) {
        return T_CSCAN_FEAT_WIN32_HDR;
    }
    if ((cscan_tok_eq(hdr, hdr_len, "iconv.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "locale.h") == T_TRUE)) {
        return T_CSCAN_FEAT_ICONV_LOCALE;
    }
    if (cscan_tok_eq(hdr, hdr_len, "pthread.h") == T_TRUE) {
        return T_CSCAN_FEAT_PTHREAD_HDR;
    }
    if (cscan_tok_eq(hdr, hdr_len, "signal.h") == T_TRUE) {
        return T_CSCAN_FEAT_SIGNAL_HDR;
    }
    return 0UL;
}

static t_u32 cscan_hdr_cpp_a(const char *hdr, size_t hdr_len)
{
    t_assert(hdr_len <= CSCAN_TOK_CAP);
    if ((cscan_tok_eq(hdr, hdr_len, "iostream") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "vector") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "string") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "memory") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "map") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "unordered_map") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "set") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "algorithm") == T_TRUE)) {
        return T_CSCAN_FEAT_CPP_HDR;
    }
    return 0UL;
}

static t_u32 cscan_hdr_cpp_b(const char *hdr, size_t hdr_len)
{
    t_assert(hdr_len <= CSCAN_TOK_CAP);
    if ((cscan_tok_eq(hdr, hdr_len, "cstdio") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "cstdlib") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "cstring") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "cstdint") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "thread") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "mutex") == T_TRUE) ||
        (cscan_tok_ends_with(hdr, hdr_len, ".hpp", 4U) == T_TRUE) ||
        (cscan_tok_ends_with(hdr, hdr_len, ".hh", 3U) == T_TRUE)) {
        return T_CSCAN_FEAT_CPP_HDR;
    }
    return 0UL;
}

static t_u32 cscan_hdr_modern(const char *hdr, size_t hdr_len)
{
    t_assert(hdr_len <= CSCAN_TOK_CAP);
    if ((cscan_tok_eq(hdr, hdr_len, "stdint.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "stdbool.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "inttypes.h") == T_TRUE)) {
        return T_CSCAN_FEAT_STDINT_STDBOOL;
    }
    if ((cscan_tok_eq(hdr, hdr_len, "threads.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "stdatomic.h") == T_TRUE)) {
        return T_CSCAN_FEAT_C11_THR_ATOMIC;
    }
    if ((cscan_tok_eq(hdr, hdr_len, "stdnoreturn.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "complex.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "tgmath.h") == T_TRUE)) {
        return T_CSCAN_FEAT_INLINE_RESTRICT;
    }
    if ((cscan_tok_eq(hdr, hdr_len, "stdalign.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "uchar.h") == T_TRUE)) {
        return T_CSCAN_FEAT_C23_KW;
    }
    return 0UL;
}

static t_bool cscan_hdr_c89_a(const char *hdr, size_t hdr_len)
{
    t_assert(hdr_len <= CSCAN_TOK_CAP);
    if ((cscan_tok_eq(hdr, hdr_len, "assert.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "ctype.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "errno.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "float.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "limits.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "math.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "setjmp.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "stdarg.h") == T_TRUE)) {
        return T_TRUE;
    }
    return T_FALSE;
}

static t_bool cscan_hdr_c89_b(const char *hdr, size_t hdr_len)
{
    t_assert(hdr_len <= CSCAN_TOK_CAP);
    if ((cscan_tok_eq(hdr, hdr_len, "stddef.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "stdio.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "stdlib.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "string.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "time.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "tartarus.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "tartarus_types.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "tartarus_sync.h") == T_TRUE)) {
        return T_TRUE;
    }
    return T_FALSE;
}

static void cscan_classify_header(const char *hdr,
                                  size_t hdr_len,
                                  t_bool is_angle,
                                  t_cscan_result_t *out)
{
    t_u32 f;

    t_assert(hdr_len <= CSCAN_TOK_CAP);

    f = cscan_hdr_os_a(hdr, hdr_len) | cscan_hdr_os_b(hdr, hdr_len);
    if (f != 0UL) {
        out->feature_flags |= f;
        cscan_inc_counter(&out->foreign_includes);
        return;
    }
    f = cscan_hdr_cpp_a(hdr, hdr_len) | cscan_hdr_cpp_b(hdr, hdr_len);
    if (f != 0UL) {
        out->feature_flags |= f;
        cscan_inc_counter(&out->foreign_includes);
        return;
    }
    f = cscan_hdr_modern(hdr, hdr_len);
    if (f != 0UL) {
        out->feature_flags |= f;
        return;
    }
    if ((cscan_hdr_c89_a(hdr, hdr_len) == T_TRUE) || (cscan_hdr_c89_b(hdr, hdr_len) == T_TRUE)) {
        cscan_inc_counter(&out->std_c89_includes);
        return;
    }
    if (is_angle == T_TRUE) {
        out->feature_flags |= T_CSCAN_FEAT_POSIX_HDR;
        cscan_inc_counter(&out->foreign_includes);
    }
}

static size_t cscan_skip_ws(const t_u8 *buf, size_t len, size_t pos)
{
    size_t cur = pos;

    t_assert(cur <= len);
    while ((cur < len) && (cscan_is_space(buf[cur]) == T_TRUE)) {
        cur = cur + 1U;
    }
    return cur;
}

static size_t cscan_read_ident(const t_u8 *buf,
                               size_t len,
                               size_t pos,
                               char *tok,
                               size_t *tok_len)
{
    size_t cur = pos;
    size_t tlen = 0U;

    t_assert(cur <= len);
    while ((cur < len) && (cscan_is_ident_char(buf[cur]) == T_TRUE)) {
        if ((tlen + 1U) < CSCAN_TOK_CAP) {
            tok[tlen] = (char)buf[cur];
            tlen = tlen + 1U;
        }
        cur = cur + 1U;
    }
    tok[tlen] = '\0';
    *tok_len = tlen;
    return cur;
}

static size_t cscan_skip_block_comment(const t_u8 *buf,
                                       size_t len,
                                       size_t pos,
                                       t_cscan_result_t *out)
{
    size_t cur = pos;

    t_assert((cur + 1U) < len);

    cscan_inc_counter(&out->comment_lines);
    cur = cur + 2U;
    while (cur < len) {
        if ((buf[cur] == (t_u8)'*') && (((cur + 1U) < len) && (buf[cur + 1U] == (t_u8)'/'))) {
            return cur + 2U;
        }
        if (buf[cur] == (t_u8)'\n') {
            cscan_inc_counter(&out->comment_lines);
        }
        cur = cur + 1U;
    }
    return cur;
}

static size_t cscan_skip_line_comment(const t_u8 *buf,
                                      size_t len,
                                      size_t pos,
                                      cscan_state_t *st,
                                      t_cscan_result_t *out)
{
    size_t cur = pos;

    t_assert((cur + 1U) < len);

    out->feature_flags |= T_CSCAN_FEAT_LINE_COMMENT;
    cscan_inc_counter(&out->comment_lines);
    cur = cur + 2U;
    while ((cur < len) && (buf[cur] != (t_u8)'\n')) {
        cur = cur + 1U;
    }
    if ((cur < len) && (buf[cur] == (t_u8)'\n')) {
        if (st->line_has_code == T_TRUE) {
            cscan_inc_counter(&out->logical_lines);
        }
        st->line_has_code = T_FALSE;
        st->at_line_start = T_TRUE;
        st->prev_was_dot = T_FALSE;
        cur = cur + 1U;
    }
    return cur;
}

static size_t cscan_skip_quoted(const t_u8 *buf,
                                size_t len,
                                size_t pos,
                                t_u8 quote_ch,
                                cscan_state_t *st,
                                t_cscan_result_t *out)
{
    size_t cur = pos + 1U;

    t_assert(pos < len);

    if ((quote_ch == (t_u8)'"') && (st->saw_extern_kw == T_TRUE) &&
        ((cur + 1U) < len) && (buf[cur] == (t_u8)'C') && (buf[cur + 1U] == (t_u8)'"')) {
        out->has_extern_c = T_TRUE;
    }
    st->saw_extern_kw = T_FALSE;
    st->line_has_code = T_TRUE;
    st->at_line_start = T_FALSE;
    st->prev_was_dot = T_FALSE;

    while (cur < len) {
        t_u8 ch = buf[cur];
        if ((ch == (t_u8)'\\') && ((cur + 1U) < len)) {
            cur = cur + 2U;
            continue;
        }
        if (ch == quote_ch) {
            return cur + 1U;
        }
        if (ch == (t_u8)'\n') {
            return cur;
        }
        cur = cur + 1U;
    }
    return cur;
}

static size_t cscan_handle_include(const t_u8 *buf,
                                   size_t len,
                                   size_t pos,
                                   t_cscan_result_t *out)
{
    char hdr_tok[CSCAN_TOK_CAP];
    size_t hlen = 0U;
    size_t cur;
    t_bool is_angle;
    t_u8 end_ch;

    t_assert(pos <= len);

    cur = cscan_skip_ws(buf, len, pos);
    if ((cur >= len) || ((buf[cur] != (t_u8)'<') && (buf[cur] != (t_u8)'"'))) {
        return cur;
    }
    is_angle = (buf[cur] == (t_u8)'<') ? T_TRUE : T_FALSE;
    end_ch = (is_angle == T_TRUE) ? (t_u8)'>' : (t_u8)'"';
    cur = cur + 1U;
    while ((cur < len) && (buf[cur] != end_ch) && (buf[cur] != (t_u8)'\n')) {
        if ((hlen + 1U) < CSCAN_TOK_CAP) {
            hdr_tok[hlen] = (char)buf[cur];
            hlen = hlen + 1U;
        }
        cur = cur + 1U;
    }
    hdr_tok[hlen] = '\0';
    if ((cur < len) && (buf[cur] == end_ch)) {
        cur = cur + 1U;
    }
    if (hlen > 0U) {
        cscan_classify_header(hdr_tok, hlen, is_angle, out);
    }
    return cur;
}

static size_t cscan_handle_preproc(const t_u8 *buf,
                                   size_t len,
                                   size_t pos,
                                   cscan_state_t *st,
                                   t_cscan_result_t *out)
{
    char dir_tok[CSCAN_TOK_CAP];
    size_t dlen = 0U;
    size_t cur = pos + 1U;

    t_assert(pos < len);

    st->line_has_code = T_TRUE;
    st->at_line_start = T_FALSE;
    cur = cscan_skip_ws(buf, len, cur);
    cur = cscan_read_ident(buf, len, cur, dir_tok, &dlen);

    if (cscan_tok_eq(dir_tok, dlen, "pragma") == T_TRUE) {
        char arg_tok[CSCAN_TOK_CAP];
        size_t alen = 0U;
        cur = cscan_skip_ws(buf, len, cur);
        cur = cscan_read_ident(buf, len, cur, arg_tok, &alen);
        if (cscan_tok_eq(arg_tok, alen, "once") == T_TRUE) {
            out->feature_flags |= T_CSCAN_FEAT_GNU_PRAGMA_ONCE;
        }
    } else if (cscan_tok_eq(dir_tok, dlen, "include") == T_TRUE) {
        cur = cscan_handle_include(buf, len, cur, out);
    } else {
        /* Other directives ignored after keyword check. */
    }

    while ((cur < len) && (buf[cur] != (t_u8)'\n')) {
        if ((buf[cur] == (t_u8)'\\') && ((cur + 1U) < len) && (buf[cur + 1U] == (t_u8)'\n')) {
            cscan_inc_counter(&out->logical_lines);
            cur = cur + 2U;
            continue;
        }
        cur = cur + 1U;
    }
    return cur;
}

static size_t cscan_handle_ident(const t_u8 *buf,
                                 size_t len,
                                 size_t pos,
                                 cscan_state_t *st,
                                 t_cscan_result_t *out)
{
    char tok[CSCAN_TOK_CAP];
    size_t tlen = 0U;
    size_t cur;

    t_assert(pos < len);

    cur = cscan_read_ident(buf, len, pos, tok, &tlen);
    st->line_has_code = T_TRUE;
    st->at_line_start = T_FALSE;
    cscan_match_keyword(tok, tlen, out);
    st->saw_extern_kw = cscan_tok_eq(tok, tlen, "extern");

    if ((st->brace_depth > 0UL) && (st->prev_was_dot == T_TRUE)) {
        size_t peek = cscan_skip_ws(buf, len, cur);
        if ((peek < len) && (buf[peek] == (t_u8)'=')) {
            if (((peek + 1U) >= len) || (buf[peek + 1U] != (t_u8)'=')) {
                out->feature_flags |= T_CSCAN_FEAT_DESIGNATED_INIT;
            }
        }
    }
    st->prev_was_dot = T_FALSE;
    return cur;
}

static size_t cscan_step_punct(const t_u8 *buf,
                               size_t len,
                               size_t pos,
                               cscan_state_t *st,
                               t_cscan_result_t *out)
{
    t_u8 ch;

    t_assert(pos < len);

    ch = buf[pos];
    if (ch == (t_u8)'\n') {
        if (st->line_has_code == T_TRUE) {
            cscan_inc_counter(&out->logical_lines);
        }
        st->line_has_code = T_FALSE;
        st->at_line_start = T_TRUE;
        st->prev_was_dot = T_FALSE;
        st->saw_extern_kw = T_FALSE;
        return pos + 1U;
    }
    if (cscan_is_space(ch) == T_TRUE) {
        return pos + 1U;
    }
    if ((ch == (t_u8)'\\') && ((pos + 1U) < len) && (buf[pos + 1U] == (t_u8)'\n')) {
        return pos + 2U;
    }

    st->line_has_code = T_TRUE;
    st->at_line_start = T_FALSE;
    st->saw_extern_kw = T_FALSE;

    if ((ch == (t_u8)':') && ((pos + 1U) < len) && (buf[pos + 1U] == (t_u8)':')) {
        out->feature_flags |= T_CSCAN_FEAT_CPP_SCOPE_OP;
        st->prev_was_dot = T_FALSE;
        return pos + 2U;
    }
    if (ch == (t_u8)'{') {
        cscan_inc_counter(&st->brace_depth);
        if (st->brace_depth > out->max_brace_depth) {
            out->max_brace_depth = st->brace_depth;
        }
    } else if (ch == (t_u8)'}') {
        if (st->brace_depth > 0UL) {
            st->brace_depth = st->brace_depth - (t_u32)1U;
        }
    } else {
        /* Other punctuation handled cleanly below. */
    }
    st->prev_was_dot = (ch == (t_u8)'.') ? T_TRUE : T_FALSE;
    return pos + 1U;
}

static size_t cscan_step_token(const t_u8 *buf,
                               size_t len,
                               size_t pos,
                               cscan_state_t *st,
                               t_cscan_result_t *out)
{
    t_u8 ch;
    t_bool has_next;

    t_assert(pos < len);

    ch = buf[pos];
    has_next = ((pos + 1U) < len) ? T_TRUE : T_FALSE;

    if ((ch == (t_u8)'/') && (has_next == T_TRUE) && (buf[pos + 1U] == (t_u8)'*')) {
        return cscan_skip_block_comment(buf, len, pos, out);
    }
    if ((ch == (t_u8)'/') && (has_next == T_TRUE) && (buf[pos + 1U] == (t_u8)'/')) {
        return cscan_skip_line_comment(buf, len, pos, st, out);
    }
    if ((ch == (t_u8)'"') || (ch == (t_u8)'\'')) {
        return cscan_skip_quoted(buf, len, pos, ch, st, out);
    }
    if ((ch == (t_u8)'#') && (st->at_line_start == T_TRUE)) {
        return cscan_handle_preproc(buf, len, pos, st, out);
    }
    if (cscan_is_ident_start(ch) == T_TRUE) {
        return cscan_handle_ident(buf, len, pos, st, out);
    }
    return cscan_step_punct(buf, len, pos, st, out);
}

void t_cscan_result_init(t_cscan_result_t *out)
{
    if (out == NULL) {
        return;
    }
    out->feature_flags = 0UL;
    out->triage_class = T_CSCAN_TRIAGE_CORE;
    out->logical_lines = 0UL;
    out->comment_lines = 0UL;
    out->max_brace_depth = 0UL;
    out->std_c89_includes = 0UL;
    out->foreign_includes = 0UL;
    out->has_extern_c = T_FALSE;
    out->has_foreign_dep = T_FALSE;
    t_assert(out->triage_class == T_CSCAN_TRIAGE_CORE);
}

t_bool t_cscan_buffer(const t_u8 *buf,
                      size_t len,
                      t_bool is_cpp_ext,
                      t_cscan_result_t *out)
{
    size_t pos = 0U;
    cscan_state_t st;
    t_u32 dep_mask;

    if ((out == NULL) || ((buf == NULL) && (len > 0U))) {
        return T_FALSE;
    }
    t_assert((is_cpp_ext == T_FALSE) || (is_cpp_ext == T_TRUE));

    t_cscan_result_init(out);
    st.at_line_start = T_TRUE;
    st.line_has_code = T_FALSE;
    st.saw_extern_kw = T_FALSE;
    st.prev_was_dot = T_FALSE;
    st.brace_depth = 0UL;

    while (pos < len) {
        pos = cscan_step_token(buf, len, pos, &st, out);
    }

    if (st.line_has_code == T_TRUE) {
        cscan_inc_counter(&out->logical_lines);
    }

    out->triage_class = t_cscan_classify_flags(
        out->feature_flags,
        out->logical_lines,
        out->foreign_includes,
        is_cpp_ext);

    dep_mask = (t_u32)(T_CSCAN_FEAT_MASK_MODERN_C | T_CSCAN_FEAT_MASK_GNU |
                       T_CSCAN_FEAT_MASK_FOREIGN_OS | T_CSCAN_FEAT_MASK_CPP);
    out->has_foreign_dep = ((is_cpp_ext == T_TRUE) ||
                            (out->foreign_includes > 0UL) ||
                            ((out->feature_flags & dep_mask) != 0UL))
                               ? T_TRUE
                               : T_FALSE;
    return T_TRUE;
}
