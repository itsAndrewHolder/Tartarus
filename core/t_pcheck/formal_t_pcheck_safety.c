/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "t_pcheck.h"

/*
 * CBMC proof of t_pcheck_has_safety_comment (CP 9.13m) on texts of TEXT_BYTES
 * bytes that hold "SAFETY" at each place where the marker fits; its colon and
 * the other three bytes are free, line ends included. For any target line the
 * answer is T_TRUE exactly when the colon is there and the marker's line is
 * the target or one of the two before it. The marker cannot overlap itself,
 * so such a text holds no second one. A marker that len cuts does not count,
 * and without a text, a length or a line the answer is T_FALSE. Longer texts
 * are left to the unit tests.
 */

/* Bytes of a text and of the marker "SAFETY:"; the places where it fits. */
enum { TEXT_BYTES = 10, MARKER_BYTES = 7, PLACES = 4 };

/* "SAFETY" at at[0 .. MARKER_BYTES-2]: the colon is the caller's. */
static void put_word(t_u8 *at)
{
    static const char word[] = "SAFETY";
    t_u32 i;

    for (i = 0U; i < ((t_u32)MARKER_BYTES - 1U); ++i) {
        at[i] = (t_u8)word[i];
    }
}

/* The marker at buf[place], maybe without its colon, between free bytes. */
static void prove_place(t_u32 place)
{
    t_u8 buf[TEXT_BYTES];
    t_u32 target = t_nondet_u32();
    t_u32 line = 1U;
    t_bool want = T_FALSE;
    t_u32 i;

    for (i = 0U; i < (t_u32)TEXT_BYTES; ++i) {
        buf[i] = t_nondet_u8();
    }
    put_word(&buf[place]);
    for (i = 0U; i < place; ++i) {
        if (buf[i] == (t_u8)'\n') {
            line = line + 1U;
        }
    }
    if ((buf[(place + (t_u32)MARKER_BYTES) - 1U] == (t_u8)':') && (target >= line)) {
        want = ((target - line) <= 2U) ? T_TRUE : T_FALSE;
    }
    t_assert((t_pcheck_has_safety_comment(buf, (t_u32)TEXT_BYTES, target) == want) ? T_TRUE
                                                                                   : T_FALSE);
}

/* The marker alone in line 1: its last byte counts only inside len. */
static void prove_edges(void)
{
    const t_u32 all = (t_u32)MARKER_BYTES;
    t_u8 buf[MARKER_BYTES];

    put_word(buf);
    buf[MARKER_BYTES - 1] = (t_u8)':';
    t_assert(t_pcheck_has_safety_comment(buf, all, 1U));
    t_assert((t_pcheck_has_safety_comment(buf, all - 1U, 1U) == T_FALSE) ? T_TRUE : T_FALSE);
    t_assert((t_pcheck_has_safety_comment(buf, 0U, 1U) == T_FALSE) ? T_TRUE : T_FALSE);
    t_assert((t_pcheck_has_safety_comment(buf, all, 0U) == T_FALSE) ? T_TRUE : T_FALSE);
    t_assert((t_pcheck_has_safety_comment(NULL, all, 1U) == T_FALSE) ? T_TRUE : T_FALSE);
}

int main(void)
{
    t_u32 place;

    for (place = 0U; place < (t_u32)PLACES; ++place) {
        prove_place(place);
    }
    prove_edges();
    return 0;
}
