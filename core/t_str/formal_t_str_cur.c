/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_str.h"

/*
 * CBMC proof of the cursor reader (CP 7.9). The buffer is a view of
 * symbolic length <= CUR_CAP at the end of its storage (a read past the
 * view is a read past the storage, reported by the bounds check), with
 * symbolic bytes. CUR_OPS operations of symbolic kind and symbolic count
 * run against a reference position:
 *   - each read is OK exactly when enough bytes are left, and then returns
 *     the bytes at the reference position (multi-byte values composed here
 *     independently, little- and big-endian) and advances by its width;
 *   - a read that does not fit is RANGE and changes neither the position
 *     nor the out value; peek never moves; remaining + pos == len always;
 *   - read_bytes returns the sub-view at the position (no copy).
 */

/* Capacity of the cursor's buffer and the number of operations. */
enum { CUR_CAP = 6, CUR_OPS = 4 };

/* Operation kinds. */
enum {
    OP_U8 = 0, OP_LE16 = 1, OP_LE32 = 2, OP_BE16 = 3, OP_BE32 = 4,
    OP_PEEK = 5, OP_SKIP = 6, OP_BYTES = 7, OP_KINDS = 8
};

/* The bytes the operation of kind op needs (n for skip and read_bytes). */
static t_u32 op_width(t_u32 op, t_u32 n)
{
    t_u32 w = 1U;

    if ((op == (t_u32)OP_LE16) || (op == (t_u32)OP_BE16)) {
        w = 2U;
    } else if ((op == (t_u32)OP_LE32) || (op == (t_u32)OP_BE32)) {
        w = 4U;
    } else if ((op == (t_u32)OP_SKIP) || (op == (t_u32)OP_BYTES)) {
        w = n;
    } else {
        w = 1U;
    }
    return w;
}

/* Run one operation of kind op and check it against the reference *ref. */
static void check_op(t_str_cursor_t *c, t_bytes_t v, t_u32 *ref, t_u32 op, t_u32 n)
{
    t_u32 w = op_width(op, n);
    /* Written apart from the implementation's test: the read ends inside the view. */
    t_bool fits = ((w <= v.len) && (*ref <= (v.len - w))) ? T_TRUE : T_FALSE;
    t_u8 b = 0xA5U;
    t_u16 h = 0xA5A5U;
    t_u32 x = 0xA5A5A5A5U;
    t_bytes_t r;
    t_u32 p = *ref;
    t_str_status_t st;

    r.ptr = NULL;
    r.len = 0xA5A5A5A5U;
    if (op == (t_u32)OP_U8) {
        st = t_str_cur_read_u8(c, &b);
        t_assert(((fits == T_FALSE) || (b == v.ptr[p])) ? T_TRUE : T_FALSE);
        t_assert(((fits == T_TRUE) || (b == 0xA5U)) ? T_TRUE : T_FALSE);
    } else if (op == (t_u32)OP_LE16) {
        st = t_str_cur_read_le16(c, &h);
        t_assert(((fits == T_FALSE) || (h == (t_u16)((t_u32)v.ptr[p] | ((t_u32)v.ptr[p + 1U] << 8)))) ? T_TRUE : T_FALSE);
        t_assert(((fits == T_TRUE) || (h == 0xA5A5U)) ? T_TRUE : T_FALSE);
    } else if (op == (t_u32)OP_BE16) {
        st = t_str_cur_read_be16(c, &h);
        t_assert(((fits == T_FALSE) || (h == (t_u16)(((t_u32)v.ptr[p] << 8) | (t_u32)v.ptr[p + 1U]))) ? T_TRUE : T_FALSE);
        t_assert(((fits == T_TRUE) || (h == 0xA5A5U)) ? T_TRUE : T_FALSE);
    } else if (op == (t_u32)OP_LE32) {
        st = t_str_cur_read_le32(c, &x);
        t_assert(((fits == T_FALSE)
                 || (x == ((t_u32)v.ptr[p] | ((t_u32)v.ptr[p + 1U] << 8) | ((t_u32)v.ptr[p + 2U] << 16)
                           | ((t_u32)v.ptr[p + 3U] << 24)))) ? T_TRUE : T_FALSE);
        t_assert(((fits == T_TRUE) || (x == 0xA5A5A5A5U)) ? T_TRUE : T_FALSE);
    } else if (op == (t_u32)OP_BE32) {
        st = t_str_cur_read_be32(c, &x);
        t_assert(((fits == T_FALSE)
                 || (x == (((t_u32)v.ptr[p] << 24) | ((t_u32)v.ptr[p + 1U] << 16) | ((t_u32)v.ptr[p + 2U] << 8)
                           | (t_u32)v.ptr[p + 3U]))) ? T_TRUE : T_FALSE);
        t_assert(((fits == T_TRUE) || (x == 0xA5A5A5A5U)) ? T_TRUE : T_FALSE);
    } else if (op == (t_u32)OP_PEEK) {
        st = t_str_cur_peek_u8(c, &b);
        t_assert(((fits == T_FALSE) || (b == v.ptr[p])) ? T_TRUE : T_FALSE);
        t_assert(((fits == T_TRUE) || (b == 0xA5U)) ? T_TRUE : T_FALSE);
        w = 0U;
    } else if (op == (t_u32)OP_SKIP) {
        st = t_str_cur_skip(c, n);
    } else {
        st = t_str_cur_read_bytes(c, n, &r);
        t_assert(((fits == T_FALSE) || (r.len == n)) ? T_TRUE : T_FALSE);
        t_assert(((fits == T_FALSE) || (r.ptr == ((p < v.len) ? &v.ptr[p] : v.ptr))) ? T_TRUE : T_FALSE);
        t_assert(((fits == T_TRUE) || ((r.ptr == NULL) && (r.len == 0xA5A5A5A5U))) ? T_TRUE : T_FALSE);
    }
    t_assert(((st == T_STR_OK) == (fits == T_TRUE)) ? T_TRUE : T_FALSE);
    t_assert(((st == T_STR_OK) || (st == T_STR_RANGE)) ? T_TRUE : T_FALSE);
    if (fits == T_TRUE) {
        *ref = p + w;
    }
}

static void prove_cursor(void)
{
    static t_u8 buf[CUR_CAP];
    t_str_cursor_t c;
    t_bytes_t v;
    t_u32 len = t_nondet_u32();
    t_u32 ref = 0U;
    t_u32 pos = 0xA5A5A5A5U;
    t_u32 rem = 0xA5A5A5A5U;
    t_u32 i;
    t_u32 op;
    t_u32 n;

    for (i = 0U; i < (t_u32)CUR_CAP; ++i) {
        buf[i] = t_nondet_u8();
    }
    t_assume((len <= (t_u32)CUR_CAP) ? T_TRUE : T_FALSE);
    v.len = len;
    v.ptr = (len == 0U) ? NULL : &buf[(t_u32)CUR_CAP - len];
    t_assert((t_str_cur_init(&c, v) == T_STR_OK) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)CUR_OPS; ++i) {
        op = t_nondet_u32();
        n = t_nondet_u32();
        t_assume((op < (t_u32)OP_KINDS) ? T_TRUE : T_FALSE);
        check_op(&c, v, &ref, op, n);
        t_assert((t_str_cur_pos(&c, &pos) == T_STR_OK) ? T_TRUE : T_FALSE);
        t_assert((t_str_cur_remaining(&c, &rem) == T_STR_OK) ? T_TRUE : T_FALSE);
        t_assert(((pos == ref) && (rem == (len - ref))) ? T_TRUE : T_FALSE);
    }
}

/* A cursor over an invalid view, NULL cursors and NULL outs are ERR_ARG. */
static void prove_cursor_args(void)
{
    t_str_cursor_t c;
    t_bytes_t bad;
    t_u8 b = 0xA5U;
    t_u32 x = 0xA5A5A5A5U;

    bad.ptr = NULL;
    bad.len = t_nondet_u32();
    t_assume((bad.len > 0U) ? T_TRUE : T_FALSE);
    t_assert((t_str_cur_init(&c, bad) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_str_cur_init(NULL, bad) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_str_cur_read_u8(NULL, &b) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_str_cur_read_le32(NULL, &x) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_str_cur_skip(NULL, 1U) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert(((b == 0xA5U) && (x == 0xA5A5A5A5U)) ? T_TRUE : T_FALSE);
}

int main(void)
{
    prove_cursor();
    prove_cursor_args();
    return 0;
}
