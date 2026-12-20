/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "big.h"

/*
 * TestFmtPagedEqualsFixed (CP 7.11): one pseudo-random append sequence (an
 * LCG with a fixed seed: strings, chars, byte runs with NULs, and every
 * number append, including refused hex widths early on) runs on a fixed
 * builder over a 64 KB static buffer and on a paged builder over a space
 * of BIG_PAGES pages (64 KB), both generated from the sb template as "big".
 * Every call must return the same status on both. The sequence fills the
 * builders to exactly 65536 chars, then one more char is OVERFLOW on both.
 * The paged content is read back with copy_out in uneven chunks and
 * compared with the fixed buffer char by char.
 */

/* The output size: 64 KB, BIG_PAGES * BIG_PER_PAGE. */
static const t_u32 total = 65536UL;

static char fixed_buf[65536UL];
static char back[1031];
static big_t fx;
static big_t pg;
static t_page_space_t space;
static t_page_entry_t table[BIG_PAGES];

static t_u32 lcg_state = 12345U;

/* The next pseudo-random value. */
static t_u32 lcg(void)
{
    lcg_state = (lcg_state * 1103515245UL) + 12345UL;
    return lcg_state >> 1U;
}

/* Statuses that differed between the two builders. */
static t_u32 status_bad = 0U;

/* Record whether the two statuses agree. */
static void same(big_status_t a, big_status_t b)
{
    if (a != b) {
        status_bad = status_bad + 1U;
    }
}

/* One pseudo-random append on both builders; refuse_width allows width 33. */
static void one_op(t_bool refuse_width)
{
    static const char *const words[4] = { "id=", " delta=", "\n", "name: x" };
    char run[9];
    t_u32 r = lcg();
    t_u32 kind = r % 9U;
    t_u32 v = lcg();
    t_u32 k;

    if (kind == 0U) {
        same(big_append_str(&fx, words[v & 3U]), big_append_str(&pg, words[v & 3U]));
    } else if (kind == 1U) {
        char c = (char)(0x20U + (v % 95U));

        same(big_append_char(&fx, c), big_append_char(&pg, c));
    } else if (kind == 2U) {
        for (k = 0U; k < 9U; ++k) {
            run[k] = ((k & 3U) == 0U) ? '\0' : (char)(0x41U + ((v + k) % 26U));
        }
        same(big_append_bytes(&fx, run, v % 10U), big_append_bytes(&pg, run, v % 10U));
    } else if (kind == 3U) {
        same(big_append_u32_dec(&fx, v), big_append_u32_dec(&pg, v));
    } else if (kind == 4U) {
        t_u32 w = (refuse_width == T_TRUE) ? (v % 34U) : (v % 12U);

        same(big_append_u32_hex(&fx, v, w), big_append_u32_hex(&pg, v, w));
    } else if (kind == 5U) {
        /* v >> 1 fits a t_i32, so the conversion and the difference are exact. */
        t_i32 iv = (t_i32)(v >> 1) - (t_i32)1073741824L;

        same(big_append_i32_dec(&fx, iv), big_append_i32_dec(&pg, iv));
    } else if (kind == 6U) {
        t_u64 x = t_u64_add(t_u64_shl(t_u64_from_u32(lcg()), 32U), t_u64_from_u32(v));

        same(big_append_u64_dec(&fx, x), big_append_u64_dec(&pg, x));
    } else if (kind == 7U) {
        t_u64 x = t_u64_add(t_u64_shl(t_u64_from_u32(v >> 7U), 32U), t_u64_from_u32(v));

        same(big_append_u64_hex(&fx, x, v % 20U), big_append_u64_hex(&pg, x, v % 20U));
    } else {
        same(big_append_bytes(&fx, NULL, 0U), big_append_bytes(&pg, NULL, 0U));
    }
}

int main(void)
{
    t_u32 n = (t_u32)BIG_PAGES;
    t_u32 ops = 0U;
    t_u32 refused = 0U;
    t_u32 byte_bad = 0U;
    t_u32 pins = 0U;
    t_u32 at = 0U;
    t_u32 k;

    t_assert((t_page_space_init(&space, n, table, n, &T_PAGE_OPS_NONE) == T_PAGE_OK) ? T_TRUE
                                                                                     : T_FALSE);
    t_assert((big_init_fixed(&fx, fixed_buf, total) == BIG_OK) ? T_TRUE : T_FALSE);
    t_assert((big_init_paged(&pg, &space) == BIG_OK) ? T_TRUE : T_FALSE);
    t_assert((big_cap(&pg) == total) ? T_TRUE : T_FALSE);
    /* A refused width early on: both record ERR_ARG; clear and go on. */
    while (big_status(&fx) == BIG_OK) {
        one_op(T_TRUE);
        ops = ops + 1U;
    }
    same(big_status(&fx), big_status(&pg));
    refused = (big_status(&fx) == BIG_ERR_ARG) ? 1U : 0U;
    same(big_clear(&fx), big_clear(&pg));
    while (((total - big_len(&fx)) >= 40U) && (big_status(&fx) == BIG_OK)) {
        one_op(T_FALSE);
        ops = ops + 1U;
    }
    while (big_len(&fx) < total) {
        same(big_append_char(&fx, '.'), big_append_char(&pg, '.'));
    }
    same(big_status(&fx), big_status(&pg));
    t_emit_u32("fixed_len", big_len(&fx));
    t_emit_u32("paged_len", big_len(&pg));
    while (at < total) {
        t_u32 chunk = ((total - at) < 1031U) ? (total - at) : (1000U + (at % 32U));

        same(big_copy_out(&pg, at, back, chunk), BIG_OK);
        for (k = 0U; k < chunk; ++k) {
            if (back[k] != fixed_buf[at + k]) {
                byte_bad = byte_bad + 1U;
            }
        }
        at = at + chunk;
    }
    same(big_append_char(&fx, '!'), BIG_OVERFLOW);
    same(big_append_char(&pg, '!'), BIG_OVERFLOW);
    for (k = 0U; k < n; ++k) {
        pins = pins + table[k].pins;
    }
    t_emit_u32("ops_ge_5000", (ops >= 5000U) ? 1U : 0U);
    t_emit_u32("refused_width", refused);
    t_emit_u32("status_bad", status_bad);
    t_emit_u32("byte_bad", byte_bad);
    t_emit_u32("pins", pins);
    t_emit_u32("final_len", big_len(&pg));
    return 0;
}
