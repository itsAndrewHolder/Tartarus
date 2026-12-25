/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_sb.h"

/*
 * CBMC proof of t_sb_append_u64_dec in fixed mode (CP 9.13m): six chosen
 * values with their written-out text, each appended after one char to a
 * builder of any capacity from 1 to CAP_MAX. The values sit at the borders
 * of the nine-digit chunks that core/t_fmt formats, with one, two and three
 * chunks. Every one divides in 32 steps on the pair backend of core/t_u64,
 * more than cbmc_unwind has: the gate asks this program again with 70. No other
 * value is shown here; those from 4294967296000000000 on, which take 64 steps,
 * are left to tests.
 */

/* Chosen values, largest capacity, and the store with one char more. */
enum { VALUES = 6, CAP_MAX = 21, STORE_BYTES = 22 };

/* A value by its two halves, its text and the text's length. */
typedef struct dec_case_s {
    t_u32 hi;
    t_u32 lo;
    const char *text;
    t_u32 n;
} dec_case_t;

/* Append the value of c after one char and compare with its text. */
static void prove_value(const dec_case_t *c, t_u32 cap)
{
    char store[STORE_BYTES];
    t_u64 v = t_u64_add(t_u64_shl(t_u64_from_u32(c->hi), 32U), t_u64_from_u32(c->lo));
    t_u32 k;
    t_sb_t sb;

    for (k = 0U; k < (t_u32)STORE_BYTES; ++k) {
        store[k] = '#';
    }
    t_assert((t_sb_init_fixed(&sb, store, cap) == T_SB_OK) ? T_TRUE : T_FALSE);
    t_assert((t_sb_append_char(&sb, 'n') == T_SB_OK) ? T_TRUE : T_FALSE);
    if (c->n < cap) {
        t_assert((t_sb_append_u64_dec(&sb, v) == T_SB_OK) ? T_TRUE : T_FALSE);
        t_assert((t_sb_len(&sb) == (c->n + 1U)) ? T_TRUE : T_FALSE);
        for (k = 0U; k < c->n; ++k) {
            t_assert((store[k + 1U] == c->text[k]) ? T_TRUE : T_FALSE);
        }
        t_assert((((c->n + 1U) == cap) || (store[c->n + 1U] == '\0')) ? T_TRUE : T_FALSE);
    } else {
        t_assert((t_sb_append_u64_dec(&sb, v) == T_SB_OVERFLOW) ? T_TRUE : T_FALSE);
        /* A later append is refused with the recorded status, whatever its length. */
        t_assert((t_sb_append_u64_dec(&sb, t_u64_from_u32(7U)) == T_SB_OVERFLOW) ? T_TRUE
                                                                                 : T_FALSE);
        t_assert((t_sb_status(&sb) == T_SB_OVERFLOW) ? T_TRUE : T_FALSE);
        t_assert((t_sb_len(&sb) == 1U) ? T_TRUE : T_FALSE);
        t_assert(((cap == 1U) || (store[1] == '\0')) ? T_TRUE : T_FALSE);
    }
    t_assert((store[0] == 'n') ? T_TRUE : T_FALSE);
    for (k = 1U; k < (t_u32)STORE_BYTES; ++k) {
        t_assert(((k < cap) || (store[k] == '#')) ? T_TRUE : T_FALSE);
    }
}

int main(void)
{
    static const dec_case_t cases[VALUES] = {
        { 0U, 0U, "0", 1U },
        { 0U, 999999999U, "999999999", 9U },
        { 0U, 1000000000U, "1000000000", 10U },
        { 1U, 0U, "4294967296", 10U },
        { 0x0DE0B6B3U, 0xA7640000U, "1000000000000000000", 19U },
        { 999999999U, 0xFFFFFFFFU, "4294967295999999999", 19U }
    };
    t_u32 cap = t_nondet_u32();
    t_u32 i;

    if ((cap == 0U) || (cap > (t_u32)CAP_MAX)) {
        cap = (t_u32)CAP_MAX;
    }
    t_assert((t_sb_append_u64_dec(NULL, t_u64_from_u32(7U)) == T_SB_ERR_ARG) ? T_TRUE : T_FALSE);
    for (i = 0U; i < (t_u32)VALUES; ++i) {
        prove_value(&cases[i], cap);
    }
    return 0;
}
