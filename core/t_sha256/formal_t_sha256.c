/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_sha256.h"

/* Message length of the split proof: two blocks, so every streaming path runs. */
enum {
    FORMAL_LEN = 128
};
/* Number of split points checked. */
enum {
    FORMAL_CUTS = 9
};

/*
 * Bounds and error-path proof for t_sha256 under CBMC. The message and its
 * split points are concrete, so the compression folds to constants while
 * every streaming path (buffered tail, block completed in place, blocks
 * straight from input, one or two padding blocks) is checked for bounds,
 * pointers and unsigned wraparound. Digest bytes, the hex capacity and the
 * flipped byte are symbolic for the formatting and comparison bounds.
 */
int main(void)
{
    static const t_u32 cuts[FORMAL_CUTS] = { 0U, 1U, 55U, 56U, 63U, 64U, 65U, 120U, 128U };
    t_u8 msg[FORMAL_LEN];
    t_u8 d[T_SHA256_DIGEST_SIZE];
    t_u8 e[T_SHA256_DIGEST_SIZE];
    char hex[T_SHA256_HEX_SIZE];
    t_u32 need = 0U;
    t_u32 cap = t_nondet_u32();
    t_u32 idx = t_nondet_u32() % T_SHA256_DIGEST_SIZE;
    t_sha256_ctx_t ctx;
    t_u32 i;

    for (i = 0U; i < T_SHA256_BLOCK_SIZE; ++i) {
        msg[i] = (t_u8)((i * 7U) & 0xFFU);
        msg[i + T_SHA256_BLOCK_SIZE] = (t_u8)((i * 5U) & 0xFFU);
    }
    t_assert(t_sha256_hash(msg, FORMAL_LEN, d) == T_SHA256_OK);
    for (i = 0U; i < FORMAL_CUTS; ++i) {
        t_assert(t_sha256_init(&ctx) == T_SHA256_OK);
        t_assert(t_sha256_update(&ctx, msg, cuts[i]) == T_SHA256_OK);
        t_assert(t_sha256_update(&ctx, &msg[cuts[i]], FORMAL_LEN - cuts[i]) == T_SHA256_OK);
        t_assert(t_sha256_final(&ctx, e) == T_SHA256_OK);
        t_assert(t_sha256_equal(d, e) == T_TRUE);
    }
    t_assert(t_sha256_final(&ctx, e) == T_SHA256_ERR_FINALIZED);
    t_assert(t_sha256_update(&ctx, msg, cap) == T_SHA256_ERR_FINALIZED);
    t_assert(t_sha256_update(NULL, msg, cap) == T_SHA256_ERR_ARG);
    t_assert(t_sha256_hash(NULL, cap | 1U, d) == T_SHA256_ERR_ARG);
    for (i = 0U; i < T_SHA256_DIGEST_SIZE; ++i) {
        d[i] = t_nondet_u8();
        e[i] = d[i];
    }
    t_assert(t_sha256_equal(d, e) == T_TRUE);
    e[idx] = (t_u8)(e[idx] ^ 1U);
    t_assert(t_sha256_equal(d, e) == T_FALSE);
    /* Formatting writes inside hex_cap for any capacity. */
    if (cap < T_SHA256_HEX_SIZE) {
        t_assert(t_sha256_to_hex(d, hex, cap, &need) == T_SHA256_ERR_CAPACITY);
    } else {
        t_assert(t_sha256_to_hex(d, hex, cap, &need) == T_SHA256_OK);
        t_assert(hex[T_SHA256_HEX_SIZE - 1U] == '\0');
    }
    t_assert(need == T_SHA256_HEX_SIZE);
    t_assert(t_sha256_to_hex(d, NULL, cap | 1U, &need) == T_SHA256_ERR_ARG);
    t_assert(t_sha256_to_hex(d, NULL, 0U, &need) == T_SHA256_ERR_CAPACITY);
    return 0;
}
