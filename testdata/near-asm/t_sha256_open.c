/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_sha256.h"

/* Rounds per block (FIPS 180-4 section 6.2.2). */
enum {
    SHA_ROUND_COUNT = 64
};
/* Rounds per half of the schedule window. */
enum {
    SHA_ROUND_GROUP = 8
};
/* Bytes per 32-bit word. */
enum {
    SHA_WORD_BYTES = 4
};
/* Low bits of the byte total that give the buffered byte count. */
enum {
    SHA_BLOCK_MASK = 63
};
/* Offset of the 64-bit message length field inside the final block. */
enum {
    SHA_LEN_FIELD_AT = 56
};
/* Window words that hold the high and low halves of the bit length. */
enum {
    SHA_LEN_WORD_HI = 14,
    SHA_LEN_WORD_LO = 15
};
/* Mask of a byte's position inside its 32-bit word. */
enum {
    SHA_BYTE_IN_WORD = 3
};
/* Hex characters of a digest, before the terminating zero byte. */
enum {
    SHA_HEX_CHARS = 64
};
/* Largest 32-bit word. */
                                              
/* Largest high word of the byte total: 2^61 - 1 bytes is hi 0x1FFFFFFF, lo all ones. */
                                                  
/* Bits of the low byte total that survive the multiply by 8. */
/* Phase record: initialised and accepting input. */
                                                  
/* Phase record: finalised; only init is accepted. */
                                                

/* Round constants K0..K63 (FIPS 180-4 section 4.2.2). */
static const t_u32 sha_round_k[SHA_ROUND_COUNT] = {
    (t_u32)0x428A2F98UL, (t_u32)0x71374491UL, (t_u32)0xB5C0FBCFUL, (t_u32)0xE9B5DBA5UL,
    (t_u32)0x3956C25BUL, (t_u32)0x59F111F1UL, (t_u32)0x923F82A4UL, (t_u32)0xAB1C5ED5UL,
    (t_u32)0xD807AA98UL, (t_u32)0x12835B01UL, (t_u32)0x243185BEUL, (t_u32)0x550C7DC3UL,
    (t_u32)0x72BE5D74UL, (t_u32)0x80DEB1FEUL, (t_u32)0x9BDC06A7UL, (t_u32)0xC19BF174UL,
    (t_u32)0xE49B69C1UL, (t_u32)0xEFBE4786UL, (t_u32)0x0FC19DC6UL, (t_u32)0x240CA1CCUL,
    (t_u32)0x2DE92C6FUL, (t_u32)0x4A7484AAUL, (t_u32)0x5CB0A9DCUL, (t_u32)0x76F988DAUL,
    (t_u32)0x983E5152UL, (t_u32)0xA831C66DUL, (t_u32)0xB00327C8UL, (t_u32)0xBF597FC7UL,
    (t_u32)0xC6E00BF3UL, (t_u32)0xD5A79147UL, (t_u32)0x06CA6351UL, (t_u32)0x14292967UL,
    (t_u32)0x27B70A85UL, (t_u32)0x2E1B2138UL, (t_u32)0x4D2C6DFCUL, (t_u32)0x53380D13UL,
    (t_u32)0x650A7354UL, (t_u32)0x766A0ABBUL, (t_u32)0x81C2C92EUL, (t_u32)0x92722C85UL,
    (t_u32)0xA2BFE8A1UL, (t_u32)0xA81A664BUL, (t_u32)0xC24B8B70UL, (t_u32)0xC76C51A3UL,
    (t_u32)0xD192E819UL, (t_u32)0xD6990624UL, (t_u32)0xF40E3585UL, (t_u32)0x106AA070UL,
    (t_u32)0x19A4C116UL, (t_u32)0x1E376C08UL, (t_u32)0x2748774CUL, (t_u32)0x34B0BCB5UL,
    (t_u32)0x391C0CB3UL, (t_u32)0x4ED8AA4AUL, (t_u32)0x5B9CCA4FUL, (t_u32)0x682E6FF3UL,
    (t_u32)0x748F82EEUL, (t_u32)0x78A5636FUL, (t_u32)0x84C87814UL, (t_u32)0x8CC70208UL,
    (t_u32)0x90BEFFFAUL, (t_u32)0xA4506CEBUL, (t_u32)0xBEF9A3F7UL, (t_u32)0xC67178F2UL
};

/* Working variables a..h of FIPS 180-4 6.2.2. */
typedef struct sha_vars_s {
    t_u32 a;
    t_u32 b;
    t_u32 c;
    t_u32 d;
    t_u32 e;
    t_u32 f;
    t_u32 g;
    t_u32 h;
} sha_vars_t;

/* (a + b) mod 2^32, written so that no unsigned operation wraps. */
static t_u32 sha_add(t_u32 a, t_u32 b)
{
    t_u32 sum = a;

    if (b > (((t_u32)0xFFFFFFFFU) - a)) {
        sum -= (((t_u32)0xFFFFFFFFU) - b) + (t_u32)1U;
    } else {
        sum += b;
    }
    return sum;
}

/* Rotate x right by n bits, 0 < n < 32, masking the bits that move to the top. */
static t_u32 sha_rotr(t_u32 x, t_u32 n)
{
    t_u32 low = x & (((t_u32)1U << n) - (t_u32)1U);

    return (low << ((t_u32)32U - n)) | (x >> n);
}

/* Upper-case sigma 0 (FIPS 180-4 4.1.2, equation 4.4). */
static t_u32 sha_big0(t_u32 x)
{
    return sha_rotr(x, 2U) ^ sha_rotr(x, 13U) ^ sha_rotr(x, 22U);
}

/* Upper-case sigma 1 (equation 4.5). */
static t_u32 sha_big1(t_u32 x)
{
    return sha_rotr(x, 6U) ^ sha_rotr(x, 11U) ^ sha_rotr(x, 25U);
}

/* Lower-case sigma 0 (equation 4.6). */
static t_u32 sha_small0(t_u32 x)
{
    return sha_rotr(x, 7U) ^ sha_rotr(x, 18U) ^ (x >> 3U);
}

/* Lower-case sigma 1 (equation 4.7). */
static t_u32 sha_small1(t_u32 x)
{
    return sha_rotr(x, 17U) ^ sha_rotr(x, 19U) ^ (x >> 10U);
}

/* Ch: bits of f where e is set, bits of g elsewhere (equation 4.2). */
static t_u32 sha_choose(t_u32 e, t_u32 f, t_u32 g)
{
    return g ^ (e & (f ^ g));
}

/* Maj: per-bit majority of a, b and c (equation 4.3). */
static t_u32 sha_major(t_u32 a, t_u32 b, t_u32 c)
{
    return (a & b) | (c & (a | b));
}

/* Big-endian 32-bit word from four bytes (FIPS 180-4 section 5.2.1). */
static t_u32 sha_load_be(const t_u8 *p)
{
    t_u32 hi = ((t_u32)p[0] << 24U) | ((t_u32)p[1] << 16U);

    return hi | ((t_u32)p[2] << 8U) | (t_u32)p[3];
}

/* Four bytes of x, most significant first. */
static void sha_store_be(t_u8 *p, t_u32 x)
{
    p[0] = (t_u8)(x >> 24U);
    p[1] = (t_u8)((x >> 16U) & 0xFFU);
    p[2] = (t_u8)((x >> 8U) & 0xFFU);
    p[3] = (t_u8)(x & 0xFFU);
}

/* OR n bytes into the packed big-endian words at byte position pos (pos + n <= 64). */
static void sha_put_bytes(t_u32 *words, t_u32 pos, const t_u8 *src, t_u32 n)
{
    t_u32 i;

    for (i = 0U; i < n; ++i) {
        t_u32 at = pos + i;
        t_u32 shift = ((SHA_WORD_BYTES - 1U) - (at & SHA_BYTE_IN_WORD)) * 8U;
        words[at >> 2U] |= (t_u32)src[i] << shift;
    }
}

/* Plain clear of a 16-word window that is wiped securely later in the same call. */
static void sha_clear_words(t_u32 *words)
{
    t_u32 i;

    for (i = 0U; i < T_SHA256_SCHED_WORDS; ++i) {
        words[i] = 0U;
    }
}

/* Load one 64-byte block into the schedule window (FIPS 180-4 section 5.2.1). */
static void sha_load_block(t_u32 *w, const t_u8 *blk)
{
    t_u32 i;
    t_u32 off = 0U;

    for (i = 0U; i < T_SHA256_SCHED_WORDS; ++i) {
        w[i] = sha_load_be(&blk[off]);
        off += SHA_WORD_BYTES;
    }
}

/* Next schedule words into window slots 0..7 (FIPS 180-4 6.2.2 step 1). */
static void sha_sched_lo(t_u32 *w)
{
    w[0U] = sha_add(sha_add(sha_small1(w[14U]), w[9U]), sha_add(sha_small0(w[1U]), w[0U]));
    w[1U] = sha_add(sha_add(sha_small1(w[15U]), w[10U]), sha_add(sha_small0(w[2U]), w[1U]));
    w[2U] = sha_add(sha_add(sha_small1(w[0U]), w[11U]), sha_add(sha_small0(w[3U]), w[2U]));
    w[3U] = sha_add(sha_add(sha_small1(w[1U]), w[12U]), sha_add(sha_small0(w[4U]), w[3U]));
    w[4U] = sha_add(sha_add(sha_small1(w[2U]), w[13U]), sha_add(sha_small0(w[5U]), w[4U]));
    w[5U] = sha_add(sha_add(sha_small1(w[3U]), w[14U]), sha_add(sha_small0(w[6U]), w[5U]));
    w[6U] = sha_add(sha_add(sha_small1(w[4U]), w[15U]), sha_add(sha_small0(w[7U]), w[6U]));
    w[7U] = sha_add(sha_add(sha_small1(w[5U]), w[0U]), sha_add(sha_small0(w[8U]), w[7U]));
}

/* Next schedule words into window slots 8..15 (FIPS 180-4 6.2.2 step 1). */
static void sha_sched_hi(t_u32 *w)
{
    w[8U] = sha_add(sha_add(sha_small1(w[6U]), w[1U]), sha_add(sha_small0(w[9U]), w[8U]));
    w[9U] = sha_add(sha_add(sha_small1(w[7U]), w[2U]), sha_add(sha_small0(w[10U]), w[9U]));
    w[10U] = sha_add(sha_add(sha_small1(w[8U]), w[3U]), sha_add(sha_small0(w[11U]), w[10U]));
    w[11U] = sha_add(sha_add(sha_small1(w[9U]), w[4U]), sha_add(sha_small0(w[12U]), w[11U]));
    w[12U] = sha_add(sha_add(sha_small1(w[10U]), w[5U]), sha_add(sha_small0(w[13U]), w[12U]));
    w[13U] = sha_add(sha_add(sha_small1(w[11U]), w[6U]), sha_add(sha_small0(w[14U]), w[13U]));
    w[14U] = sha_add(sha_add(sha_small1(w[12U]), w[7U]), sha_add(sha_small0(w[15U]), w[14U]));
    w[15U] = sha_add(sha_add(sha_small1(w[13U]), w[8U]), sha_add(sha_small0(w[0U]), w[15U]));
}

/*
 * The eight rounds below write each round's new e into the variable that held
 * d and its new a into the one that held h, so after eight rounds every role is
 * back in its own variable. Each half of the 16-word window has its own copy so
 * every window index is a constant.
 */
/* Rounds t .. t+7 on window words 0..7 (FIPS 180-4 6.2.2 step 3). */
static void sha_oct_lo(sha_vars_t *v, const t_u32 *w, t_u32 t)
{
    t_u32 t1;

    if (!((t % SHA_ROUND_GROUP) == 0U)) { t_assert_fail(0x66b9cdcbUL); }
    t1 = sha_add(sha_add(v->h, sha_big1(v->e)), sha_add(sha_round_k[t], w[0U]));
    t1 = sha_add(t1, sha_choose(v->e, v->f, v->g));
    v->d = sha_add(v->d, t1);
    v->h = sha_add(t1, sha_add(sha_big0(v->a), sha_major(v->a, v->b, v->c)));
    t1 = sha_add(sha_add(v->g, sha_big1(v->d)), sha_add(sha_round_k[t + 1U], w[1U]));
    t1 = sha_add(t1, sha_choose(v->d, v->e, v->f));
    v->c = sha_add(v->c, t1);
    v->g = sha_add(t1, sha_add(sha_big0(v->h), sha_major(v->h, v->a, v->b)));
    t1 = sha_add(sha_add(v->f, sha_big1(v->c)), sha_add(sha_round_k[t + 2U], w[2U]));
    t1 = sha_add(t1, sha_choose(v->c, v->d, v->e));
    v->b = sha_add(v->b, t1);
    v->f = sha_add(t1, sha_add(sha_big0(v->g), sha_major(v->g, v->h, v->a)));
    t1 = sha_add(sha_add(v->e, sha_big1(v->b)), sha_add(sha_round_k[t + 3U], w[3U]));
    t1 = sha_add(t1, sha_choose(v->b, v->c, v->d));
    v->a = sha_add(v->a, t1);
    v->e = sha_add(t1, sha_add(sha_big0(v->f), sha_major(v->f, v->g, v->h)));
    t1 = sha_add(sha_add(v->d, sha_big1(v->a)), sha_add(sha_round_k[t + 4U], w[4U]));
    t1 = sha_add(t1, sha_choose(v->a, v->b, v->c));
    v->h = sha_add(v->h, t1);
    v->d = sha_add(t1, sha_add(sha_big0(v->e), sha_major(v->e, v->f, v->g)));
    t1 = sha_add(sha_add(v->c, sha_big1(v->h)), sha_add(sha_round_k[t + 5U], w[5U]));
    t1 = sha_add(t1, sha_choose(v->h, v->a, v->b));
    v->g = sha_add(v->g, t1);
    v->c = sha_add(t1, sha_add(sha_big0(v->d), sha_major(v->d, v->e, v->f)));
    t1 = sha_add(sha_add(v->b, sha_big1(v->g)), sha_add(sha_round_k[t + 6U], w[6U]));
    t1 = sha_add(t1, sha_choose(v->g, v->h, v->a));
    v->f = sha_add(v->f, t1);
    v->b = sha_add(t1, sha_add(sha_big0(v->c), sha_major(v->c, v->d, v->e)));
    t1 = sha_add(sha_add(v->a, sha_big1(v->f)), sha_add(sha_round_k[t + 7U], w[7U]));
    t1 = sha_add(t1, sha_choose(v->f, v->g, v->h));
    v->e = sha_add(v->e, t1);
    v->a = sha_add(t1, sha_add(sha_big0(v->b), sha_major(v->b, v->c, v->d)));
}

/* Rounds t .. t+7 on window words 8..15 (FIPS 180-4 6.2.2 step 3). */
static void sha_oct_hi(sha_vars_t *v, const t_u32 *w, t_u32 t)
{
    t_u32 t1;

    if (!((t % SHA_ROUND_GROUP) == 0U)) { t_assert_fail(0x59227a0bUL); }
    t1 = sha_add(sha_add(v->h, sha_big1(v->e)), sha_add(sha_round_k[t], w[8U]));
    t1 = sha_add(t1, sha_choose(v->e, v->f, v->g));
    v->d = sha_add(v->d, t1);
    v->h = sha_add(t1, sha_add(sha_big0(v->a), sha_major(v->a, v->b, v->c)));
    t1 = sha_add(sha_add(v->g, sha_big1(v->d)), sha_add(sha_round_k[t + 1U], w[9U]));
    t1 = sha_add(t1, sha_choose(v->d, v->e, v->f));
    v->c = sha_add(v->c, t1);
    v->g = sha_add(t1, sha_add(sha_big0(v->h), sha_major(v->h, v->a, v->b)));
    t1 = sha_add(sha_add(v->f, sha_big1(v->c)), sha_add(sha_round_k[t + 2U], w[10U]));
    t1 = sha_add(t1, sha_choose(v->c, v->d, v->e));
    v->b = sha_add(v->b, t1);
    v->f = sha_add(t1, sha_add(sha_big0(v->g), sha_major(v->g, v->h, v->a)));
    t1 = sha_add(sha_add(v->e, sha_big1(v->b)), sha_add(sha_round_k[t + 3U], w[11U]));
    t1 = sha_add(t1, sha_choose(v->b, v->c, v->d));
    v->a = sha_add(v->a, t1);
    v->e = sha_add(t1, sha_add(sha_big0(v->f), sha_major(v->f, v->g, v->h)));
    t1 = sha_add(sha_add(v->d, sha_big1(v->a)), sha_add(sha_round_k[t + 4U], w[12U]));
    t1 = sha_add(t1, sha_choose(v->a, v->b, v->c));
    v->h = sha_add(v->h, t1);
    v->d = sha_add(t1, sha_add(sha_big0(v->e), sha_major(v->e, v->f, v->g)));
    t1 = sha_add(sha_add(v->c, sha_big1(v->h)), sha_add(sha_round_k[t + 5U], w[13U]));
    t1 = sha_add(t1, sha_choose(v->h, v->a, v->b));
    v->g = sha_add(v->g, t1);
    v->c = sha_add(t1, sha_add(sha_big0(v->d), sha_major(v->d, v->e, v->f)));
    t1 = sha_add(sha_add(v->b, sha_big1(v->g)), sha_add(sha_round_k[t + 6U], w[14U]));
    t1 = sha_add(t1, sha_choose(v->g, v->h, v->a));
    v->f = sha_add(v->f, t1);
    v->b = sha_add(t1, sha_add(sha_big0(v->c), sha_major(v->c, v->d, v->e)));
    t1 = sha_add(sha_add(v->a, sha_big1(v->f)), sha_add(sha_round_k[t + 7U], w[15U]));
    t1 = sha_add(t1, sha_choose(v->f, v->g, v->h));
    v->e = sha_add(v->e, t1);
    v->a = sha_add(t1, sha_add(sha_big0(v->b), sha_major(v->b, v->c, v->d)));
}

/* The block already loaded in window w into chain (FIPS 180-4 6.2.2); w is consumed. */
static void sha_rounds(t_u32 *chain, t_u32 *w)
{
    sha_vars_t v;
    t_u32 t;

    v.a = chain[0];
    v.b = chain[1];
    v.c = chain[2];
    v.d = chain[3];
    v.e = chain[4];
    v.f = chain[5];
    v.g = chain[6];
    v.h = chain[7];
    sha_oct_lo(&v, w, 0U);
    sha_oct_hi(&v, w, SHA_ROUND_GROUP);
    for (t = T_SHA256_SCHED_WORDS; t < SHA_ROUND_COUNT; t += T_SHA256_SCHED_WORDS) {
        sha_sched_lo(w);
        sha_oct_lo(&v, w, t);
        sha_sched_hi(w);
        sha_oct_hi(&v, w, t + SHA_ROUND_GROUP);
    }
    if (!(t == SHA_ROUND_COUNT)) { t_assert_fail(0x8b61826fUL); }
    chain[0] = sha_add(chain[0], v.a);
    chain[1] = sha_add(chain[1], v.b);
    chain[2] = sha_add(chain[2], v.c);
    chain[3] = sha_add(chain[3], v.d);
    chain[4] = sha_add(chain[4], v.e);
    chain[5] = sha_add(chain[5], v.f);
    chain[6] = sha_add(chain[6], v.g);
    chain[7] = sha_add(chain[7], v.h);
}

/* Clear a schedule window with the word-wise Tartarus secure-zero primitive. */
static void sha_wipe_words(t_u32 *w)
{
    t_secure_zero_u32(w, (t_u32)T_SHA256_SCHED_WORDS);
}

/* Context check shared by update and final (ctx is not NULL). */
static t_sha256_status_t sha_check_ctx(const t_sha256_ctx_t *ctx)
{
    if (ctx->phase == ((t_u32)0xD00EF1A7U)) {
        return T_SHA256_ERR_FINALIZED;
    }
    if ((ctx->phase != ((t_u32)0x5A3CC3A5U)) || (ctx->total_hi > ((t_u32)0x1FFFFFFFU))) {
        return T_SHA256_ERR_ARG;
    }
    return T_SHA256_OK;
}

/* 1 when adding len to the low byte total carries into the high word. */
static t_u32 sha_carry(const t_sha256_ctx_t *ctx, t_u32 len)
{
    return (len > (((t_u32)0xFFFFFFFFU) - ctx->total_lo)) ? (t_u32)1U : (t_u32)0U;
}

/* Compress every whole block of input straight from the caller's buffer; bytes used. */
static t_u32 sha_blocks(t_u32 *chain, const t_u8 *input, t_u32 len, t_u32 *w)
{
    t_u32 nblocks = len / T_SHA256_BLOCK_SIZE;
    t_u32 off = 0U;
    t_u32 b;

    for (b = 0U; b < nblocks; ++b) {
        sha_load_block(w, &input[off]);
        sha_rounds(chain, w);
        off += T_SHA256_BLOCK_SIZE;
    }
    if (!((len - off) < T_SHA256_BLOCK_SIZE)) { t_assert_fail(0x8a876620UL); }
    return off;
}

/*
 * Append len > 0 checked bytes. A completed partial block is compressed in
 * place in ctx->pending, whole blocks straight from input through window w,
 * then pending is wiped (if it was compressed) before the tail is buffered.
 * Returns T_TRUE when w was used, so the caller wipes it. Precondition: the
 * caller has already refused overflow, so the totals may be advanced first.
 */
static t_bool sha_absorb(t_sha256_ctx_t *ctx, const t_u8 *input, t_u32 len, t_u32 *w)
{
    t_u32 fill = ctx->total_lo & SHA_BLOCK_MASK;
    t_u32 used = 0U;
    t_bool head = T_FALSE;
    t_u32 off;

    ctx->total_hi += sha_carry(ctx, len);
    ctx->total_lo = sha_add(ctx->total_lo, len);
    if (fill != 0U) {
        used = T_SHA256_BLOCK_SIZE - fill;
        if (used > len) {
            used = len;
        }
        sha_put_bytes(ctx->pending, fill, input, used);
        if ((fill + used) == T_SHA256_BLOCK_SIZE) {
            sha_rounds(ctx->chain, ctx->pending);
            head = T_TRUE;
        }
    }
    off = used + sha_blocks(ctx->chain, &input[used], len - used, w);
    if (head == T_TRUE) {
        sha_wipe_words(ctx->pending);
    }
    if (!(off <= len)) { t_assert_fail(0xebc23768UL); }
    sha_put_bytes(ctx->pending, 0U, &input[off], len - off);
    return (off > used) ? T_TRUE : T_FALSE;
}

/* Pad (FIPS 180-4 5.1.1) in place in ctx->pending, run the last block(s), write
 * the digest, then wipe the whole context (pending is the window used). */
static void sha_finish(t_sha256_ctx_t *ctx, t_u8 *digest_out)
{
                                                      
    /* The single 1 bit that starts the padding (FIPS 180-4 section 5.1.1). */
    static const t_u8 sha_pad_marker[1] = { 0x80U };
    t_u32 fill = ctx->total_lo & SHA_BLOCK_MASK;
    t_u32 off = 0U;
    t_u32 i;

    sha_put_bytes(ctx->pending, fill, sha_pad_marker, 1U);
    if (fill >= SHA_LEN_FIELD_AT) {
        sha_rounds(ctx->chain, ctx->pending);
        sha_clear_words(ctx->pending);
    }
    ctx->pending[SHA_LEN_WORD_HI] = (ctx->total_hi << 3U) | (ctx->total_lo >> 29U);
    ctx->pending[SHA_LEN_WORD_LO] = (ctx->total_lo & ((t_u32)0x1FFFFFFFU)) << 3U;
    sha_rounds(ctx->chain, ctx->pending);
    for (i = 0U; i < T_SHA256_CHAIN_WORDS; ++i) {
        sha_store_be(&digest_out[off], ctx->chain[i]);
        off += SHA_WORD_BYTES;
    }
    if (!(i == T_SHA256_CHAIN_WORDS)) { t_assert_fail(0x1841fe1bUL); }
    /* Member by member, so no wipe loop exceeds the window's 64 bytes. */
    t_secure_zero_u32(ctx->chain, (t_u32)T_SHA256_CHAIN_WORDS);
    sha_wipe_words(ctx->pending);
    t_secure_zero_u32(&ctx->total_lo, 1U);
    t_secure_zero_u32(&ctx->total_hi, 1U);
    ctx->phase = ((t_u32)0xD00EF1A7U);
}

t_sha256_status_t t_sha256_init(t_sha256_ctx_t *ctx)
{
    /* Initial hash value H(0) (FIPS 180-4 section 5.3.3). */
    static const t_u32 sha_iv[T_SHA256_CHAIN_WORDS] = {
        (t_u32)0x6A09E667UL, (t_u32)0xBB67AE85UL, (t_u32)0x3C6EF372UL, (t_u32)0xA54FF53AUL,
        (t_u32)0x510E527FUL, (t_u32)0x9B05688CUL, (t_u32)0x1F83D9ABUL, (t_u32)0x5BE0CD19UL
    };
    t_u32 i;

    if (ctx == NULL) {
        return T_SHA256_ERR_ARG;
    }
    for (i = 0U; i < T_SHA256_CHAIN_WORDS; ++i) {
        ctx->chain[i] = sha_iv[i];
    }
    if (!(i == T_SHA256_CHAIN_WORDS)) { t_assert_fail(0xd718278eUL); }
    sha_clear_words(ctx->pending);
    ctx->total_lo = 0U;
    ctx->total_hi = 0U;
    ctx->phase = ((t_u32)0x5A3CC3A5U);
    return T_SHA256_OK;
}

t_sha256_status_t t_sha256_update_sched(t_sha256_ctx_t *ctx, const t_u8 *data, t_u32 len,
                                        t_u32 *sched_words)
{
    t_sha256_status_t st;

    if ((ctx == NULL) || (sched_words == NULL) || ((data == NULL) && (len != 0U))) {
        return T_SHA256_ERR_ARG;
    }
    st = sha_check_ctx(ctx);
    if ((st == T_SHA256_OK) && ((ctx->total_hi + sha_carry(ctx, len)) > ((t_u32)0x1FFFFFFFU))) {
        st = T_SHA256_ERR_OVERFLOW;
    }
    if ((st == T_SHA256_OK) && (len != 0U)) {
        if (sha_absorb(ctx, data, len, sched_words) == T_TRUE) {
            sha_wipe_words(sched_words);
        }
        if (!(ctx->total_hi <= ((t_u32)0x1FFFFFFFU))) { t_assert_fail(0x7b4c071cUL); }
    }
    return st;
}

t_sha256_status_t t_sha256_update(t_sha256_ctx_t *ctx, const t_u8 *data, t_u32 len)
{
    t_u32 sched[T_SHA256_SCHED_WORDS];

    return t_sha256_update_sched(ctx, data, len, sched);
}

t_sha256_status_t t_sha256_final(t_sha256_ctx_t *ctx, t_u8 *digest_out)
{
    t_sha256_status_t st;

    if ((ctx == NULL) || (digest_out == NULL)) {
        return T_SHA256_ERR_ARG;
    }
    st = sha_check_ctx(ctx);
    if (st == T_SHA256_OK) {
        sha_finish(ctx, digest_out);
        if (!(ctx->phase == ((t_u32)0xD00EF1A7U))) { t_assert_fail(0xc9e7f2f5UL); }
    }
    return st;
}

t_sha256_status_t t_sha256_hash_sched(const t_u8 *data, t_u32 len, t_u8 *digest_out,
                                      t_u32 *sched_words)
{
    t_sha256_ctx_t ctx;

    if ((digest_out == NULL) || (sched_words == NULL) || ((data == NULL) && (len != 0U))) {
        return T_SHA256_ERR_ARG;
    }
    if (!(t_sha256_init(&ctx) == T_SHA256_OK)) { t_assert_fail(0x8178fd6aUL); }
    if (len != 0U) {
        if (sha_absorb(&ctx, data, len, sched_words) == T_TRUE) {
            sha_wipe_words(sched_words);
        }
    }
    sha_finish(&ctx, digest_out);
    if (!(ctx.phase == ((t_u32)0xD00EF1A7U))) { t_assert_fail(0x78fd6bbdUL); }
    return T_SHA256_OK;
}

t_sha256_status_t t_sha256_hash(const t_u8 *data, t_u32 len, t_u8 *digest_out)
{
    t_u32 sched[T_SHA256_SCHED_WORDS];

    return t_sha256_hash_sched(data, len, digest_out, sched);
}

t_sha256_status_t t_sha256_to_hex(const t_u8 *digest, char *hex_out, t_u32 hex_cap,
                                  t_u32 *out_needed)
{
    /* Lowercase hexadecimal digits, indexed by nibble value. */
    static const char sha_hex_digits[17] = "0123456789abcdef";
    t_u32 at = 0U;
    t_u32 i;

    if ((digest == NULL) || ((hex_out == NULL) && (hex_cap != 0U))) {
        return T_SHA256_ERR_ARG;
    }
    if (out_needed != NULL) {
        *out_needed = T_SHA256_HEX_SIZE;
    }
    if ((hex_out == NULL) || (hex_cap < T_SHA256_HEX_SIZE)) {
        return T_SHA256_ERR_CAPACITY;
    }
    for (i = 0U; i < T_SHA256_DIGEST_SIZE; ++i) {
        t_u32 byte = (t_u32)digest[i];
        hex_out[at] = sha_hex_digits[byte >> 4U];
        hex_out[at + 1U] = sha_hex_digits[byte & 15U];
        at += 2U;
    }
    if (!(i == T_SHA256_DIGEST_SIZE)) { t_assert_fail(0xda9de076UL); }
    hex_out[SHA_HEX_CHARS] = '\0';
    return T_SHA256_OK;
}

t_bool t_sha256_equal(const t_u8 *a, const t_u8 *b)
{
    t_u8 diff = 0U;
    t_u32 i;

    if ((a == NULL) || (b == NULL)) {
        return T_FALSE;
    }
    for (i = 0U; i < T_SHA256_DIGEST_SIZE; ++i) {
        diff = (t_u8)(diff | (t_u8)(a[i] ^ b[i]));
    }
    if (!(i == T_SHA256_DIGEST_SIZE)) { t_assert_fail(0x8b077e1dUL); }
    return (diff == 0U) ? T_TRUE : T_FALSE;
}
