/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "t_sha256.h"

static void formal_arg_validation(void)
{
    t_u8 digest[T_SHA256_DIGEST_SIZE];
    char hex[T_SHA256_HEX_SIZE];
    t_sha256_ctx_t ctx;

    T_ASSERT(t_sha256_init(NULL) == (t_i32)T_SHA256_ERR_ARG);
    T_ASSERT(t_sha256_update(NULL, (const t_u8 *)"a", (t_u32)1U) ==
             (t_i32)T_SHA256_ERR_ARG);
    T_ASSERT(t_sha256_final(NULL, digest) == (t_i32)T_SHA256_ERR_ARG);
    T_ASSERT(t_sha256_hash(NULL, (t_u32)1U, digest) == (t_i32)T_SHA256_ERR_ARG);
    T_ASSERT(t_sha256_to_hex(digest, hex, (t_u32)64U) == (t_i32)T_SHA256_ERR_ARG);

    T_ASSERT(t_sha256_init(&ctx) == (t_i32)T_SHA256_OK);
    T_ASSERT(t_sha256_final(&ctx, digest) == (t_i32)T_SHA256_OK);
    T_ASSERT(t_sha256_update(&ctx, (const t_u8 *)"a", (t_u32)1U) ==
             (t_i32)T_SHA256_ERR_ARG);
    T_ASSERT(t_sha256_final(&ctx, digest) == (t_i32)T_SHA256_ERR_ARG);
}

static void formal_overflow_guard(void)
{
    t_sha256_ctx_t ctx;
    t_u8 buf[16];
    t_u32 lo;
    t_u32 i;
    t_i32 rc;

    for (i = (t_u32)0U; i < (t_u32)16U; ++i) {
        buf[i] = (t_u8)0x5AU;
    }
    T_ASSERT(t_sha256_init(&ctx) == (t_i32)T_SHA256_OK);

    lo = (t_u32)0xFFFFFFE0UL + (t_nondet_u32() & (t_u32)31U);
    ctx.bytes_hi = (t_u32)0x1FFFFFFFUL;
    ctx.bytes_lo = lo;

    rc = t_sha256_update(&ctx, buf, (t_u32)16U);
    if (lo >= (t_u32)0xFFFFFFF0UL) {
        T_ASSERT(rc == (t_i32)T_SHA256_ERR_OVERFLOW);
        T_ASSERT(ctx.bytes_hi == (t_u32)0x1FFFFFFFUL);
        T_ASSERT(ctx.bytes_lo == lo);
    } else {
        T_ASSERT(rc == (t_i32)T_SHA256_OK);
        T_ASSERT(ctx.bytes_hi == (t_u32)0x1FFFFFFFUL);
        T_ASSERT(ctx.bytes_lo == (lo + (t_u32)16U));
    }
}

static void formal_padding_and_blocks(void)
{
    t_sha256_ctx_t ctx;
    t_u8 buf[64];
    t_u8 digest[T_SHA256_DIGEST_SIZE];
    t_u32 i;

    for (i = (t_u32)0U; i < (t_u32)64U; ++i) {
        buf[i] = (t_u8)i;
    }

    T_ASSERT(t_sha256_init(&ctx) == (t_i32)T_SHA256_OK);
    T_ASSERT(t_sha256_update(&ctx, buf, (t_u32)55U) == (t_i32)T_SHA256_OK);
    T_ASSERT(ctx.buf_len == (t_u32)55U);
    T_ASSERT(t_sha256_final(&ctx, digest) == (t_i32)T_SHA256_OK);
    T_ASSERT(ctx.finalized == T_TRUE);

    T_ASSERT(t_sha256_init(&ctx) == (t_i32)T_SHA256_OK);
    T_ASSERT(t_sha256_update(&ctx, buf, (t_u32)56U) == (t_i32)T_SHA256_OK);
    T_ASSERT(ctx.buf_len == (t_u32)56U);
    T_ASSERT(t_sha256_final(&ctx, digest) == (t_i32)T_SHA256_OK);
    T_ASSERT(ctx.finalized == T_TRUE);

    T_ASSERT(t_sha256_init(&ctx) == (t_i32)T_SHA256_OK);
    T_ASSERT(t_sha256_update(&ctx, buf, (t_u32)64U) == (t_i32)T_SHA256_OK);
    T_ASSERT(ctx.buf_len == (t_u32)0U);
    T_ASSERT(t_sha256_final(&ctx, digest) == (t_i32)T_SHA256_OK);
    T_ASSERT(ctx.finalized == T_TRUE);

    for (i = (t_u32)0U; i < (t_u32)T_SHA256_BLOCK_SIZE; ++i) {
        T_ASSERT(ctx.buf[i] == (t_u8)0U);
    }
    for (i = (t_u32)0U; i < (t_u32)8U; ++i) {
        T_ASSERT(ctx.state[i] == (t_u32)0U);
    }
}

static void formal_to_hex_and_equal(void)
{
    t_u8 a[T_SHA256_DIGEST_SIZE];
    t_u8 b[T_SHA256_DIGEST_SIZE];
    char hex[T_SHA256_HEX_SIZE];
    t_u32 cap;
    t_u32 i;
    t_i32 rc;

    for (i = (t_u32)0U; i < (t_u32)T_SHA256_DIGEST_SIZE; ++i) {
        a[i] = t_nondet_u8();
        b[i] = a[i];
    }

    cap = t_nondet_u32() & (t_u32)63U;
    T_ASSERT(t_sha256_to_hex(a, hex, cap) == (t_i32)T_SHA256_ERR_ARG);

    rc = t_sha256_to_hex(a, hex, (t_u32)T_SHA256_HEX_SIZE);
    T_ASSERT(rc == (t_i32)T_SHA256_OK);
    T_ASSERT(hex[64] == '\0');
    for (i = (t_u32)0U; i < (t_u32)64U; ++i) {
        char ch = hex[i];
        t_bool is_digit = ((ch >= '0') && (ch <= '9')) ? T_TRUE : T_FALSE;
        t_bool is_alpha = ((ch >= 'a') && (ch <= 'f')) ? T_TRUE : T_FALSE;
        T_ASSERT((is_digit == T_TRUE) || (is_alpha == T_TRUE));
    }

    T_ASSERT(t_sha256_equal(a, b) == T_TRUE);
    {
        t_u32 idx = t_nondet_u32() & (t_u32)31U;
        t_u32 bit = (t_u32)1U << (t_nondet_u8() & (t_u8)7U);
        b[idx] = (t_u8)(b[idx] ^ (t_u8)bit);
        T_ASSERT(t_sha256_equal(a, b) == T_FALSE);
    }
}

int main(void)
{
    formal_arg_validation();
    formal_overflow_guard();
    formal_padding_and_blocks();
    formal_to_hex_and_equal();
    return 0;
}
