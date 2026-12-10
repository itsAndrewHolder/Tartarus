/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#include "t_rtmath.h"

/*
 * Compensated summation (CP 6.11). Termination and bounds come from the
 * L5 flags (--unwinding-assertions, pointer and bounds checks) over every
 * call below. A symbolic double has a symbolic sign, an exponent field
 * chosen symbolically from 0 (zero and subnormal), 1, 52, 1000, 1023, 1053,
 * 2046 and 2047 (infinity and NaN), so every class and equal, near and far
 * exponents occur (equal exponents with opposite signs cancel), over a
 * fixed significand pattern with a symbolic last bit. A SAT proof over all
 * exponents and full 53-bit significands does not finish in the formal
 * budget (measured: over 300 s for two elements); TestF64SumLanes covers
 * full patterns on the host (1000000 vectors).
 */
static double sum_sym_f64(t_u32 pattern)
{
    double v = 0.0;
    unsigned char *p = (unsigned char *)&v;
    t_u32 probe = (t_u32)1U;
    const unsigned char *pp = (const unsigned char *)&probe;
    static const t_u32 exps[8] = {0U, 1U, 52U, 1000U, 1023U, 1053U, 2046U, 2047U};
    t_u32 sign = t_nondet_u32() & (t_u32)0x80000000UL;
    t_u32 hi = sign | (exps[t_nondet_u32() & (t_u32)7U] << 20) | (pattern & (t_u32)0x000FFFFFUL);
    t_u32 lo = (pattern << 12) | (t_nondet_u32() & (t_u32)1U);
    t_u32 i;
    for (i = (t_u32)0U; i < (t_u32)4U; ++i) {
        t_u32 hi_at = (pp[0] == (unsigned char)1U) ? ((t_u32)4U + i) : ((t_u32)3U - i);
        t_u32 lo_at = (pp[0] == (unsigned char)1U) ? i : ((t_u32)7U - i);
        p[hi_at] = (unsigned char)((hi >> (i * (t_u32)8U)) & (t_u32)0xFFU);
        p[lo_at] = (unsigned char)((lo >> (i * (t_u32)8U)) & (t_u32)0xFFU);
    }
    return v;
}

/* T_TRUE when a and b have the same bits, or both are NaN (Q35: payloads
 * are never compared). */
static t_bool sum_same_or_nan(double a, double b)
{
    const unsigned char *pa = (const unsigned char *)&a;
    const unsigned char *pb = (const unsigned char *)&b;
    t_u32 i;
    t_bool same = T_TRUE;
    /* Only a NaN is not <= itself (no float == or !=, T-L1-FLOAT-EQ). */
    if (!(a <= a) && !(b <= b)) {
        return T_TRUE;
    }
    for (i = (t_u32)0U; i < (t_u32)sizeof(double); ++i) {
        if (pa[i] != pb[i]) {
            same = T_FALSE;
        }
    }
    return same;
}

/* The length of the symbolic equality proof below. */
enum { SUM_REF_N = 3 };

/* The Neumaier sum written separately from t_rtmath_f64.c, one lane. */
static double sum_neumaier_ref(const double *x, t_u32 n)
{
    double s = 0.0;
    double c = 0.0;
    t_u32 i;
    for (i = (t_u32)0U; i < n; ++i) {
        double t = s + x[i];
        double as = (s < 0.0) ? -s : s;
        double av = (x[i] < 0.0) ? -x[i] : x[i];
        if (as >= av) {
            c = c + ((s - t) + x[i]);
        } else {
            c = c + ((x[i] - t) + s);
        }
        s = t;
    }
    return s + c;
}

/*
 * Bounds, termination and the empty sum, part 1 of 2 (part 2 is
 * formal_t_rtmath_sum_lanes.c): width 8 for every n <= 8 (every lane slot
 * is written) and t_f64_sum (width 4) for n <= 4. Element values do not
 * affect which elements are read or how often a loop runs, so they are
 * +0.0. The bounds proofs are split over two harnesses, each its own CBMC
 * run, because together they need about 2 GB, the L5 sandbox's limit.
 */
static void prove_sum_wide(void)
{
    static const double x[8] = {0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0, 0.0};
    t_u32 n = t_nondet_u32() & (t_u32)7U;
    t_u32 n8 = t_nondet_u32() & (t_u32)15U;

    t_assume((n <= (t_u32)4U) ? T_TRUE : T_FALSE);
    t_assume((n8 <= (t_u32)8U) ? T_TRUE : T_FALSE);
    t_assert(sum_same_or_nan(t_f64_sum_lanes(NULL, (t_u32)0U, (t_u32)1U), 0.0));
    t_assert(sum_same_or_nan(t_f64_sum_lanes(NULL, (t_u32)0U, (t_u32)2U), 0.0));
    t_assert(sum_same_or_nan(t_f64_sum_lanes(NULL, (t_u32)0U, (t_u32)4U), 0.0));
    t_assert(sum_same_or_nan(t_f64_sum_lanes(NULL, (t_u32)0U, (t_u32)8U), 0.0));
    t_assert(sum_same_or_nan(t_f64_sum(x, (t_u32)0U), 0.0));
    (void)t_f64_sum_lanes(x, n8, (t_u32)8U);
    (void)t_f64_sum(x, n);
}

/*
 * lanes == 1 is the separately written Neumaier sum, bit for bit (both NaN
 * counts as equal), for every symbolic input of length SUM_REF_N.
 */
static void prove_sum_ref(void)
{
    double x[SUM_REF_N];
    t_u32 i;

    for (i = (t_u32)0U; i < (t_u32)SUM_REF_N; ++i) {
        x[i] = sum_sym_f64((t_u32)0x5A5A5UL ^ (i * (t_u32)0x3C3C3UL));
    }
    t_assert(sum_same_or_nan(t_f64_sum_lanes(x, (t_u32)SUM_REF_N, (t_u32)1U),
                             sum_neumaier_ref(x, (t_u32)SUM_REF_N)));
}

int main(void)
{
    prove_sum_ref();
    prove_sum_wide();
    return 0;
}
