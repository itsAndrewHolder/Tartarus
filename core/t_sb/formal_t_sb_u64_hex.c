/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_sb.h"

/*
 * CBMC proof of t_sb_append_u64_hex in fixed mode (CP 9.13m). The builder
 * lies over the first cap chars (1..CAP_MAX) of a store and holds one char.
 * The value is any number below 2^36, so the text has 1 to PLACES
 * significant digits and those past the eighth come from the high half. The
 * width is 0..PLACES or any one that is refused; 10..32 are not tried here.
 * The text is compared with nibbles taken from the two halves, apart from
 * core/t_fmt. A failed append changes nothing and stays recorded.
 */

/* Most digits of a value, largest capacity, and the store with one char more. */
enum { PLACES = 9, CAP_MAX = 10, STORE_BYTES = 11 };

/* The digit of hi:lo at place (0 is the last one), as lower-case hex. */
static char digit_at(t_u32 hi, t_u32 lo, t_u32 place)
{
    static const char digits[16] = {
        '0', '1', '2', '3', '4', '5', '6', '7', '8', '9', 'a', 'b', 'c', 'd', 'e', 'f'
    };
    t_u32 nibble = (place < 8U) ? (lo >> (place * 4U)) : (hi >> ((place - 8U) * 4U));

    return digits[nibble & 0xFU];
}

/* The digits of hi:lo without leading zeros, or width when that is more. */
static t_u32 text_len(t_u32 hi, t_u32 lo, t_u32 width)
{
    t_u32 n = 1U;
    t_u32 place;

    for (place = 1U; place < (t_u32)PLACES; ++place) {
        const char digit = digit_at(hi, lo, place);

        if (digit != '0') {
            n = place + 1U;
        }
    }
    return (width > n) ? width : n;
}

/* The appended text stands after the first char, with a NUL when there is room. */
static void check_text(const char *store, t_u32 cap, const t_u32 half[2], t_u32 n)
{
    t_u32 place;

    t_assert(((n >= 1U) && (n < cap)) ? T_TRUE : T_FALSE);
    for (place = 0U; place < (t_u32)PLACES; ++place) {
        if (place < n) {
            t_assert((store[n - place] == digit_at(half[1], half[0], place)) ? T_TRUE : T_FALSE);
        }
    }
    if ((n + 1U) < cap) {
        t_assert((store[n + 1U] == '\0') ? T_TRUE : T_FALSE);
    }
}

/* One append of any such value at any such width into any such capacity. */
static void prove_append(void)
{
    char store[STORE_BYTES];
    t_u32 half[2];
    t_u32 width = t_nondet_u32();
    t_u32 cap = t_nondet_u32();
    t_u32 n;
    t_u32 k;
    t_u64 v;
    t_sb_t sb;
    t_sb_status_t want = T_SB_OK;

    half[0] = t_nondet_u32();
    half[1] = t_nondet_u32() & 0xFU;
    if ((width > (t_u32)PLACES) && (width <= (t_u32)T_FMT_WIDTH_MAX)) {
        width = (t_u32)T_FMT_WIDTH_MAX + 1U;
    }
    if ((cap == 0U) || (cap > (t_u32)CAP_MAX)) {
        cap = (t_u32)CAP_MAX;
    }
    store[0] = '#';
    for (k = 1U; k < (t_u32)STORE_BYTES; ++k) {
        store[k] = '#';
    }
    v = t_u64_add(t_u64_shl(t_u64_from_u32(half[1]), 32U), t_u64_from_u32(half[0]));
    n = text_len(half[1], half[0], width);
    if (width > (t_u32)T_FMT_WIDTH_MAX) {
        want = T_SB_ERR_ARG;
    } else if (n > (cap - 1U)) {
        want = T_SB_OVERFLOW;
    } else {
        /* The text fits. */
    }
    t_assert((t_sb_init_fixed(&sb, store, cap) == T_SB_OK) ? T_TRUE : T_FALSE);
    t_assert((t_sb_append_char(&sb, 'n') == T_SB_OK) ? T_TRUE : T_FALSE);
    t_assert((t_sb_append_u64_hex(&sb, v, width) == want) ? T_TRUE : T_FALSE);
    if (want == T_SB_OK) {
        t_assert((t_sb_len(&sb) == (n + 1U)) ? T_TRUE : T_FALSE);
        check_text(store, cap, half, n);
    } else {
        /* A later append that would fit is refused with the recorded status. */
        t_assert((t_sb_append_u64_hex(&sb, t_u64_from_u32(7U), 0U) == want) ? T_TRUE : T_FALSE);
        t_assert((t_sb_len(&sb) == 1U) ? T_TRUE : T_FALSE);
        t_assert(((cap == 1U) || (store[1] == '\0')) ? T_TRUE : T_FALSE);
    }
    t_assert((t_sb_status(&sb) == want) ? T_TRUE : T_FALSE);
    t_assert((store[0] == 'n') ? T_TRUE : T_FALSE);
    for (k = 1U; k < (t_u32)STORE_BYTES; ++k) {
        t_assert(((k < cap) || (store[k] == '#')) ? T_TRUE : T_FALSE);
    }
}

int main(void)
{
    t_assert((t_sb_append_u64_hex(NULL, t_u64_from_u32(7U), 0U) == T_SB_ERR_ARG) ? T_TRUE
                                                                                : T_FALSE);
    prove_append();
    return 0;
}
