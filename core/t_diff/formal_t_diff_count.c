/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "t_diff.h"

/*
 * CBMC proof of the count on one line "T_DIFF:1" whose third byte is free (CP
 * 9.13m): the line counts as an event exactly when that byte is 'D'. More than
 * one event, blanks and line endings are in formal_t_diff.c, with written-out
 * bytes.
 */

/* Bytes of the line, and the place of the marker's byte that is free. */
enum { EVENT_BYTES = 8, FREE_BYTE = 2 };

/* "T_DIFF:" and one payload byte at at[0 .. EVENT_BYTES-1]. */
static void put_event(t_u8 *at, t_u8 payload)
{
    static const char marker[] = "T_DIFF:";
    t_u32 i;

    for (i = 0U; i < ((t_u32)EVENT_BYTES - 1U); ++i) {
        at[i] = (t_u8)marker[i];
    }
    at[EVENT_BYTES - 1] = payload;
}

static void prove_count(void)
{
    t_u8 buf[EVENT_BYTES];
    t_u8 free_byte = t_nondet_u8();
    t_u32 count = 99U;
    t_u32 want = (free_byte == (t_u8)'D') ? 1U : 0U;

    put_event(buf, (t_u8)'1');
    buf[FREE_BYTE] = free_byte;
    t_assert((t_diff_count_events(buf, (t_u32)EVENT_BYTES, &count) == (t_i32)T_DIFF_OK)
                 ? T_TRUE : T_FALSE);
    t_assert((count == want) ? T_TRUE : T_FALSE);
}

int main(void)
{
    prove_count();
    return 0;
}
