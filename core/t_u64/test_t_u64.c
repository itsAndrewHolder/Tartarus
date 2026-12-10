/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_u64.h"

/* Test vectors for the pair backend (CP 6.4); expected values computed
 * independently with arbitrary-precision integers. Each row is hi, lo. */

static t_u64 mk(t_u32 hi, t_u32 lo)
{
    return t_u64_add(t_u64_shl(t_u64_from_u32(hi), (t_u32)32U), t_u64_from_u32(lo));
}

static void expect(t_u64 v, t_u32 hi, t_u32 lo)
{
    t_assert(t_u64_hi(v) == hi);
    t_assert(t_u64_lo(v) == lo);
}

/* a, b, a + b, a - b, cmp(a, b) + 1 */
static const t_u32 add_sub_vec[15][9] = {
    { (t_u32)0x00000000UL, (t_u32)0x00000000UL, (t_u32)0x00000001UL, (t_u32)0x00000000UL,
      (t_u32)0x00000001UL, (t_u32)0x00000000UL, (t_u32)0xFFFFFFFFUL, (t_u32)0x00000000UL,
      (t_u32)0U },
    { (t_u32)0x00000000UL, (t_u32)0x00000001UL, (t_u32)0xDEADBEEFUL, (t_u32)0xCAFEBABEUL,
      (t_u32)0xDEADBEEFUL, (t_u32)0xCAFEBABFUL, (t_u32)0x21524110UL, (t_u32)0x35014543UL,
      (t_u32)0U },
    { (t_u32)0x00000000UL, (t_u32)0xFFFFFFFFUL, (t_u32)0x7FFFFFFFUL, (t_u32)0xFFFFFFFFUL,
      (t_u32)0x80000000UL, (t_u32)0xFFFFFFFEUL, (t_u32)0x80000001UL, (t_u32)0x00000000UL,
      (t_u32)0U },
    { (t_u32)0x00000001UL, (t_u32)0x00000000UL, (t_u32)0x00000000UL, (t_u32)0xFFFFFFFFUL,
      (t_u32)0x00000001UL, (t_u32)0xFFFFFFFFUL, (t_u32)0x00000000UL, (t_u32)0x00000001UL,
      (t_u32)2U },
    { (t_u32)0xFFFFFFFFUL, (t_u32)0xFFFFFFFFUL, (t_u32)0x00000001UL, (t_u32)0xFFFFFFFFUL,
      (t_u32)0x00000001UL, (t_u32)0xFFFFFFFEUL, (t_u32)0xFFFFFFFEUL, (t_u32)0x00000000UL,
      (t_u32)2U },
    { (t_u32)0x80000000UL, (t_u32)0x00000000UL, (t_u32)0x80000000UL, (t_u32)0x00000000UL,
      (t_u32)0x00000000UL, (t_u32)0x00000000UL, (t_u32)0x00000000UL, (t_u32)0x00000000UL,
      (t_u32)1U },
    { (t_u32)0x7FFFFFFFUL, (t_u32)0xFFFFFFFFUL, (t_u32)0x00000000UL, (t_u32)0x00000001UL,
      (t_u32)0x80000000UL, (t_u32)0x00000000UL, (t_u32)0x7FFFFFFFUL, (t_u32)0xFFFFFFFEUL,
      (t_u32)2U },
    { (t_u32)0x01234567UL, (t_u32)0x89ABCDEFUL, (t_u32)0xFEDCBA98UL, (t_u32)0x76543210UL,
      (t_u32)0xFFFFFFFFUL, (t_u32)0xFFFFFFFFUL, (t_u32)0x02468ACFUL, (t_u32)0x13579BDFUL,
      (t_u32)0U },
    { (t_u32)0xFEDCBA98UL, (t_u32)0x76543210UL, (t_u32)0xFFFFFFFFUL, (t_u32)0xFFFFFFFFUL,
      (t_u32)0xFEDCBA98UL, (t_u32)0x7654320FUL, (t_u32)0xFEDCBA98UL, (t_u32)0x76543211UL,
      (t_u32)0U },
    { (t_u32)0x00000001UL, (t_u32)0xFFFFFFFFUL, (t_u32)0x00000000UL, (t_u32)0x00000000UL,
      (t_u32)0x00000001UL, (t_u32)0xFFFFFFFFUL, (t_u32)0x00000001UL, (t_u32)0xFFFFFFFFUL,
      (t_u32)2U },
    { (t_u32)0xDEADBEEFUL, (t_u32)0xCAFEBABEUL, (t_u32)0x01234567UL, (t_u32)0x89ABCDEFUL,
      (t_u32)0xDFD10457UL, (t_u32)0x54AA88ADUL, (t_u32)0xDD8A7988UL, (t_u32)0x4152ECCFUL,
      (t_u32)2U },
    { (t_u32)0xFFFFFFFFUL, (t_u32)0xFFFFFFFFUL, (t_u32)0x00000000UL, (t_u32)0x00000001UL,
      (t_u32)0x00000000UL, (t_u32)0x00000000UL, (t_u32)0xFFFFFFFFUL, (t_u32)0xFFFFFFFEUL,
      (t_u32)2U },
    { (t_u32)0x00000000UL, (t_u32)0x00000000UL, (t_u32)0x00000000UL, (t_u32)0x00000001UL,
      (t_u32)0x00000000UL, (t_u32)0x00000001UL, (t_u32)0xFFFFFFFFUL, (t_u32)0xFFFFFFFFUL,
      (t_u32)0U },
    { (t_u32)0x00000000UL, (t_u32)0xFFFFFFFFUL, (t_u32)0x00000000UL, (t_u32)0x00000001UL,
      (t_u32)0x00000001UL, (t_u32)0x00000000UL, (t_u32)0x00000000UL, (t_u32)0xFFFFFFFEUL,
      (t_u32)2U },
    { (t_u32)0x00000000UL, (t_u32)0x00000005UL, (t_u32)0x00000000UL, (t_u32)0x00000005UL,
      (t_u32)0x00000000UL, (t_u32)0x0000000AUL, (t_u32)0x00000000UL, (t_u32)0x00000000UL,
      (t_u32)1U }
};

/* a, b, a * b */
static const t_u32 mul_vec[9][4] = {
    { (t_u32)0x00000000UL, (t_u32)0x00000000UL, (t_u32)0x00000000UL, (t_u32)0x00000000UL },
    { (t_u32)0x00000001UL, (t_u32)0xFFFFFFFFUL, (t_u32)0x00000000UL, (t_u32)0xFFFFFFFFUL },
    { (t_u32)0xFFFFFFFFUL, (t_u32)0xFFFFFFFFUL, (t_u32)0xFFFFFFFEUL, (t_u32)0x00000001UL },
    { (t_u32)0x00010000UL, (t_u32)0x00010000UL, (t_u32)0x00000001UL, (t_u32)0x00000000UL },
    { (t_u32)0x12345678UL, (t_u32)0x9ABCDEF1UL, (t_u32)0x0B00EA4EUL, (t_u32)0x366176F8UL },
    { (t_u32)0x80000000UL, (t_u32)0x00000002UL, (t_u32)0x00000001UL, (t_u32)0x00000000UL },
    { (t_u32)0x0000FFFFUL, (t_u32)0x0000FFFFUL, (t_u32)0x00000000UL, (t_u32)0xFFFE0001UL },
    { (t_u32)0xDEADBEEFUL, (t_u32)0xCAFEBABEUL, (t_u32)0xB092AB7BUL, (t_u32)0x88CF5B62UL },
    { (t_u32)0x00FF00FFUL, (t_u32)0xFF00FF00UL, (t_u32)0x00FE02FCUL, (t_u32)0x02FE0100UL }
};

/* x, n, x << n, x >> n */
static const t_u32 shift_vec[24][7] = {
    { (t_u32)0x01234567UL, (t_u32)0x89ABCDEFUL, (t_u32)0U, (t_u32)0x01234567UL,
      (t_u32)0x89ABCDEFUL, (t_u32)0x01234567UL, (t_u32)0x89ABCDEFUL },
    { (t_u32)0x01234567UL, (t_u32)0x89ABCDEFUL, (t_u32)1U, (t_u32)0x02468ACFUL,
      (t_u32)0x13579BDEUL, (t_u32)0x0091A2B3UL, (t_u32)0xC4D5E6F7UL },
    { (t_u32)0x01234567UL, (t_u32)0x89ABCDEFUL, (t_u32)4U, (t_u32)0x12345678UL,
      (t_u32)0x9ABCDEF0UL, (t_u32)0x00123456UL, (t_u32)0x789ABCDEUL },
    { (t_u32)0x01234567UL, (t_u32)0x89ABCDEFUL, (t_u32)31U, (t_u32)0xC4D5E6F7UL,
      (t_u32)0x80000000UL, (t_u32)0x00000000UL, (t_u32)0x02468ACFUL },
    { (t_u32)0x01234567UL, (t_u32)0x89ABCDEFUL, (t_u32)32U, (t_u32)0x89ABCDEFUL,
      (t_u32)0x00000000UL, (t_u32)0x00000000UL, (t_u32)0x01234567UL },
    { (t_u32)0x01234567UL, (t_u32)0x89ABCDEFUL, (t_u32)33U, (t_u32)0x13579BDEUL,
      (t_u32)0x00000000UL, (t_u32)0x00000000UL, (t_u32)0x0091A2B3UL },
    { (t_u32)0x01234567UL, (t_u32)0x89ABCDEFUL, (t_u32)40U, (t_u32)0xABCDEF00UL,
      (t_u32)0x00000000UL, (t_u32)0x00000000UL, (t_u32)0x00012345UL },
    { (t_u32)0x01234567UL, (t_u32)0x89ABCDEFUL, (t_u32)63U, (t_u32)0x80000000UL,
      (t_u32)0x00000000UL, (t_u32)0x00000000UL, (t_u32)0x00000000UL },
    { (t_u32)0xFFFFFFFFUL, (t_u32)0xFFFFFFFFUL, (t_u32)0U, (t_u32)0xFFFFFFFFUL,
      (t_u32)0xFFFFFFFFUL, (t_u32)0xFFFFFFFFUL, (t_u32)0xFFFFFFFFUL },
    { (t_u32)0xFFFFFFFFUL, (t_u32)0xFFFFFFFFUL, (t_u32)1U, (t_u32)0xFFFFFFFFUL,
      (t_u32)0xFFFFFFFEUL, (t_u32)0x7FFFFFFFUL, (t_u32)0xFFFFFFFFUL },
    { (t_u32)0xFFFFFFFFUL, (t_u32)0xFFFFFFFFUL, (t_u32)4U, (t_u32)0xFFFFFFFFUL,
      (t_u32)0xFFFFFFF0UL, (t_u32)0x0FFFFFFFUL, (t_u32)0xFFFFFFFFUL },
    { (t_u32)0xFFFFFFFFUL, (t_u32)0xFFFFFFFFUL, (t_u32)31U, (t_u32)0xFFFFFFFFUL,
      (t_u32)0x80000000UL, (t_u32)0x00000001UL, (t_u32)0xFFFFFFFFUL },
    { (t_u32)0xFFFFFFFFUL, (t_u32)0xFFFFFFFFUL, (t_u32)32U, (t_u32)0xFFFFFFFFUL,
      (t_u32)0x00000000UL, (t_u32)0x00000000UL, (t_u32)0xFFFFFFFFUL },
    { (t_u32)0xFFFFFFFFUL, (t_u32)0xFFFFFFFFUL, (t_u32)33U, (t_u32)0xFFFFFFFEUL,
      (t_u32)0x00000000UL, (t_u32)0x00000000UL, (t_u32)0x7FFFFFFFUL },
    { (t_u32)0xFFFFFFFFUL, (t_u32)0xFFFFFFFFUL, (t_u32)40U, (t_u32)0xFFFFFF00UL,
      (t_u32)0x00000000UL, (t_u32)0x00000000UL, (t_u32)0x00FFFFFFUL },
    { (t_u32)0xFFFFFFFFUL, (t_u32)0xFFFFFFFFUL, (t_u32)63U, (t_u32)0x80000000UL,
      (t_u32)0x00000000UL, (t_u32)0x00000000UL, (t_u32)0x00000001UL },
    { (t_u32)0x80000000UL, (t_u32)0x00000001UL, (t_u32)0U, (t_u32)0x80000000UL,
      (t_u32)0x00000001UL, (t_u32)0x80000000UL, (t_u32)0x00000001UL },
    { (t_u32)0x80000000UL, (t_u32)0x00000001UL, (t_u32)1U, (t_u32)0x00000000UL,
      (t_u32)0x00000002UL, (t_u32)0x40000000UL, (t_u32)0x00000000UL },
    { (t_u32)0x80000000UL, (t_u32)0x00000001UL, (t_u32)4U, (t_u32)0x00000000UL,
      (t_u32)0x00000010UL, (t_u32)0x08000000UL, (t_u32)0x00000000UL },
    { (t_u32)0x80000000UL, (t_u32)0x00000001UL, (t_u32)31U, (t_u32)0x00000000UL,
      (t_u32)0x80000000UL, (t_u32)0x00000001UL, (t_u32)0x00000000UL },
    { (t_u32)0x80000000UL, (t_u32)0x00000001UL, (t_u32)32U, (t_u32)0x00000001UL,
      (t_u32)0x00000000UL, (t_u32)0x00000000UL, (t_u32)0x80000000UL },
    { (t_u32)0x80000000UL, (t_u32)0x00000001UL, (t_u32)33U, (t_u32)0x00000002UL,
      (t_u32)0x00000000UL, (t_u32)0x00000000UL, (t_u32)0x40000000UL },
    { (t_u32)0x80000000UL, (t_u32)0x00000001UL, (t_u32)40U, (t_u32)0x00000100UL,
      (t_u32)0x00000000UL, (t_u32)0x00000000UL, (t_u32)0x00800000UL },
    { (t_u32)0x80000000UL, (t_u32)0x00000001UL, (t_u32)63U, (t_u32)0x80000000UL,
      (t_u32)0x00000000UL, (t_u32)0x00000000UL, (t_u32)0x00000001UL }
};

/* n, d, n / d, n % d */
static const t_u32 div_vec[11][6] = {
    { (t_u32)0x00000000UL, (t_u32)0x00000000UL, (t_u32)0x00000001UL, (t_u32)0x00000000UL,
      (t_u32)0x00000000UL, (t_u32)0x00000000UL },
    { (t_u32)0xFFFFFFFFUL, (t_u32)0xFFFFFFFFUL, (t_u32)0x00000001UL, (t_u32)0xFFFFFFFFUL,
      (t_u32)0xFFFFFFFFUL, (t_u32)0x00000000UL },
    { (t_u32)0xFFFFFFFFUL, (t_u32)0xFFFFFFFFUL, (t_u32)0xFFFFFFFFUL, (t_u32)0x00000001UL,
      (t_u32)0x00000001UL, (t_u32)0x00000000UL },
    { (t_u32)0xFFFFFFFFUL, (t_u32)0xFFFFFFFFUL, (t_u32)0x00000002UL, (t_u32)0x7FFFFFFFUL,
      (t_u32)0xFFFFFFFFUL, (t_u32)0x00000001UL },
    { (t_u32)0x01234567UL, (t_u32)0x89ABCDEFUL, (t_u32)0x0000000AUL, (t_u32)0x001D208AUL,
      (t_u32)0x5A912E31UL, (t_u32)0x00000005UL },
    { (t_u32)0x00000000UL, (t_u32)0xFFFFFFFFUL, (t_u32)0xFFFFFFFFUL, (t_u32)0x00000000UL,
      (t_u32)0x00000001UL, (t_u32)0x00000000UL },
    { (t_u32)0x00000000UL, (t_u32)0xFFFFFFFEUL, (t_u32)0xFFFFFFFFUL, (t_u32)0x00000000UL,
      (t_u32)0x00000000UL, (t_u32)0xFFFFFFFEUL },
    { (t_u32)0xDEADBEEFUL, (t_u32)0xCAFEBABEUL, (t_u32)0x80000001UL, (t_u32)0x00000001UL,
      (t_u32)0xBD5B7DDCUL, (t_u32)0x0DA33CE2UL },
    { (t_u32)0x80000000UL, (t_u32)0x00000000UL, (t_u32)0x00000003UL, (t_u32)0x2AAAAAAAUL,
      (t_u32)0xAAAAAAAAUL, (t_u32)0x00000002UL },
    { (t_u32)0x00000005UL, (t_u32)0x00000000UL, (t_u32)0x00000007UL, (t_u32)0x00000000UL,
      (t_u32)0xB6DB6DB6UL, (t_u32)0x00000006UL },
    { (t_u32)0x0DE0B6B3UL, (t_u32)0xA7640000UL, (t_u32)0x3B9ACA07UL, (t_u32)0x00000000UL,
      (t_u32)0x3B9AC9F9UL, (t_u32)0x00000031UL }
};

static void test_add_sub_cmp(void)
{
    t_u32 i;
    t_u32 acc = (t_u32)0U;
    for (i = (t_u32)0U; i < (t_u32)15U; ++i) {
        const t_u32 *v = add_sub_vec[i];
        t_u64 a = mk(v[0], v[1]);
        t_u64 b = mk(v[2], v[3]);
        t_i32 c = t_u64_cmp(a, b);
        expect(t_u64_add(a, b), v[4], v[5]);
        expect(t_u64_sub(a, b), v[6], v[7]);
        t_assert(c == ((t_i32)v[8] - (t_i32)1));
        t_assert(t_u64_eq(a, b) == ((v[8] == (t_u32)1U) ? T_TRUE : T_FALSE));
        t_assert(t_u64_eq(a, a) == T_TRUE);
        acc ^= t_u64_lo(t_u64_add(a, b)) ^ t_u64_hi(t_u64_sub(a, b));
    }
    t_emit_u32("u64_addsub", acc);
}

static void test_mul(void)
{
    t_u32 i;
    t_u32 acc = (t_u32)0U;
    for (i = (t_u32)0U; i < (t_u32)9U; ++i) {
        const t_u32 *v = mul_vec[i];
        t_u64 p = t_u64_mul_32x32(v[0], v[1]);
        expect(p, v[2], v[3]);
        expect(t_u64_mul_32x32(v[1], v[0]), v[2], v[3]);
        acc ^= t_u64_hi(p) ^ t_u64_lo(p);
    }
    t_emit_u32("u64_mul", acc);
}

static void test_shift(void)
{
    t_u32 i;
    t_u32 acc = (t_u32)0U;
    for (i = (t_u32)0U; i < (t_u32)24U; ++i) {
        const t_u32 *v = shift_vec[i];
        t_u64 x = mk(v[0], v[1]);
        t_u64 l = t_u64_shl(x, v[2]);
        t_u64 r = t_u64_shr(x, v[2]);
        expect(l, v[3], v[4]);
        expect(r, v[5], v[6]);
        acc ^= t_u64_lo(l) ^ t_u64_hi(r);
    }
    t_emit_u32("u64_shift", acc);
}

static void test_divmod(void)
{
    t_u32 i;
    t_u32 acc = (t_u32)0U;
    for (i = (t_u32)0U; i < (t_u32)11U; ++i) {
        const t_u32 *v = div_vec[i];
        t_u32 rem = (t_u32)0xFFFFFFFFUL;
        t_u64 q = t_u64_divmod_u32(mk(v[0], v[1]), v[2], &rem);
        expect(q, v[3], v[4]);
        t_assert(rem == v[5]);
        acc ^= t_u64_lo(q) ^ rem;
    }
    t_emit_u32("u64_div", acc);
}

static void test_from_u32(void)
{
    t_u64 a = t_u64_from_u32((t_u32)0xA55A1234UL);
    expect(a, (t_u32)0U, (t_u32)0xA55A1234UL);
    t_assert(t_u64_cmp(a, t_u64_from_u32((t_u32)0U)) == (t_i32)1);
}

int main(void)
{
    test_from_u32();
    test_add_sub_cmp();
    test_mul();
    test_shift();
    test_divmod();
    return 0;
}
