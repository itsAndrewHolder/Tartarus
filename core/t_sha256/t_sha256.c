/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "t_sha256.h"

static t_u32 sha256_ch(t_u32 x, t_u32 y, t_u32 z)
{
    t_u32 not_x = (t_u32)(~x);
    return (t_u32)((x & y) ^ (not_x & z));
}

static t_u32 sha256_maj(t_u32 x, t_u32 y, t_u32 z)
{
    return (t_u32)((x & y) ^ (x & z) ^ (y & z));
}

static t_u32 sha256_big_sigma0(t_u32 x)
{
    t_u32 r2 = t_rotr_u32(x, (t_u32)2U);
    t_u32 r13 = t_rotr_u32(x, (t_u32)13U);
    t_u32 r22 = t_rotr_u32(x, (t_u32)22U);
    return (t_u32)(r2 ^ r13 ^ r22);
}

static t_u32 sha256_big_sigma1(t_u32 x)
{
    t_u32 r6 = t_rotr_u32(x, (t_u32)6U);
    t_u32 r11 = t_rotr_u32(x, (t_u32)11U);
    t_u32 r25 = t_rotr_u32(x, (t_u32)25U);
    return (t_u32)(r6 ^ r11 ^ r25);
}

static t_u32 sha256_small_sigma0(t_u32 x)
{
    t_u32 r7 = t_rotr_u32(x, (t_u32)7U);
    t_u32 r18 = t_rotr_u32(x, (t_u32)18U);
    t_u32 s3 = (t_u32)(x >> 3U);
    return (t_u32)(r7 ^ r18 ^ s3);
}

static t_u32 sha256_small_sigma1(t_u32 x)
{
    t_u32 r17 = t_rotr_u32(x, (t_u32)17U);
    t_u32 r19 = t_rotr_u32(x, (t_u32)19U);
    t_u32 s10 = (t_u32)(x >> 10U);
    return (t_u32)(r17 ^ r19 ^ s10);
}

static t_u32 sha256_load_be32(const t_u8 *src, t_u32 offset)
{
    t_u32 b0 = (t_u32)src[offset];
    t_u32 b1 = (t_u32)src[offset + (t_u32)1U];
    t_u32 b2 = (t_u32)src[offset + (t_u32)2U];
    t_u32 b3 = (t_u32)src[offset + (t_u32)3U];
    return (t_u32)((b0 << 24U) | (b1 << 16U) | (b2 << 8U) | b3);
}

static void sha256_store_be32(t_u8 *dst, t_u32 offset, t_u32 val)
{
    dst[offset] = (t_u8)((val >> 24U) & (t_u32)0xFFU);
    dst[offset + (t_u32)1U] = (t_u8)((val >> 16U) & (t_u32)0xFFU);
    dst[offset + (t_u32)2U] = (t_u8)((val >> 8U) & (t_u32)0xFFU);
    dst[offset + (t_u32)3U] = (t_u8)(val & (t_u32)0xFFU);
}

static void sha256_expand_schedule(const t_u8 block[T_SHA256_BLOCK_SIZE], t_u32 w[64])
{
    t_u32 i;

    for (i = (t_u32)0U; i < (t_u32)16U; ++i) {
        w[i] = sha256_load_be32(block, (t_u32)(i * (t_u32)4U));
    }
    T_ASSERT(w[0] == sha256_load_be32(block, (t_u32)0U));
    for (i = (t_u32)16U; i < (t_u32)64U; ++i) {
        t_u32 s0 = sha256_small_sigma0(w[i - (t_u32)15U]);
        t_u32 s1 = sha256_small_sigma1(w[i - (t_u32)2U]);
        t_u32 t_a = t_wrap_add_u32(s1, w[i - (t_u32)7U]);
        t_u32 t_b = t_wrap_add_u32(s0, w[i - (t_u32)16U]);
        w[i] = t_wrap_add_u32(t_a, t_b);
    }
}

static void sha256_compress(t_u32 state[8], const t_u8 block[T_SHA256_BLOCK_SIZE])
{
    static const t_u32 k_sha256[64] = {
        (t_u32)0x428a2f98UL, (t_u32)0x71374491UL, (t_u32)0xb5c0fbcfUL, (t_u32)0xe9b5dba5UL,
        (t_u32)0x3956c25bUL, (t_u32)0x59f111f1UL, (t_u32)0x923f82a4UL, (t_u32)0xab1c5ed5UL,
        (t_u32)0xd807aa98UL, (t_u32)0x12835b01UL, (t_u32)0x243185beUL, (t_u32)0x550c7dc3UL,
        (t_u32)0x72be5d74UL, (t_u32)0x80deb1feUL, (t_u32)0x9bdc06a7UL, (t_u32)0xc19bf174UL,
        (t_u32)0xe49b69c1UL, (t_u32)0xefbe4786UL, (t_u32)0x0fc19dc6UL, (t_u32)0x240ca1ccUL,
        (t_u32)0x2de92c6fUL, (t_u32)0x4a7484aaUL, (t_u32)0x5cb0a9dcUL, (t_u32)0x76f988daUL,
        (t_u32)0x983e5152UL, (t_u32)0xa831c66dUL, (t_u32)0xb00327c8UL, (t_u32)0xbf597fc7UL,
        (t_u32)0xc6e00bf3UL, (t_u32)0xd5a79147UL, (t_u32)0x06ca6351UL, (t_u32)0x14292967UL,
        (t_u32)0x27b70a85UL, (t_u32)0x2e1b2138UL, (t_u32)0x4d2c6dfcUL, (t_u32)0x53380d13UL,
        (t_u32)0x650a7354UL, (t_u32)0x766a0abbUL, (t_u32)0x81c2c92eUL, (t_u32)0x92722c85UL,
        (t_u32)0xa2bfe8a1UL, (t_u32)0xa81a664bUL, (t_u32)0xc24b8b70UL, (t_u32)0xc76c51a3UL,
        (t_u32)0xd192e819UL, (t_u32)0xd6990624UL, (t_u32)0xf40e3585UL, (t_u32)0x106aa070UL,
        (t_u32)0x19a4c116UL, (t_u32)0x1e376c08UL, (t_u32)0x2748774cUL, (t_u32)0x34b0bcb5UL,
        (t_u32)0x391c0cb3UL, (t_u32)0x4ed8aa4aUL, (t_u32)0x5b9cca4fUL, (t_u32)0x682e6ff3UL,
        (t_u32)0x748f82eeUL, (t_u32)0x78a5636fUL, (t_u32)0x84c87814UL, (t_u32)0x8cc70208UL,
        (t_u32)0x90befffaUL, (t_u32)0xa4506cebUL, (t_u32)0xbef9a3f7UL, (t_u32)0xc67178f2UL
    };
    t_u32 w[64];
    t_u32 a;
    t_u32 b;
    t_u32 c;
    t_u32 d;
    t_u32 e;
    t_u32 f;
    t_u32 g;
    t_u32 h;
    t_u32 i;

    sha256_expand_schedule(block, w);
    T_ASSERT(w[0] == sha256_load_be32(block, (t_u32)0U));
    a = state[0];
    b = state[1];
    c = state[2];
    d = state[3];
    e = state[4];
    f = state[5];
    g = state[6];
    h = state[7];

    for (i = (t_u32)0U; i < (t_u32)64U; ++i) {
        t_u32 s1 = sha256_big_sigma1(e);
        t_u32 ch = sha256_ch(e, f, g);
        t_u32 t1_a = t_wrap_add_u32(h, s1);
        t_u32 t1_b = t_wrap_add_u32(ch, k_sha256[i]);
        t_u32 t1_c = t_wrap_add_u32(t1_a, t1_b);
        t_u32 t1 = t_wrap_add_u32(t1_c, w[i]);
        t_u32 s0 = sha256_big_sigma0(a);
        t_u32 maj = sha256_maj(a, b, c);
        t_u32 t2 = t_wrap_add_u32(s0, maj);

        h = g;
        g = f;
        f = e;
        e = t_wrap_add_u32(d, t1);
        d = c;
        c = b;
        b = a;
        a = t_wrap_add_u32(t1, t2);
    }

    state[0] = t_wrap_add_u32(state[0], a);
    state[1] = t_wrap_add_u32(state[1], b);
    state[2] = t_wrap_add_u32(state[2], c);
    state[3] = t_wrap_add_u32(state[3], d);
    state[4] = t_wrap_add_u32(state[4], e);
    state[5] = t_wrap_add_u32(state[5], f);
    state[6] = t_wrap_add_u32(state[6], g);
    state[7] = t_wrap_add_u32(state[7], h);

    /* Wipe schedule in 64-byte chunks so each t_secure_zero fits cbmc_unwind=66. */
    t_secure_zero(&w[0], (size_t)T_SHA256_BLOCK_SIZE);
    t_secure_zero(&w[16], (size_t)T_SHA256_BLOCK_SIZE);
    t_secure_zero(&w[32], (size_t)T_SHA256_BLOCK_SIZE);
    t_secure_zero(&w[48], (size_t)T_SHA256_BLOCK_SIZE);
}

static t_bool sha256_checked_add_bytes(t_u32 bytes_lo, t_u32 bytes_hi, t_u32 len,
                                       t_u32 *out_lo, t_u32 *out_hi)
{
    t_u32 rem_lo = (t_u32)0xFFFFFFFFUL - bytes_lo;
    t_u32 new_lo;
    t_u32 carry;
    t_u32 new_hi;

    T_ASSERT(out_lo != NULL);
    T_ASSERT(out_hi != NULL);

    if (bytes_hi >= (t_u32)0x20000000UL) {
        return T_FALSE;
    }
    if (len > rem_lo) {
        carry = (t_u32)1U;
        new_lo = (len - rem_lo) - (t_u32)1U;
    } else {
        carry = (t_u32)0U;
        new_lo = bytes_lo + len;
    }
    new_hi = bytes_hi + carry;
    if (new_hi >= (t_u32)0x20000000UL) {
        return T_FALSE;
    }
    *out_lo = new_lo;
    *out_hi = new_hi;
    return T_TRUE;
}

t_i32 t_sha256_init(t_sha256_ctx_t *ctx)
{
    t_sha256_status_t st = T_SHA256_OK;
    t_u32 i;
    if (ctx == NULL) {
        return (t_i32)T_SHA256_ERR_ARG;
    }
    ctx->state[0] = (t_u32)0x6a09e667UL;
    ctx->state[1] = (t_u32)0xbb67ae85UL;
    ctx->state[2] = (t_u32)0x3c6ef372UL;
    ctx->state[3] = (t_u32)0xa54ff53aUL;
    ctx->state[4] = (t_u32)0x510e527fUL;
    ctx->state[5] = (t_u32)0x9b05688cUL;
    ctx->state[6] = (t_u32)0x1f83d9abUL;
    ctx->state[7] = (t_u32)0x5be0cd19UL;
    ctx->bytes_lo = (t_u32)0U;
    ctx->bytes_hi = (t_u32)0U;
    ctx->buf_len = (t_u32)0U;
    ctx->finalized = T_FALSE;
    for (i = (t_u32)0U; i < (t_u32)T_SHA256_BLOCK_SIZE; ++i) {
        ctx->buf[i] = (t_u8)0U;
    }
    T_ASSERT(ctx->buf_len == (t_u32)0U);
    return (t_i32)st;
}

t_i32 t_sha256_update(t_sha256_ctx_t *ctx, const t_u8 *data, t_u32 len)
{
    t_u32 new_lo;
    t_u32 new_hi;
    t_u32 off = (t_u32)0U;

    if ((ctx == NULL) || (ctx->finalized != T_FALSE)) {
        return (t_i32)T_SHA256_ERR_ARG;
    }
    if (len == (t_u32)0U) {
        return (t_i32)T_SHA256_OK;
    }
    if (data == NULL) {
        return (t_i32)T_SHA256_ERR_ARG;
    }
    if (ctx->buf_len >= (t_u32)T_SHA256_BLOCK_SIZE) {
        return (t_i32)T_SHA256_ERR_ARG;
    }
    if (sha256_checked_add_bytes(ctx->bytes_lo, ctx->bytes_hi, len,
                                 &new_lo, &new_hi) != T_TRUE) {
        return (t_i32)T_SHA256_ERR_OVERFLOW;
    }

    ctx->bytes_lo = new_lo;
    ctx->bytes_hi = new_hi;

    if (ctx->buf_len > (t_u32)0U) {
        t_u32 space = (t_u32)T_SHA256_BLOCK_SIZE - ctx->buf_len;
        t_u32 take = (len < space) ? len : space;
        t_u32 i;
        for (i = (t_u32)0U; i < take; ++i) {
            ctx->buf[ctx->buf_len + i] = data[i];
        }
        ctx->buf_len += take;
        off += take;
        if (ctx->buf_len == (t_u32)T_SHA256_BLOCK_SIZE) {
            sha256_compress(ctx->state, ctx->buf);
            ctx->buf_len = (t_u32)0U;
        }
    }

    while ((len - off) >= (t_u32)T_SHA256_BLOCK_SIZE) {
        t_u32 i;
        for (i = (t_u32)0U; i < (t_u32)T_SHA256_BLOCK_SIZE; ++i) {
            ctx->buf[i] = data[off + i];
        }
        sha256_compress(ctx->state, ctx->buf);
        off += (t_u32)T_SHA256_BLOCK_SIZE;
    }

    if (off < len) {
        t_u32 rem = len - off;
        t_u32 i;
        T_ASSERT(rem < (t_u32)T_SHA256_BLOCK_SIZE);
        for (i = (t_u32)0U; i < rem; ++i) {
            ctx->buf[i] = data[off + i];
        }
        ctx->buf_len = rem;
    }

    return (t_i32)T_SHA256_OK;
}

t_i32 t_sha256_final(t_sha256_ctx_t *ctx, t_u8 out_digest[T_SHA256_DIGEST_SIZE])
{
    t_u32 bit_lo;
    t_u32 bit_hi;
    t_u32 pos;
    t_u32 i;

    if ((ctx == NULL) || (out_digest == NULL) || (ctx->finalized != T_FALSE)) {
        return (t_i32)T_SHA256_ERR_ARG;
    }
    if (ctx->buf_len >= (t_u32)T_SHA256_BLOCK_SIZE) {
        return (t_i32)T_SHA256_ERR_ARG;
    }

    bit_lo = (t_u32)(ctx->bytes_lo << 3U);
    bit_hi = (t_u32)((ctx->bytes_hi << 3U) | (ctx->bytes_lo >> 29U));

    pos = ctx->buf_len;
    ctx->buf[pos] = (t_u8)0x80U;
    pos += (t_u32)1U;

    if (pos > (t_u32)56U) {
        for (i = pos; i < (t_u32)T_SHA256_BLOCK_SIZE; ++i) {
            ctx->buf[i] = (t_u8)0U;
        }
        sha256_compress(ctx->state, ctx->buf);
        pos = (t_u32)0U;
    }

    for (i = pos; i < (t_u32)56U; ++i) {
        ctx->buf[i] = (t_u8)0U;
    }

    sha256_store_be32(ctx->buf, (t_u32)56U, bit_hi);
    sha256_store_be32(ctx->buf, (t_u32)60U, bit_lo);
    sha256_compress(ctx->state, ctx->buf);

    for (i = (t_u32)0U; i < (t_u32)8U; ++i) {
        sha256_store_be32(out_digest, (t_u32)(i * (t_u32)4U), ctx->state[i]);
    }

    t_secure_zero(ctx->buf, (size_t)T_SHA256_BLOCK_SIZE);
    t_secure_zero(ctx->state, sizeof(ctx->state));
    ctx->bytes_lo = (t_u32)0U;
    ctx->bytes_hi = (t_u32)0U;
    ctx->buf_len = (t_u32)0U;
    ctx->finalized = T_TRUE;
    T_ASSERT(ctx->finalized == T_TRUE);

    return (t_i32)T_SHA256_OK;
}

t_i32 t_sha256_hash(const t_u8 *data, t_u32 len, t_u8 out_digest[T_SHA256_DIGEST_SIZE])
{
    t_sha256_ctx_t ctx;
    t_i32 rc;

    if ((out_digest == NULL) || ((len > (t_u32)0U) && (data == NULL))) {
        return (t_i32)T_SHA256_ERR_ARG;
    }
    rc = t_sha256_init(&ctx);
    if (rc != (t_i32)T_SHA256_OK) {
        return rc;
    }
    rc = t_sha256_update(&ctx, data, len);
    if (rc != (t_i32)T_SHA256_OK) {
        t_secure_zero(ctx.buf, (size_t)T_SHA256_BLOCK_SIZE);
        t_secure_zero(ctx.state, sizeof(ctx.state));
        return rc;
    }
    rc = t_sha256_final(&ctx, out_digest);
    T_ASSERT((rc != (t_i32)T_SHA256_OK) || (ctx.finalized == T_TRUE));
    return rc;
}

t_i32 t_sha256_to_hex(const t_u8 digest[T_SHA256_DIGEST_SIZE], char *out_hex, t_u32 out_cap)
{
    static const char hex_digits[17] = "0123456789abcdef";
    t_u32 i;

    if ((digest == NULL) || (out_hex == NULL) || (out_cap < (t_u32)T_SHA256_HEX_SIZE)) {
        return (t_i32)T_SHA256_ERR_ARG;
    }
    T_ASSERT(out_cap >= (t_u32)T_SHA256_HEX_SIZE);

    for (i = (t_u32)0U; i < (t_u32)T_SHA256_DIGEST_SIZE; ++i) {
        t_u32 byte_val = (t_u32)digest[i];
        t_u32 hi_nib = (byte_val >> 4U) & (t_u32)0x0FU;
        t_u32 lo_nib = byte_val & (t_u32)0x0FU;
        t_u32 out_pos = i * (t_u32)2U;
        out_hex[out_pos] = hex_digits[hi_nib];
        out_hex[out_pos + (t_u32)1U] = hex_digits[lo_nib];
    }
    out_hex[64] = '\0';
    return (t_i32)T_SHA256_OK;
}

t_bool t_sha256_equal(const t_u8 a[T_SHA256_DIGEST_SIZE], const t_u8 b[T_SHA256_DIGEST_SIZE])
{
    t_u32 diff = (t_u32)0U;
    t_u32 i;

    if ((a == NULL) || (b == NULL)) {
        return T_FALSE;
    }
    T_ASSERT((a != NULL) && (b != NULL));

    for (i = (t_u32)0U; i < (t_u32)T_SHA256_DIGEST_SIZE; ++i) {
        diff |= (t_u32)(a[i] ^ b[i]);
    }
    return (diff == (t_u32)0U) ? T_TRUE : T_FALSE;
}
