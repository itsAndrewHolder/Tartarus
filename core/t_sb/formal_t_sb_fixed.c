/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_sb.h"

/*
 * CBMC proof of the string builder in fixed mode (CP 7.11). A builder over
 * the first cap chars (cap symbolic, 1..CAP_MAX) of a STORE_BYTES-char array
 * runs OPS symbolic appends, each a symbolic choice of append_bytes (a
 * NULL source included), append_char and append_str (a NUL anywhere, or
 * none within the room), with fresh symbolic arguments per call, and then
 * one number append, a symbolic choice of append_u32_dec, append_u32_hex
 * (width 0..8, or 33, which is ERR_ARG) and append_i32_dec on a 10-bit
 * value (up to 8 chars, past every cap here: the builder sees only the
 * digit string, whose formatting core/t_fmt's formal_t_fmt.c proves).
 * After every call the builder matches an independent model: the returned
 * status is the model's (the first failure, sticky: once set, every append
 * returns it and changes nothing), len <= cap, the content equals the
 * model's, a NUL follows it while len < cap and nothing failed, and no
 * char of the store from cap on ever changes (no write past the
 * capacity). Then view gives the buffer exactly when no append failed (and
 * writes nothing otherwise), and clear empties the builder and resets the
 * status.
 */

/* Store size, largest capacity, appends and source chars per append. */
enum { STORE_BYTES = 10, CAP_MAX = 8, OPS = 3, SRC = 4 };

static char store[STORE_BYTES];
static char before[STORE_BYTES];
static t_sb_t sb;
static t_u32 cap;

/* The model: content, length and recorded status. */
static char m_buf[CAP_MAX];
static t_u32 m_len;
static t_sb_status_t m_st;

/* A symbolic char. */
static char sym_char(void)
{
    return (char)t_nondet_u8();
}

/* The model's effect of appending src[0 .. n-1] (n <= T_FMT_WIDTH_MAX). */
static void model_put(const char *src, t_u32 n)
{
    t_u32 k;

    if (m_st == T_SB_OK) {
        if (n > (cap - m_len)) {
            m_st = T_SB_OVERFLOW;
        } else {
            for (k = 0U; k < n; ++k) {
                m_buf[m_len + k] = src[k];
            }
            m_len = m_len + n;
        }
    }
}

/* The model's effect of a refused argument. */
static void model_bad(void)
{
    if (m_st == T_SB_OK) {
        m_st = T_SB_ERR_ARG;
    }
}

/* The builder equals the model and the store past cap is untouched. */
static void check_state(t_sb_status_t got)
{
    t_u32 k;

    t_assert((got == m_st) ? T_TRUE : T_FALSE);
    t_assert((t_sb_status(&sb) == m_st) ? T_TRUE : T_FALSE);
    t_assert(((t_sb_len(&sb) == m_len) && (m_len <= cap)) ? T_TRUE : T_FALSE);
    for (k = 0U; k < (t_u32)STORE_BYTES; ++k) {
        if (k < m_len) {
            t_assert((store[k] == m_buf[k]) ? T_TRUE : T_FALSE);
        } else if (k >= cap) {
            t_assert((store[k] == before[k]) ? T_TRUE : T_FALSE);
        } else {
            /* Between len and cap: only the NUL is promised. */
        }
    }
    if ((m_st == T_SB_OK) && (m_len < cap)) {
        t_assert((store[m_len] == '\0') ? T_TRUE : T_FALSE);
    }
}

/* append_bytes with a symbolic length, maybe from NULL. */
static t_sb_status_t op_bytes(void)
{
    char src[SRC];
    t_u32 n = t_nondet_u32();
    t_u32 k;
    t_bool null_src = (t_nondet_u8() == 0U) ? T_TRUE : T_FALSE;
    t_sb_status_t st;

    t_assume((n <= (t_u32)SRC) ? T_TRUE : T_FALSE);
    for (k = 0U; k < (t_u32)SRC; ++k) {
        src[k] = sym_char();
    }
    if (null_src == T_TRUE) {
        st = t_sb_append_bytes(&sb, NULL, n);
        if (n > 0U) {
            model_bad();
        }
    } else {
        st = t_sb_append_bytes(&sb, src, n);
        model_put(src, n);
    }
    return st;
}

/* append_str of SRC symbolic chars then a NUL (an earlier NUL may end it). */
static t_sb_status_t op_str(void)
{
    char s[SRC + 1];
    t_u32 n = (t_u32)SRC;
    t_u32 k;
    t_sb_status_t st;

    for (k = 0U; k < (t_u32)SRC; ++k) {
        s[k] = sym_char();
    }
    s[SRC] = '\0';
    for (k = (t_u32)SRC; k > 0U; --k) {
        if (s[k - 1U] == '\0') {
            n = k - 1U;
        }
    }
    st = t_sb_append_str(&sb, s);
    model_put(s, n);
    return st;
}

/* A number append: decimal u32, hex u32 (maybe a refused width) or i32. */
static t_sb_status_t op_number(t_u32 which)
{
    t_u32 v = t_nondet_u32();
    t_u32 width = t_nondet_u32();
    t_fmt_digits_t dg;
    t_sb_status_t st;

    t_assume(((width <= 8U) || (width == 33U)) ? T_TRUE : T_FALSE);
    /* 10-bit values: up to 4 chars, 8 with a hex width (past any cap here). */
    t_assume((v <= 0x3FFU) ? T_TRUE : T_FALSE);
    if (which == 0U) {
        st = t_sb_append_u32_dec(&sb, v);
        t_assert((t_fmt_u32_dec(v, &dg) == T_FMT_OK) ? T_TRUE : T_FALSE);
        model_put(dg.d, dg.len);
    } else if (which == 1U) {
        st = t_sb_append_u32_hex(&sb, v, width);
        if (width == 33U) {
            model_bad();
        } else {
            t_assert((t_fmt_u32_hex(v, width, &dg) == T_FMT_OK) ? T_TRUE : T_FALSE);
            model_put(dg.d, dg.len);
        }
    } else {
        st = t_sb_append_i32_dec(&sb, (t_i32)v - 512);
        t_assert((t_fmt_i32_dec((t_i32)v - 512, &dg) == T_FMT_OK) ? T_TRUE : T_FALSE);
        model_put(dg.d, dg.len);
    }
    return st;
}

/* One symbolic append. */
static void one_op(void)
{
    t_u32 kind = t_nondet_u32();
    t_sb_status_t st;

    t_assume((kind < 3U) ? T_TRUE : T_FALSE);
    if (kind == 0U) {
        st = op_bytes();
    } else if (kind == 1U) {
        char c = sym_char();

        st = t_sb_append_char(&sb, c);
        model_put(&c, 1U);
    } else {
        st = op_str();
    }
    check_state(st);
}

int main(void)
{
    t_u32 k;
    const char *ptr = NULL;
    t_u32 len = 99U;
    t_u32 which;

    cap = t_nondet_u32();
    t_assume(((cap >= 1U) && (cap <= (t_u32)CAP_MAX)) ? T_TRUE : T_FALSE);
    for (k = 0U; k < (t_u32)STORE_BYTES; ++k) {
        store[k] = sym_char();
        before[k] = store[k];
    }
    m_len = 0U;
    m_st = T_SB_OK;
    t_assert((t_sb_init_fixed(&sb, NULL, cap) == T_SB_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_sb_init_fixed(&sb, store, 0U) == T_SB_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_sb_init_fixed(&sb, store, cap) == T_SB_OK) ? T_TRUE : T_FALSE);
    check_state(T_SB_OK);
    for (k = 0U; k < (t_u32)OPS; ++k) {
        one_op();
    }
    which = t_nondet_u32();
    t_assume((which < 3U) ? T_TRUE : T_FALSE);
    check_state(op_number(which));
    if (m_st == T_SB_OK) {
        t_assert((t_sb_view(&sb, &ptr, &len) == T_SB_OK) ? T_TRUE : T_FALSE);
        t_assert(((ptr == store) && (len == m_len)) ? T_TRUE : T_FALSE);
    } else {
        t_assert((t_sb_view(&sb, &ptr, &len) == m_st) ? T_TRUE : T_FALSE);
        t_assert(((ptr == NULL) && (len == 99U)) ? T_TRUE : T_FALSE);
    }
    t_assert((t_sb_clear(&sb) == T_SB_OK) ? T_TRUE : T_FALSE);
    m_len = 0U;
    m_st = T_SB_OK;
    check_state(T_SB_OK);
    return 0;
}
