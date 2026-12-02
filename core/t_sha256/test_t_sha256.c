/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "t_sha256.h"

static t_u32 load_be32_test(const t_u8 *buf, t_u32 off)
{
    t_u32 b0 = (t_u32)buf[off];
    t_u32 b1 = (t_u32)buf[off + (t_u32)1U];
    t_u32 b2 = (t_u32)buf[off + (t_u32)2U];
    t_u32 b3 = (t_u32)buf[off + (t_u32)3U];
    return (t_u32)((b0 << 24U) | (b1 << 16U) | (b2 << 8U) | b3);
}

static t_bool cstr_eq_n(const char *a, const char *b, t_u32 n)
{
    t_u32 i;
    T_ASSERT(a != NULL);
    T_ASSERT(b != NULL);
    for (i = (t_u32)0U; i < n; ++i) {
        if (a[i] != b[i]) {
            return T_FALSE;
        }
    }
    return T_TRUE;
}

static void emit_digest_words(const char *tag0, const char *tag7,
                              const t_u8 digest[T_SHA256_DIGEST_SIZE])
{
    T_ASSERT(digest != NULL);
    t_emit_u32(tag0, load_be32_test(digest, (t_u32)0U));
    t_emit_u32(tag7, load_be32_test(digest, (t_u32)28U));
}

static void test_nist_vectors(void)
{
    t_u8 digest[T_SHA256_DIGEST_SIZE];
    char hex[T_SHA256_HEX_SIZE];
    t_i32 rc;

    /* Vector 1: empty string "" */
    rc = t_sha256_hash((const t_u8 *)"", (t_u32)0U, digest);
    T_ASSERT(rc == (t_i32)T_SHA256_OK);
    rc = t_sha256_to_hex(digest, hex, (t_u32)T_SHA256_HEX_SIZE);
    T_ASSERT(rc == (t_i32)T_SHA256_OK);
    T_ASSERT(hex[64] == '\0');
    T_ASSERT(cstr_eq_n(hex,
        "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
        (t_u32)65U) == T_TRUE);
    emit_digest_words("nist_empty_w0", "nist_empty_w7", digest);

    /* Vector 2: "abc" */
    rc = t_sha256_hash((const t_u8 *)"abc", (t_u32)3U, digest);
    T_ASSERT(rc == (t_i32)T_SHA256_OK);
    rc = t_sha256_to_hex(digest, hex, (t_u32)T_SHA256_HEX_SIZE);
    T_ASSERT(rc == (t_i32)T_SHA256_OK);
    T_ASSERT(cstr_eq_n(hex,
        "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
        (t_u32)65U) == T_TRUE);
    emit_digest_words("nist_abc_w0", "nist_abc_w7", digest);

    /* Vector 3: 56 bytes (448 bits) */
    {
        const char *msg56 =
            "abcdbcdecdefdefgefghfghighijhijk"
            "ijkljklmklmnlmnomnopnopq";
        rc = t_sha256_hash((const t_u8 *)msg56, (t_u32)56U, digest);
        T_ASSERT(rc == (t_i32)T_SHA256_OK);
        rc = t_sha256_to_hex(digest, hex, (t_u32)T_SHA256_HEX_SIZE);
        T_ASSERT(rc == (t_i32)T_SHA256_OK);
        T_ASSERT(cstr_eq_n(hex,
            "248d6a61d20638b8e5c026930c3e6039"
            "a33ce45964ff2167f6ecedd419db06c1",
            (t_u32)65U) == T_TRUE);
        emit_digest_words("nist_56_w0", "nist_56_w7", digest);
    }

    /* Vector 4: 112 bytes (896 bits) */
    {
        const char *msg112 =
            "abcdefghbcdefghicdefghijdefghijk"
            "efghijklfghijklmghijklmnhijklmno"
            "ijklmnopjklmnopqklmnopqrlmnopqrs"
            "mnopqrstnopqrstu";
        rc = t_sha256_hash((const t_u8 *)msg112, (t_u32)112U, digest);
        T_ASSERT(rc == (t_i32)T_SHA256_OK);
        rc = t_sha256_to_hex(digest, hex, (t_u32)T_SHA256_HEX_SIZE);
        T_ASSERT(rc == (t_i32)T_SHA256_OK);
        T_ASSERT(cstr_eq_n(hex,
            "cf5b16a778af8380036ce59e7b049237"
            "0b249b11e8f07a51afac45037afee9d1",
            (t_u32)65U) == T_TRUE);
        emit_digest_words("nist_112_w0", "nist_112_w7", digest);
    }
}

static void check_chunked_equiv(const t_u8 *buf, t_u32 total_len, t_u32 chunk_sz)
{
    t_sha256_ctx_t ctx;
    t_u8 oneshot[T_SHA256_DIGEST_SIZE];
    t_u8 streamed[T_SHA256_DIGEST_SIZE];
    t_u32 off = (t_u32)0U;
    t_i32 rc;

    T_ASSERT(chunk_sz > (t_u32)0U);
    rc = t_sha256_hash(buf, total_len, oneshot);
    T_ASSERT(rc == (t_i32)T_SHA256_OK);

    rc = t_sha256_init(&ctx);
    T_ASSERT(rc == (t_i32)T_SHA256_OK);
    rc = t_sha256_update(&ctx, NULL, (t_u32)0U);
    T_ASSERT(rc == (t_i32)T_SHA256_OK);

    while (off < total_len) {
        t_u32 rem = total_len - off;
        t_u32 take = (rem < chunk_sz) ? rem : chunk_sz;
        rc = t_sha256_update(&ctx, &buf[off], take);
        T_ASSERT(rc == (t_i32)T_SHA256_OK);
        off += take;
    }

    rc = t_sha256_final(&ctx, streamed);
    T_ASSERT(rc == (t_i32)T_SHA256_OK);
    T_ASSERT(t_sha256_equal(oneshot, streamed) == T_TRUE);
}

static void test_boundaries_and_streaming(void)
{
    static const t_u32 lengths[13] = {
        0U, 1U, 54U, 55U, 56U, 57U, 63U, 64U, 65U, 119U, 120U, 128U, 129U
    };
    t_u8 pattern[160];
    t_u32 i;

    for (i = (t_u32)0U; i < (t_u32)160U; ++i) {
        t_u32 val = ((i * (t_u32)37U) + (t_u32)11U) & (t_u32)0xFFU;
        pattern[i] = (t_u8)val;
    }

    for (i = (t_u32)0U; i < (t_u32)13U; ++i) {
        t_u32 len = lengths[i];
        t_u8 digest[T_SHA256_DIGEST_SIZE];
        t_i32 rc;

        check_chunked_equiv(pattern, len, (t_u32)1U);
        check_chunked_equiv(pattern, len, (t_u32)7U);
        check_chunked_equiv(pattern, len, (t_u32)13U);

        rc = t_sha256_hash(pattern, len, digest);
        T_ASSERT(rc == (t_i32)T_SHA256_OK);
        if ((len == (t_u32)55U) || (len == (t_u32)56U) || (len == (t_u32)129U)) {
            t_emit_u32("bnd_w0", load_be32_test(digest, (t_u32)0U));
        }
    }
}

static void test_errors_zeroize_and_helpers(void)
{
    t_sha256_ctx_t ctx;
    t_u8 d1[T_SHA256_DIGEST_SIZE];
    t_u8 d2[T_SHA256_DIGEST_SIZE];
    char hex[T_SHA256_HEX_SIZE];
    t_u32 i;
    t_i32 rc;

    /* Invalid NULL / capacity arguments */
    T_ASSERT(t_sha256_init(NULL) == (t_i32)T_SHA256_ERR_ARG);
    T_ASSERT(t_sha256_update(NULL, (const t_u8 *)"a", (t_u32)1U) ==
             (t_i32)T_SHA256_ERR_ARG);
    T_ASSERT(t_sha256_final(NULL, d1) == (t_i32)T_SHA256_ERR_ARG);
    T_ASSERT(t_sha256_hash(NULL, (t_u32)1U, d1) == (t_i32)T_SHA256_ERR_ARG);
    T_ASSERT(t_sha256_hash((const t_u8 *)"a", (t_u32)1U, NULL) ==
             (t_i32)T_SHA256_ERR_ARG);
    T_ASSERT(t_sha256_to_hex(NULL, hex, (t_u32)T_SHA256_HEX_SIZE) ==
             (t_i32)T_SHA256_ERR_ARG);
    T_ASSERT(t_sha256_to_hex(d1, NULL, (t_u32)T_SHA256_HEX_SIZE) ==
             (t_i32)T_SHA256_ERR_ARG);
    T_ASSERT(t_sha256_to_hex(d1, hex, (t_u32)0U) == (t_i32)T_SHA256_ERR_ARG);
    T_ASSERT(t_sha256_to_hex(d1, hex, (t_u32)64U) == (t_i32)T_SHA256_ERR_ARG);
    T_ASSERT(t_sha256_equal(NULL, d2) == T_FALSE);
    T_ASSERT(t_sha256_equal(d1, NULL) == T_FALSE);

    /* Finalize, check zeroization, reject post-final calls, and reuse via init */
    rc = t_sha256_init(&ctx);
    T_ASSERT(rc == (t_i32)T_SHA256_OK);
    T_ASSERT(t_sha256_update(&ctx, NULL, (t_u32)1U) == (t_i32)T_SHA256_ERR_ARG);
    T_ASSERT(t_sha256_final(&ctx, NULL) == (t_i32)T_SHA256_ERR_ARG);
    rc = t_sha256_update(&ctx, (const t_u8 *)"abc", (t_u32)3U);
    T_ASSERT(rc == (t_i32)T_SHA256_OK);
    rc = t_sha256_final(&ctx, d1);
    T_ASSERT(rc == (t_i32)T_SHA256_OK);
    T_ASSERT(ctx.finalized == T_TRUE);
    for (i = (t_u32)0U; i < (t_u32)T_SHA256_BLOCK_SIZE; ++i) {
        T_ASSERT(ctx.buf[i] == (t_u8)0U);
    }
    for (i = (t_u32)0U; i < (t_u32)8U; ++i) {
        T_ASSERT(ctx.state[i] == (t_u32)0U);
    }
    T_ASSERT(t_sha256_update(&ctx, (const t_u8 *)"x", (t_u32)1U) ==
             (t_i32)T_SHA256_ERR_ARG);
    T_ASSERT(t_sha256_final(&ctx, d2) == (t_i32)T_SHA256_ERR_ARG);

    /* Re-init reuse */
    rc = t_sha256_init(&ctx);
    T_ASSERT(rc == (t_i32)T_SHA256_OK);
    rc = t_sha256_update(&ctx, (const t_u8 *)"abc", (t_u32)3U);
    T_ASSERT(rc == (t_i32)T_SHA256_OK);
    rc = t_sha256_final(&ctx, d2);
    T_ASSERT(rc == (t_i32)T_SHA256_OK);
    T_ASSERT(t_sha256_equal(d1, d2) == T_TRUE);

    /* Constant-time inequality on single-bit flips at byte 0, 15, 31 */
    d2[0] = (t_u8)(d2[0] ^ (t_u8)0x01U);
    T_ASSERT(t_sha256_equal(d1, d2) == T_FALSE);
    d2[0] = d1[0];
    d2[15] = (t_u8)(d2[15] ^ (t_u8)0x80U);
    T_ASSERT(t_sha256_equal(d1, d2) == T_FALSE);
    d2[15] = d1[15];
    d2[31] = (t_u8)(d2[31] ^ (t_u8)0x04U);
    T_ASSERT(t_sha256_equal(d1, d2) == T_FALSE);

    /* Simulated 2^61 byte overflow guard */
    rc = t_sha256_init(&ctx);
    T_ASSERT(rc == (t_i32)T_SHA256_OK);
    ctx.bytes_hi = (t_u32)0x1FFFFFFFUL;
    ctx.bytes_lo = (t_u32)0xFFFFFFF0UL;
    {
        t_u8 pad[16];
        for (i = (t_u32)0U; i < (t_u32)16U; ++i) {
            pad[i] = (t_u8)0x41U;
        }
        rc = t_sha256_update(&ctx, pad, (t_u32)16U);
        T_ASSERT(rc == (t_i32)T_SHA256_ERR_OVERFLOW);
        T_ASSERT(ctx.bytes_hi == (t_u32)0x1FFFFFFFUL);
        T_ASSERT(ctx.bytes_lo == (t_u32)0xFFFFFFF0UL);
        rc = t_sha256_update(&ctx, pad, (t_u32)15U);
        T_ASSERT(rc == (t_i32)T_SHA256_OK);
        T_ASSERT(ctx.bytes_hi == (t_u32)0x1FFFFFFFUL);
        T_ASSERT(ctx.bytes_lo == (t_u32)0xFFFFFFFFUL);
    }
}

int main(void)
{
    test_nist_vectors();
    test_boundaries_and_streaming();
    test_errors_zeroize_and_helpers();
    return 0;
}
