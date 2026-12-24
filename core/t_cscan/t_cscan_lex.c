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

/* Counters stop at CSCAN_CAP_COUNT. */
static void cscan_add_counter(t_u32 *val, t_u32 n)
{
    static const t_u32 CSCAN_CAP_COUNT = 0x7FFFFFFFU;

    t_assert(*val <= CSCAN_CAP_COUNT);
    *val = (n < (CSCAN_CAP_COUNT - *val)) ? (*val + n) : CSCAN_CAP_COUNT;
}

static void cscan_inc_counter(t_u32 *val)
{
    cscan_add_counter(val, (t_u32)1U);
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

/* T_TRUE when the token is one of four names. */
static t_bool cscan_any4(const char *tok,
                         size_t tok_len,
                         const char *w0,
                         const char *w1,
                         const char *w2,
                         const char *w3)
{
    t_assert(tok_len <= CSCAN_TOK_CAP);
    if ((cscan_tok_eq(tok, tok_len, w0) == T_TRUE) || (cscan_tok_eq(tok, tok_len, w1) == T_TRUE) ||
        (cscan_tok_eq(tok, tok_len, w2) == T_TRUE) || (cscan_tok_eq(tok, tok_len, w3) == T_TRUE)) {
        return T_TRUE;
    }
    return T_FALSE;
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
    if ((cscan_any4(hdr, hdr_len, "unistd.h", "fcntl.h", "sys/types.h", "sys/epoll.h") == T_TRUE) ||
        (cscan_any4(hdr, hdr_len, "sys/stat.h", "sys/socket.h", "dirent.h", "dlfcn.h") == T_TRUE) ||
        (cscan_any4(hdr, hdr_len, "sys/mman.h", "sys/wait.h", "poll.h", "termios.h") == T_TRUE)) {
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
    if ((cscan_any4(hdr, hdr_len, "iostream", "vector", "string", "memory") == T_TRUE) ||
        (cscan_any4(hdr, hdr_len, "map", "unordered_map", "set", "algorithm") == T_TRUE)) {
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
    if ((cscan_any4(hdr, hdr_len, "stdnoreturn.h", "complex.h", "tgmath.h", "fenv.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "iso646.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "wchar.h") == T_TRUE) ||
        (cscan_tok_eq(hdr, hdr_len, "wctype.h") == T_TRUE)) {
        return T_CSCAN_FEAT_INLINE_RESTRICT;
    }
    if (cscan_any4(hdr, hdr_len, "stdalign.h", "uchar.h", "stdbit.h", "stdckdint.h") == T_TRUE) {
        return T_CSCAN_FEAT_C23_KW;
    }
    return 0UL;
}

static t_bool cscan_hdr_c89_a(const char *hdr, size_t hdr_len)
{
    t_assert(hdr_len <= CSCAN_TOK_CAP);
    if ((cscan_any4(hdr, hdr_len, "assert.h", "ctype.h", "errno.h", "float.h") == T_TRUE) ||
        (cscan_any4(hdr, hdr_len, "limits.h", "math.h", "setjmp.h", "stdarg.h") == T_TRUE)) {
        return T_TRUE;
    }
    return T_FALSE;
}

static t_bool cscan_hdr_c89_b(const char *hdr, size_t hdr_len)
{
    t_assert(hdr_len <= CSCAN_TOK_CAP);
    if ((cscan_any4(hdr, hdr_len, "stddef.h", "stdio.h", "stdlib.h", "string.h") == T_TRUE) ||
        (cscan_any4(hdr, hdr_len, "time.h", "tartarus.h", "tartarus_types.h",
                    "tartarus_sync.h") == T_TRUE)) {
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

/*
 * The one reader of C text in this core. It gives the characters that C sees
 * after translation phases 2 and 3: a joined line end (backslash, new-line) is
 * gone, a comment is one space, and the text of a literal is marked. Every
 * search for a word or a directive goes through it (CP 9.13j).
 */
typedef struct cscan_reader_s {
    const t_u8 *buf;
    size_t len;
    size_t next;     /* the first byte not read yet */
    t_u32 joined;    /* joined line ends outside comments */
    t_u32 comments;  /* lines of comments, one at least for each comment */
    t_bool slashes;  /* a comment began with two slashes */
    t_u8 ch;         /* the last character */
    t_u8 held;       /* a character that the next byte explains, or 0 */
    t_u8 quote;      /* the end of the open literal, or 0 */
    t_u8 comment;    /* the second character of the open comment, or 0 */
    t_u8 last;       /* the byte before, in a comment */
    t_u8 run;        /* what ch goes on with: CSCAN_RUN_* */
    t_bool literal;  /* ch is text of a literal, or its end */
    t_bool escaped;  /* the character before was a backslash that escapes */
} cscan_reader_t;

enum { CSCAN_RUN_NONE = 0, CSCAN_RUN_WORD = 1, CSCAN_RUN_NUMBER = 2 };

/* Length of a joined line end at the next byte, or 0. */
static size_t cscan_join_len(const cscan_reader_t *r)
{
    size_t left;

    t_assert(r->next <= r->len);
    left = r->len - r->next;
    if ((left < 2U) || (r->buf[r->next] != (t_u8)'\\')) {
        return 0U;
    }
    if (r->buf[r->next + 1U] == (t_u8)'\n') {
        return 2U;
    }
    return ((left > 2U) && (r->buf[r->next + 1U] == (t_u8)'\r') &&
            (r->buf[r->next + 2U] == (t_u8)'\n')) ? 3U : 0U;
}

/* A number may hold a dot, and since C23 a quote between two digits. */
static t_u8 cscan_next_run(t_u8 run, t_u8 ch)
{
    t_u8 next = (t_u8)CSCAN_RUN_NONE;

    t_assert(run <= (t_u8)CSCAN_RUN_NUMBER);
    if (cscan_is_ident_char(ch) == T_TRUE) {
        next = run;
        if (run == (t_u8)CSCAN_RUN_NONE) {
            next = ((ch >= (t_u8)'0') && (ch <= (t_u8)'9')) ? (t_u8)CSCAN_RUN_NUMBER
                                                             : (t_u8)CSCAN_RUN_WORD;
        }
    } else if ((run == (t_u8)CSCAN_RUN_NUMBER) &&
               ((ch == (t_u8)'.') || (ch == (t_u8)'\''))) {
        next = run;
    } else {
        /* Any other character ends a word or number. */
    }
    return next;
}

/* A byte of the open comment: T_TRUE when the comment ends with it. */
static t_bool cscan_read_comment(cscan_reader_t *r, t_u8 byte)
{
    t_bool ends = (r->comment == (t_u8)'*')
                      ? (((r->last == (t_u8)'*') && (byte == (t_u8)'/')) ? T_TRUE : T_FALSE)
                      : ((byte == (t_u8)'\n') ? T_TRUE : T_FALSE);

    t_assert((r->comment == (t_u8)'*') || (r->comment == (t_u8)'/'));
    r->last = byte;
    if (ends == T_TRUE) {
        r->ch = (r->comment == (t_u8)'*') ? (t_u8)' ' : byte;
        r->comment = (t_u8)0U;
        r->run = (t_u8)CSCAN_RUN_NONE;
    }
    return ends;
}

/* The next byte explains the held character: T_TRUE when it is one itself. */
static t_bool cscan_release(cscan_reader_t *r, t_u8 byte)
{
    r->ch = r->held;
    r->held = (t_u8)0U;
    t_assert((r->ch == (t_u8)'/') || (r->ch == (t_u8)'\''));
    if ((r->ch == (t_u8)'/') && ((byte == (t_u8)'*') || (byte == (t_u8)'/'))) {
        r->next = r->next + 1U;
        r->comment = byte;
        r->last = (t_u8)0U;
        r->slashes = (byte == (t_u8)'/') ? T_TRUE : r->slashes;
        cscan_inc_counter(&r->comments);
        return T_FALSE;
    }
    if ((r->ch == (t_u8)'\'') && (cscan_is_ident_char(byte) == T_FALSE)) {
        r->quote = r->ch;
    }
    r->run = cscan_next_run(r->run, r->ch);
    return T_TRUE;
}

/* A byte of the open literal. */
static void cscan_read_literal(cscan_reader_t *r, t_u8 byte)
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
    r->run = (t_u8)CSCAN_RUN_NONE;
}

/*
 * Read one byte or one joined line end; past the end, read a new-line. T_TRUE
 * when a character is complete: it is then in ch.
 */
static t_bool cscan_read(cscan_reader_t *r)
{
    size_t join = cscan_join_len(r);
    t_u8 byte = (r->next < r->len) ? r->buf[r->next] : (t_u8)'\n';

    t_assert(r->next <= r->len);
    if (join > 0U) {
        r->next = r->next + join;
        cscan_inc_counter((r->comment != (t_u8)0U) ? &r->comments : &r->joined);
        return T_FALSE;
    }
    r->literal = T_FALSE;
    if (r->held != (t_u8)0U) {
        return cscan_release(r, byte);
    }
    if (r->next < r->len) {
        r->next = r->next + 1U;
        if ((r->comment == (t_u8)'*') && (byte == (t_u8)'\n')) {
            cscan_inc_counter(&r->comments);
        }
    }
    if (r->comment != (t_u8)0U) {
        return cscan_read_comment(r, byte);
    }
    if ((r->quote != (t_u8)0U) && (byte != (t_u8)'\n')) {
        cscan_read_literal(r, byte);
        return T_TRUE;
    }
    r->quote = (t_u8)0U;
    r->escaped = T_FALSE;
    if ((byte == (t_u8)'/') || ((byte == (t_u8)'\'') && (r->run == (t_u8)CSCAN_RUN_NUMBER))) {
        r->held = byte;
        return T_FALSE;
    }
    if ((byte == (t_u8)'"') || (byte == (t_u8)'\'')) {
        r->quote = byte;
    }
    r->run = cscan_next_run(r->run, byte);
    r->ch = byte;
    return T_TRUE;
}

/* What the next word or mark of a line is. */
enum {
    CSCAN_AT_CODE,
    CSCAN_AT_HASH,    /* a directive's word */
    CSCAN_AT_PRAGMA,  /* the word after pragma */
    CSCAN_AT_INCLUDE, /* the opening of a header name */
    CSCAN_AT_NAME,    /* the text of a header name */
    CSCAN_AT_REST     /* the rest of a directive, which is not looked at */
};

/* What the scan remembers between two characters. */
typedef struct cscan_state_s {
    char tok[CSCAN_TOK_CAP]; /* the open word or header name, cut to fit */
    size_t tok_len;          /* 0: none is open */
    t_u32 at;                /* CSCAN_AT_* */
    t_u32 joined;            /* the reader's count at the directive's '#' */
    t_u32 brace_depth;
    t_u32 linkage;           /* how many parts of extern "C" were read */
    t_u32 member;            /* 1 after a designator, 2 after its '=' */
    t_bool designates;       /* a '.' here begins a designator, or goes on with one */
    t_bool is_angle;
    t_bool at_line_start;    /* only blanks and comments on this line */
    t_bool line_has_code;
    t_bool prev_was_dot;
    t_bool prev_was_colon;
} cscan_state_t;

static void cscan_append(cscan_state_t *st, t_u8 ch)
{
    if ((st->tok_len + 1U) < CSCAN_TOK_CAP) {
        st->tok[st->tok_len] = (char)ch;
        st->tok_len = st->tok_len + 1U;
    }
    t_assert(st->tok_len < CSCAN_TOK_CAP);
}

/* The open word has ended. */
static void cscan_take_word(cscan_state_t *st, t_cscan_result_t *out)
{
    const size_t n = st->tok_len;
    t_u32 next = CSCAN_AT_REST;

    t_assert((n > 0U) && (n < CSCAN_TOK_CAP));
    if (st->at == (t_u32)CSCAN_AT_CODE) {
        next = CSCAN_AT_CODE;
        cscan_match_keyword(st->tok, n, out);
        st->linkage = (cscan_tok_eq(st->tok, n, "extern") == T_TRUE) ? (t_u32)1U : (t_u32)0U;
        st->member = (st->prev_was_dot == T_TRUE) ? (t_u32)1U : (t_u32)0U;
        st->designates = st->prev_was_dot;
        st->prev_was_dot = T_FALSE;
    } else if (st->at == (t_u32)CSCAN_AT_HASH) {
        if (cscan_tok_eq(st->tok, n, "pragma") == T_TRUE) {
            next = CSCAN_AT_PRAGMA;
        } else if (cscan_tok_eq(st->tok, n, "include") == T_TRUE) {
            next = CSCAN_AT_INCLUDE;
        } else {
            /* The words of other directives are not looked at. */
        }
    } else if ((st->at == (t_u32)CSCAN_AT_PRAGMA) &&
               (cscan_tok_eq(st->tok, n, "once") == T_TRUE)) {
        out->feature_flags |= T_CSCAN_FEAT_GNU_PRAGMA_ONCE;
    } else {
        /* Nothing else of a directive counts. */
    }
    st->at = next;
    st->tok_len = 0U;
}

/* A new-line that is neither joined nor in a comment. */
static void cscan_end_line(cscan_state_t *st, const cscan_reader_t *r, t_cscan_result_t *out)
{
    t_assert(r->joined >= st->joined);
    if (st->line_has_code == T_TRUE) {
        cscan_inc_counter(&out->logical_lines);
    }
    if (st->at != (t_u32)CSCAN_AT_CODE) {
        cscan_add_counter(&out->logical_lines, r->joined - st->joined);
    }
    st->at = CSCAN_AT_CODE;
    st->line_has_code = T_FALSE;
    st->at_line_start = T_TRUE;
    st->prev_was_dot = T_FALSE;
    st->member = (t_u32)0U;
}

/* A mark of code outside literals. */
static void cscan_take_punct(cscan_state_t *st, t_u8 ch, t_cscan_result_t *out)
{
    const t_bool scope = ((ch == (t_u8)':') && (st->prev_was_colon == T_TRUE)) ? T_TRUE : T_FALSE;

    if (scope == T_TRUE) {
        out->feature_flags |= T_CSCAN_FEAT_CPP_SCOPE_OP;
    } else if (ch == (t_u8)'{') {
        cscan_inc_counter(&st->brace_depth);
        if (st->brace_depth > out->max_brace_depth) {
            out->max_brace_depth = st->brace_depth;
        }
    } else if ((ch == (t_u8)'}') && (st->brace_depth > 0UL)) {
        st->brace_depth = st->brace_depth - (t_u32)1U;
    } else {
        /* Other punctuation has no meaning here. */
    }
    t_assert(st->brace_depth <= out->max_brace_depth);
    st->prev_was_dot = ((ch == (t_u8)'.') && (st->designates == T_TRUE)) ? T_TRUE : T_FALSE;
    st->designates = ((ch == (t_u8)'{') ||
                      ((ch == (t_u8)',') && (st->brace_depth > 0UL))) ? T_TRUE : T_FALSE;
    st->prev_was_colon = ((ch == (t_u8)':') && (scope == T_FALSE)) ? T_TRUE : T_FALSE;
}

/* A mark in a directive: only the opening of a header name counts. */
static void cscan_take_directive(cscan_state_t *st, cscan_reader_t *r)
{
    const t_bool opens = ((st->at == (t_u32)CSCAN_AT_INCLUDE) &&
                          ((r->ch == (t_u8)'<') || (r->ch == (t_u8)'"'))) ? T_TRUE : T_FALSE;

    t_assert(st->at != (t_u32)CSCAN_AT_CODE);
    st->at = (opens == T_TRUE) ? CSCAN_AT_NAME : CSCAN_AT_REST;
    st->is_angle = (r->ch == (t_u8)'<') ? T_TRUE : T_FALSE;
    if ((opens == T_TRUE) && (st->is_angle == T_TRUE)) {
        r->quote = (t_u8)'>'; /* a header name holds no comment */
    }
}

/* A character that is no part of a word and no blank. */
static void cscan_take_mark(cscan_state_t *st, cscan_reader_t *r, t_cscan_result_t *out)
{
    static const t_u8 linkage[4] = {(t_u8)0U, (t_u8)'"', (t_u8)'C', (t_u8)'"'};
    const t_bool first = st->at_line_start;

    t_assert(st->linkage < (t_u32)4U);
    st->line_has_code = T_TRUE;
    st->at_line_start = T_FALSE;
    if (st->at != (t_u32)CSCAN_AT_CODE) {
        cscan_take_directive(st, r);
        return;
    }
    if ((st->linkage > (t_u32)0U) && (r->ch == linkage[st->linkage])) {
        if (st->linkage == (t_u32)3U) {
            out->has_extern_c = T_TRUE;
        }
        st->linkage = (st->linkage + (t_u32)1U) % (t_u32)4U;
    } else {
        st->linkage = (t_u32)0U;
    }
    st->member = ((st->member == (t_u32)1U) && (r->ch == (t_u8)'=')) ? (t_u32)2U : (t_u32)0U;
    if (r->literal == T_TRUE) {
        st->prev_was_dot = T_FALSE;
        st->designates = T_FALSE;
        st->prev_was_colon = T_FALSE;
    } else if ((r->ch == (t_u8)'#') && (first == T_TRUE)) {
        st->at = CSCAN_AT_HASH;
        st->joined = r->joined;
    } else {
        cscan_take_punct(st, r->ch, out);
    }
}

/* Take one character of the text. */
static void cscan_take(cscan_state_t *st, cscan_reader_t *r, t_cscan_result_t *out)
{
    const t_u8 ch = r->ch;
    const t_bool code = (r->literal == T_TRUE) ? T_FALSE : T_TRUE;

    if (st->member == (t_u32)2U) {
        if (ch != (t_u8)'=') {
            out->feature_flags |= T_CSCAN_FEAT_DESIGNATED_INIT;
        }
        st->member = (t_u32)0U;
    }
    if (st->at == (t_u32)CSCAN_AT_NAME) {
        if (r->quote != (t_u8)0U) {
            cscan_append(st, ch);
            return;
        }
        if (st->tok_len > 0U) {
            cscan_classify_header(st->tok, st->tok_len, st->is_angle, out);
            st->tok_len = 0U;
        }
        st->at = CSCAN_AT_REST;
    }
    if ((code == T_TRUE) && ((cscan_is_ident_start(ch) == T_TRUE) ||
                             ((st->tok_len > 0U) && (cscan_is_ident_char(ch) == T_TRUE)))) {
        cscan_append(st, ch);
        st->line_has_code = T_TRUE;
        st->at_line_start = T_FALSE;
        st->prev_was_colon = T_FALSE;
        return;
    }
    if (st->tok_len > 0U) {
        cscan_take_word(st, out);
    }
    t_assert(st->tok_len == 0U);
    if ((code == T_TRUE) && (ch == (t_u8)'\n')) {
        cscan_end_line(st, r, out);
    } else if ((code == T_TRUE) && (cscan_is_space(ch) == T_TRUE)) {
        st->prev_was_colon = T_FALSE;
    } else {
        cscan_take_mark(st, r, out);
    }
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

/* Start to read buf[0 .. len - 1]. */
static void cscan_open(cscan_reader_t *r, cscan_state_t *st, const t_u8 *buf, size_t len)
{
    r->buf = buf;
    r->len = len;
    r->next = 0U;
    r->joined = 0UL;
    r->comments = 0UL;
    r->slashes = T_FALSE;
    r->ch = (t_u8)0U;
    r->held = (t_u8)0U;
    r->quote = (t_u8)0U;
    r->comment = (t_u8)0U;
    r->last = (t_u8)0U;
    r->run = (t_u8)CSCAN_RUN_NONE;
    r->literal = T_FALSE;
    r->escaped = T_FALSE;
    st->tok[0] = '\0';
    st->tok_len = 0U;
    st->at = (t_u32)CSCAN_AT_CODE;
    st->joined = 0UL;
    st->brace_depth = 0UL;
    st->linkage = 0UL;
    st->member = 0UL;
    st->designates = T_FALSE;
    st->is_angle = T_FALSE;
    st->at_line_start = T_TRUE;
    st->line_has_code = T_FALSE;
    st->prev_was_dot = T_FALSE;
    st->prev_was_colon = T_FALSE;
    t_assert((buf != NULL) || (len == 0U));
}

t_bool t_cscan_buffer(const t_u8 *buf,
                      size_t len,
                      t_bool is_cpp_ext,
                      t_cscan_result_t *out)
{
    cscan_reader_t r;
    cscan_state_t st;
    t_bool more = T_TRUE;
    t_u32 dep_mask;

    if ((out == NULL) || ((buf == NULL) && (len > 0U))) {
        return T_FALSE;
    }
    t_assert((is_cpp_ext == T_FALSE) || (is_cpp_ext == T_TRUE));

    t_cscan_result_init(out);
    cscan_open(&r, &st, buf, len);
    /* Each round reads one byte; the last one reads a new-line past the end. */
    while (more == T_TRUE) {
        more = ((r.next < len) || (r.held != (t_u8)0U)) ? T_TRUE : T_FALSE;
        if (cscan_read(&r) == T_TRUE) {
            cscan_take(&st, &r, out);
        }
    }
    out->comment_lines = r.comments;
    if (r.slashes == T_TRUE) {
        out->feature_flags |= T_CSCAN_FEAT_LINE_COMMENT;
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
