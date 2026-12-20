/* (c) Proto-Ambrosia C89 for copy and SHA-256 (CP 8.21f): hand-written in
 * the shape Ambrosia's C89 lowering would emit once the source has stated
 * its facts. The bignum kernels depend on the lane's word width and live in
 * lane/<lane>/proto_bignum.c.
 *
 * Facts written out here:
 *  - disjointness: the copy contract says dst and src never overlap, so
 *    each block is loaded whole before any byte of it is stored. Without
 *    restrict (not in C89) this order is what lets the compiler merge the
 *    byte moves into word or vector moves.
 *  - bounded loops with stated trip counts (n / 16 blocks; 64 rounds as
 *    4 groups of 16 on the 16-word schedule window, every index constant).
 *  - explicit inlining: the lowering writes each round's statements in
 *    place (C89 has no inline, and GCC's heuristics leave a 9-argument
 *    round function out of line).
 *  - stated wrap mode: every modular add is the wrap-free Tier 0 form
 *    (proto_add), which GCC folds to one add; rotates are the masked
 *    Tier 0 form, which GCC folds to one rotate.
 */
#include "na.h"

static const t_u32 proto_max = 0xFFFFFFFFU;

/* One 16-byte block, loaded whole, then stored. */
static void proto_block16(t_u8 *dst, const t_u8 *src)
{
    t_u8 b0 = src[0];
    t_u8 b1 = src[1];
    t_u8 b2 = src[2];
    t_u8 b3 = src[3];
    t_u8 b4 = src[4];
    t_u8 b5 = src[5];
    t_u8 b6 = src[6];
    t_u8 b7 = src[7];
    t_u8 b8 = src[8];
    t_u8 b9 = src[9];
    t_u8 b10 = src[10];
    t_u8 b11 = src[11];
    t_u8 b12 = src[12];
    t_u8 b13 = src[13];
    t_u8 b14 = src[14];
    t_u8 b15 = src[15];

    dst[0] = b0;
    dst[1] = b1;
    dst[2] = b2;
    dst[3] = b3;
    dst[4] = b4;
    dst[5] = b5;
    dst[6] = b6;
    dst[7] = b7;
    dst[8] = b8;
    dst[9] = b9;
    dst[10] = b10;
    dst[11] = b11;
    dst[12] = b12;
    dst[13] = b13;
    dst[14] = b14;
    dst[15] = b15;
}

/* One 8-byte block, loaded whole, then stored. */
static void proto_block8(t_u8 *dst, const t_u8 *src)
{
    t_u8 b0 = src[0];
    t_u8 b1 = src[1];
    t_u8 b2 = src[2];
    t_u8 b3 = src[3];
    t_u8 b4 = src[4];
    t_u8 b5 = src[5];
    t_u8 b6 = src[6];
    t_u8 b7 = src[7];

    dst[0] = b0;
    dst[1] = b1;
    dst[2] = b2;
    dst[3] = b3;
    dst[4] = b4;
    dst[5] = b5;
    dst[6] = b6;
    dst[7] = b7;
}

/* One 4-byte block, loaded whole, then stored. */
static void proto_block4(t_u8 *dst, const t_u8 *src)
{
    t_u8 b0 = src[0];
    t_u8 b1 = src[1];
    t_u8 b2 = src[2];
    t_u8 b3 = src[3];

    dst[0] = b0;
    dst[1] = b1;
    dst[2] = b2;
    dst[3] = b3;
}

void na_copy_proto(t_u8 *dst, const t_u8 *src, t_u32 n)
{
    t_u32 blocks = n >> 4;
    t_u32 off = 0U;
    t_u32 i;

    for (i = 0U; i < blocks; ++i) {
        proto_block16(&dst[off], &src[off]);
        off += 16U;
    }
    if ((n & 8U) != 0U) {
        proto_block8(&dst[off], &src[off]);
        off += 8U;
    }
    if ((n & 4U) != 0U) {
        proto_block4(&dst[off], &src[off]);
        off += 4U;
    }
    if ((n & 2U) != 0U) {
        t_u8 b0 = src[off];
        t_u8 b1 = src[off + 1U];

        dst[off] = b0;
        dst[off + 1U] = b1;
        off += 2U;
    }
    if ((n & 1U) != 0U) {
        dst[off] = src[off];
    }
}

/* (a + b) mod 2^32, wrap-free. */
static t_u32 proto_add(t_u32 a, t_u32 b)
{
    t_u32 sum = a;

    if (b > (proto_max - a)) {
        sum -= (proto_max - b) + 1U;
    } else {
        sum += b;
    }
    return sum;
}

/* Rotate right by n, 0 < n < 32, masking the bits that move to the top. */
static t_u32 proto_rotr(t_u32 x, t_u32 n)
{
    t_u32 low = x & ((1U << n) - 1U);

    return (low << (32U - n)) | (x >> n);
}

static const t_u32 proto_k[64] = {
    0x428A2F98U, 0x71374491U, 0xB5C0FBCFU, 0xE9B5DBA5U, 0x3956C25BU, 0x59F111F1U, 0x923F82A4U, 0xAB1C5ED5U,
    0xD807AA98U, 0x12835B01U, 0x243185BEU, 0x550C7DC3U, 0x72BE5D74U, 0x80DEB1FEU, 0x9BDC06A7U, 0xC19BF174U,
    0xE49B69C1U, 0xEFBE4786U, 0x0FC19DC6U, 0x240CA1CCU, 0x2DE92C6FU, 0x4A7484AAU, 0x5CB0A9DCU, 0x76F988DAU,
    0x983E5152U, 0xA831C66DU, 0xB00327C8U, 0xBF597FC7U, 0xC6E00BF3U, 0xD5A79147U, 0x06CA6351U, 0x14292967U,
    0x27B70A85U, 0x2E1B2138U, 0x4D2C6DFCU, 0x53380D13U, 0x650A7354U, 0x766A0ABBU, 0x81C2C92EU, 0x92722C85U,
    0xA2BFE8A1U, 0xA81A664BU, 0xC24B8B70U, 0xC76C51A3U, 0xD192E819U, 0xD6990624U, 0xF40E3585U, 0x106AA070U,
    0x19A4C116U, 0x1E376C08U, 0x2748774CU, 0x34B0BCB5U, 0x391C0CB3U, 0x4ED8AA4AU, 0x5B9CCA4FU, 0x682E6FF3U,
    0x748F82EEU, 0x78A5636FU, 0x84C87814U, 0x8CC70208U, 0x90BEFFFAU, 0xA4506CEBU, 0xBEF9A3F7U, 0xC67178F2U
};

/* Upper-case sigma 1 of e, Ch(e, f, g), upper-case sigma 0 of a, Maj(a, b, c). */
static t_u32 proto_big1(t_u32 e)
{
    return proto_rotr(e, 6U) ^ proto_rotr(e, 11U) ^ proto_rotr(e, 25U);
}

static t_u32 proto_ch(t_u32 e, t_u32 f, t_u32 g)
{
    return g ^ (e & (f ^ g));
}

static t_u32 proto_big0(t_u32 a)
{
    return proto_rotr(a, 2U) ^ proto_rotr(a, 13U) ^ proto_rotr(a, 22U);
}

static t_u32 proto_maj(t_u32 a, t_u32 b, t_u32 c)
{
    return (a & b) | (c & (a | b));
}

/* The next 16 schedule words over the 16-word window (FIPS 180-4 6.2.2
 * step 1), written out so every window index is a constant. */
static t_u32 proto_small0(t_u32 x)
{
    return proto_rotr(x, 7U) ^ proto_rotr(x, 18U) ^ (x >> 3);
}

static t_u32 proto_small1(t_u32 x)
{
    return proto_rotr(x, 17U) ^ proto_rotr(x, 19U) ^ (x >> 10);
}

static void proto_sched16(t_u32 *w)
{
    w[0U] = proto_add(proto_add(w[0U], proto_small0(w[1U])), proto_add(w[9U], proto_small1(w[14U])));
    w[1U] = proto_add(proto_add(w[1U], proto_small0(w[2U])), proto_add(w[10U], proto_small1(w[15U])));
    w[2U] = proto_add(proto_add(w[2U], proto_small0(w[3U])), proto_add(w[11U], proto_small1(w[0U])));
    w[3U] = proto_add(proto_add(w[3U], proto_small0(w[4U])), proto_add(w[12U], proto_small1(w[1U])));
    w[4U] = proto_add(proto_add(w[4U], proto_small0(w[5U])), proto_add(w[13U], proto_small1(w[2U])));
    w[5U] = proto_add(proto_add(w[5U], proto_small0(w[6U])), proto_add(w[14U], proto_small1(w[3U])));
    w[6U] = proto_add(proto_add(w[6U], proto_small0(w[7U])), proto_add(w[15U], proto_small1(w[4U])));
    w[7U] = proto_add(proto_add(w[7U], proto_small0(w[8U])), proto_add(w[0U], proto_small1(w[5U])));
    w[8U] = proto_add(proto_add(w[8U], proto_small0(w[9U])), proto_add(w[1U], proto_small1(w[6U])));
    w[9U] = proto_add(proto_add(w[9U], proto_small0(w[10U])), proto_add(w[2U], proto_small1(w[7U])));
    w[10U] = proto_add(proto_add(w[10U], proto_small0(w[11U])), proto_add(w[3U], proto_small1(w[8U])));
    w[11U] = proto_add(proto_add(w[11U], proto_small0(w[12U])), proto_add(w[4U], proto_small1(w[9U])));
    w[12U] = proto_add(proto_add(w[12U], proto_small0(w[13U])), proto_add(w[5U], proto_small1(w[10U])));
    w[13U] = proto_add(proto_add(w[13U], proto_small0(w[14U])), proto_add(w[6U], proto_small1(w[11U])));
    w[14U] = proto_add(proto_add(w[14U], proto_small0(w[15U])), proto_add(w[7U], proto_small1(w[12U])));
    w[15U] = proto_add(proto_add(w[15U], proto_small0(w[0U])), proto_add(w[8U], proto_small1(w[13U])));
}

void na_sha_proto(t_u32 *state, const t_u8 *block)
{
    t_u32 w[16];
    t_u32 a = state[0];
    t_u32 b = state[1];
    t_u32 c = state[2];
    t_u32 d = state[3];
    t_u32 e = state[4];
    t_u32 f = state[5];
    t_u32 g = state[6];
    t_u32 h = state[7];
    t_u32 t1;
    t_u32 t;
    t_u32 i;

    for (i = 0U; i < 16U; ++i) {
        w[i] = ((t_u32)block[4U * i] << 24) | ((t_u32)block[(4U * i) + 1U] << 16) |
               ((t_u32)block[(4U * i) + 2U] << 8) | (t_u32)block[(4U * i) + 3U];
    }
    for (t = 0U; t < 64U; t += 16U) {
        if (t != 0U) {
            proto_sched16(w);
        }
        t1 = proto_add(proto_add(h, proto_big1(e)), proto_add(proto_ch(e, f, g), proto_add(proto_k[t], w[0U])));
        d = proto_add(d, t1);
        h = proto_add(t1, proto_add(proto_big0(a), proto_maj(a, b, c)));
        t1 = proto_add(proto_add(g, proto_big1(d)), proto_add(proto_ch(d, e, f), proto_add(proto_k[t + 1U], w[1U])));
        c = proto_add(c, t1);
        g = proto_add(t1, proto_add(proto_big0(h), proto_maj(h, a, b)));
        t1 = proto_add(proto_add(f, proto_big1(c)), proto_add(proto_ch(c, d, e), proto_add(proto_k[t + 2U], w[2U])));
        b = proto_add(b, t1);
        f = proto_add(t1, proto_add(proto_big0(g), proto_maj(g, h, a)));
        t1 = proto_add(proto_add(e, proto_big1(b)), proto_add(proto_ch(b, c, d), proto_add(proto_k[t + 3U], w[3U])));
        a = proto_add(a, t1);
        e = proto_add(t1, proto_add(proto_big0(f), proto_maj(f, g, h)));
        t1 = proto_add(proto_add(d, proto_big1(a)), proto_add(proto_ch(a, b, c), proto_add(proto_k[t + 4U], w[4U])));
        h = proto_add(h, t1);
        d = proto_add(t1, proto_add(proto_big0(e), proto_maj(e, f, g)));
        t1 = proto_add(proto_add(c, proto_big1(h)), proto_add(proto_ch(h, a, b), proto_add(proto_k[t + 5U], w[5U])));
        g = proto_add(g, t1);
        c = proto_add(t1, proto_add(proto_big0(d), proto_maj(d, e, f)));
        t1 = proto_add(proto_add(b, proto_big1(g)), proto_add(proto_ch(g, h, a), proto_add(proto_k[t + 6U], w[6U])));
        f = proto_add(f, t1);
        b = proto_add(t1, proto_add(proto_big0(c), proto_maj(c, d, e)));
        t1 = proto_add(proto_add(a, proto_big1(f)), proto_add(proto_ch(f, g, h), proto_add(proto_k[t + 7U], w[7U])));
        e = proto_add(e, t1);
        a = proto_add(t1, proto_add(proto_big0(b), proto_maj(b, c, d)));
        t1 = proto_add(proto_add(h, proto_big1(e)), proto_add(proto_ch(e, f, g), proto_add(proto_k[t + 8U], w[8U])));
        d = proto_add(d, t1);
        h = proto_add(t1, proto_add(proto_big0(a), proto_maj(a, b, c)));
        t1 = proto_add(proto_add(g, proto_big1(d)), proto_add(proto_ch(d, e, f), proto_add(proto_k[t + 9U], w[9U])));
        c = proto_add(c, t1);
        g = proto_add(t1, proto_add(proto_big0(h), proto_maj(h, a, b)));
        t1 = proto_add(proto_add(f, proto_big1(c)), proto_add(proto_ch(c, d, e), proto_add(proto_k[t + 10U], w[10U])));
        b = proto_add(b, t1);
        f = proto_add(t1, proto_add(proto_big0(g), proto_maj(g, h, a)));
        t1 = proto_add(proto_add(e, proto_big1(b)), proto_add(proto_ch(b, c, d), proto_add(proto_k[t + 11U], w[11U])));
        a = proto_add(a, t1);
        e = proto_add(t1, proto_add(proto_big0(f), proto_maj(f, g, h)));
        t1 = proto_add(proto_add(d, proto_big1(a)), proto_add(proto_ch(a, b, c), proto_add(proto_k[t + 12U], w[12U])));
        h = proto_add(h, t1);
        d = proto_add(t1, proto_add(proto_big0(e), proto_maj(e, f, g)));
        t1 = proto_add(proto_add(c, proto_big1(h)), proto_add(proto_ch(h, a, b), proto_add(proto_k[t + 13U], w[13U])));
        g = proto_add(g, t1);
        c = proto_add(t1, proto_add(proto_big0(d), proto_maj(d, e, f)));
        t1 = proto_add(proto_add(b, proto_big1(g)), proto_add(proto_ch(g, h, a), proto_add(proto_k[t + 14U], w[14U])));
        f = proto_add(f, t1);
        b = proto_add(t1, proto_add(proto_big0(c), proto_maj(c, d, e)));
        t1 = proto_add(proto_add(a, proto_big1(f)), proto_add(proto_ch(f, g, h), proto_add(proto_k[t + 15U], w[15U])));
        e = proto_add(e, t1);
        a = proto_add(t1, proto_add(proto_big0(b), proto_maj(b, c, d)));
    }
    state[0] = proto_add(state[0], a);
    state[1] = proto_add(state[1], b);
    state[2] = proto_add(state[2], c);
    state[3] = proto_add(state[3], d);
    state[4] = proto_add(state[4], e);
    state[5] = proto_add(state[5], f);
    state[6] = proto_add(state[6], g);
    state[7] = proto_add(state[7], h);
}
