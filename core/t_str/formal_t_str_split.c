/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_str.h"

/*
 * CBMC proof that split pieces tile the input (CP 7.9). The input is a view
 * of symbolic length <= SPLIT_CAP at the end of its buffer (so a read past
 * the view is a read past the buffer, reported by the bounds check), with
 * symbolic bytes drawn from {delimiter, other} and a symbolic delimiter.
 * Splitting it to the end:
 *   - every piece is a sub-range of the input that starts where the
 *     previous piece's delimiter ended (offset 0 for the first piece): it
 *     points at that offset, or at the input's ptr for an empty piece at
 *     the very end (t_str.h);
 *   - no piece contains the delimiter, and each piece but the last is
 *     followed by exactly one delimiter byte in the input;
 *   - the pieces' lengths plus one delimiter between each two add up to the
 *     input's length, and the number of pieces is the number of delimiter
 *     bytes in the input plus one;
 *   - after the last piece the next call is END and writes nothing (later
 *     calls stay END: done is never cleared; the unit tests call it twice);
 *   - init on an invalid view, a NULL splitter or a NULL piece is ERR_ARG
 *     and changes neither the splitter nor the piece.
 */

/* Capacity of the input view. */
enum { SPLIT_CAP = 4 };

/* Calls to split_next: enough for SPLIT_CAP + 1 pieces and one END. */
enum { SPLIT_CALLS = SPLIT_CAP + 2 };

static void prove_tiling(void)
{
    static t_u8 buf[SPLIT_CAP];
    t_bytes_t v;
    t_bytes_t piece;
    t_str_split_t sp;
    t_u8 delim = t_nondet_u8();
    t_u8 other = t_nondet_u8();
    t_u32 len = t_nondet_u32();
    t_u32 off = 0U;
    t_u32 pieces = 0U;
    t_u32 delims = 0U;
    t_bool ended = T_FALSE;
    t_u32 call;
    t_u32 k;
    t_str_status_t st;

    t_assume((other != delim) ? T_TRUE : T_FALSE);
    t_assume((len <= (t_u32)SPLIT_CAP) ? T_TRUE : T_FALSE);
    for (k = 0U; k < (t_u32)SPLIT_CAP; ++k) {
        buf[k] = (t_nondet_u8() == 0U) ? delim : other;
    }
    v.len = len;
    v.ptr = (len == 0U) ? NULL : &buf[(t_u32)SPLIT_CAP - len];
    for (k = 0U; k < len; ++k) {
        if (v.ptr[k] == delim) {
            delims++;
        }
    }

    t_assert((t_str_split_init(&sp, v, delim) == T_STR_OK) ? T_TRUE : T_FALSE);
    for (call = 0U; call < (t_u32)SPLIT_CALLS; ++call) {
        piece.ptr = NULL;
        piece.len = 0xA5A5A5A5U;
        st = t_str_split_next(&sp, &piece);
        if (ended == T_TRUE) {
            t_assert(((st == T_STR_END) && (piece.ptr == NULL) && (piece.len == 0xA5A5A5A5U))
                     ? T_TRUE : T_FALSE);
        } else if (st == T_STR_END) {
            ended = T_TRUE;
            t_assert(((piece.ptr == NULL) && (piece.len == 0xA5A5A5A5U)) ? T_TRUE : T_FALSE);
        } else {
            t_assert((st == T_STR_OK) ? T_TRUE : T_FALSE);
            pieces++;
            /* The piece starts at off and lies inside the input. */
            t_assert(((off <= len) && (piece.len <= (len - off))) ? T_TRUE : T_FALSE);
            /* At &input[off]; an empty piece at the very end points at the input's ptr. */
            if (off < len) {
                t_assert((piece.ptr == &v.ptr[off]) ? T_TRUE : T_FALSE);
            } else {
                t_assert(((piece.len == 0U) && (piece.ptr == v.ptr)) ? T_TRUE : T_FALSE);
            }
            for (k = 0U; k < piece.len; ++k) {
                t_assert((piece.ptr[k] != delim) ? T_TRUE : T_FALSE);
            }
            off += piece.len;
            if (off < len) {
                /* Not the last piece: one delimiter follows it. */
                t_assert((v.ptr[off] == delim) ? T_TRUE : T_FALSE);
                off += 1U;
            }
        }
    }
    t_assert((ended == T_TRUE) ? T_TRUE : T_FALSE);
    t_assert((off == len) ? T_TRUE : T_FALSE);
    t_assert((pieces == (delims + 1U)) ? T_TRUE : T_FALSE);
}

/* Bad arguments are ERR_ARG and change nothing. */
static void prove_split_args(void)
{
    static t_u8 buf[SPLIT_CAP];
    t_str_split_t sp;
    t_bytes_t bad;
    t_bytes_t ok;
    t_bytes_t piece;

    bad.ptr = NULL;
    bad.len = t_nondet_u32();
    t_assume((bad.len > 0U) ? T_TRUE : T_FALSE);
    ok.ptr = buf;
    ok.len = (t_u32)SPLIT_CAP;
    piece.ptr = NULL;
    piece.len = 0xA5A5A5A5U;
    t_assert((t_str_split_init(&sp, ok, 0x2CU) == T_STR_OK) ? T_TRUE : T_FALSE);
    t_assert((t_str_split_init(&sp, bad, 0x2CU) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_str_split_init(NULL, ok, 0x2CU) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_str_split_next(&sp, NULL) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert((t_str_split_next(NULL, &piece) == T_STR_ERR_ARG) ? T_TRUE : T_FALSE);
    t_assert(((piece.ptr == NULL) && (piece.len == 0xA5A5A5A5U)) ? T_TRUE : T_FALSE);
    /* The failed calls left the splitter as the good init made it. */
    t_assert((t_str_split_next(&sp, &piece) == T_STR_OK) ? T_TRUE : T_FALSE);
    t_assert(((piece.ptr == &buf[0]) && (piece.len <= (t_u32)SPLIT_CAP)) ? T_TRUE : T_FALSE);
}

int main(void)
{
    prove_tiling();
    prove_split_args();
    return 0;
}
