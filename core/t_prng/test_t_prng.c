/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_prng.h"

/* Independent Python vector generator for the second sequence:
 * a, c, m = 6364136223846793005, 2*0x123456789abcdef0+1, 2**64
 * s = ((c + 0xfedcba9876543210)*a + c) % m
 * for _ in range(6):
 *     x, r = ((s ^ (s >> 18)) >> 27) % 2**32, s >> 59
 *     print(hex(((x >> r) | (x << (32-r))) % 2**32))
 *     s = (s*a + c) % m
 */
static void test_wide(void)
{
    const t_u32 expected[6] = {
        (t_u32)0x1E824C09UL, (t_u32)0x5EF51F62UL, (t_u32)0x835CB43EUL,
        (t_u32)0x26E24320UL, (t_u32)0xDD8E760EUL, (t_u32)0xE3226073UL
    };
    t_u64 seed = t_u64_shl(t_u64_from_u32((t_u32)0xFEDCBA98UL), 32U);
    t_u64 stream = t_u64_shl(t_u64_from_u32((t_u32)0x12345678UL), 32U);
    t_prng_t p;
    t_u32 i;

    seed = t_u64_add(seed, t_u64_from_u32((t_u32)0x76543210UL));
    stream = t_u64_add(stream, t_u64_from_u32((t_u32)0x9ABCDEF0UL));
    t_prng_seed(&p, seed, stream);
    for (i = 0U; i < 6U; ++i) {
        t_u32 word = t_prng_u32(&p);
        t_assert(word == expected[i]);
    }
}

static void test_draws(void)
{
    t_prng_t p;
    t_u8 data[6] = { 0U };
    t_bytes_mut_t bytes = { NULL, 0U };
    t_u32 zero;
    t_u32 word;

    t_prng_seed(&p, t_u64_from_u32(42U), t_u64_from_u32(54U));
    t_prng_seed(NULL, p.state, p.inc);
    zero = t_prng_u32(NULL);
    t_assert(zero == 0U);
    t_prng_advance(NULL, p.inc);
    t_prng_fill(&p, bytes);
    word = t_prng_below(&p, 0U);
    t_assert(word == 0U);
    word = t_prng_below(&p, 1U);
    t_assert(word == 0U);
    word = t_prng_below(&p, (t_u32)0x80000001UL);
    t_assert(word == (t_u32)0x3A1D332FUL);
    bytes.ptr = data;
    bytes.len = 5U;
    t_prng_fill(&p, bytes);
    t_assert((data[0] == 0x93U) && (data[1] == 0xF2U));
    t_assert((data[2] == 0xD2U) && (data[3] == 0x83U));
    t_assert((data[4] == 0x4BU) && (data[5] == 0U));
    word = t_prng_u32(&p);
    t_assert(word == (t_u32)0xCBED606EUL);
}

int main(void)
{
    const t_u32 demo[6] = {
        (t_u32)0xA15C02B7UL, (t_u32)0x7B47F409UL, (t_u32)0xBA1D3330UL,
        (t_u32)0x83D2F293UL, (t_u32)0xBFA4784BUL, (t_u32)0xCBED606EUL
    };
    t_prng_t p;
    t_prng_t q;
    t_u32 i;
    t_u32 next;
    t_u32 jumped;

    test_wide();
    test_draws();
    t_prng_seed(&p, t_u64_from_u32(42U), t_u64_from_u32(54U));
    q = p;
    for (i = 0U; i < 1000U; ++i) {
        t_u32 word = t_prng_u32(&p);
        if (i < 6U) {
            t_assert(word == demo[i]);
        }
        t_emit_u32("pcg", word);
    }
    t_prng_advance(&q, t_u64_from_u32(1000U));
    next = t_prng_u32(&p);
    jumped = t_prng_u32(&q);
    t_assert(next == jumped);
    t_prng_advance(&q, t_u64_sub(t_u64_from_u32(0U), t_u64_from_u32(1001U)));
    jumped = t_prng_u32(&q);
    t_assert(jumped == demo[0]);
    return 0;
}
