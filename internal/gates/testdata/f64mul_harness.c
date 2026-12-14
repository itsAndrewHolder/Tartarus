/* Host harness for TestF64Mul (CP 6.10a) and, built with -DOP_DIV,
 * TestF64Div (CP 6.10b): host test code, not Tier 0. Below, "product" reads
 * "quotient" in the division build.
 *
 * Default build (x86_64, SSE2): the oracle is the binary64 hardware product;
 * prints the number of vectors where t_f64_mul_ref or t_f64_mul (binary64
 * target) differs from it.
 * -DX87 build (gcc -m32 -mfpmath=387, control word 0x127F as Open Watcom
 * starts it): the oracle is t_f64_mul_ref; prints how often the x87 target
 * differs from it (must be 0) and how often the raw x87 operator does (the
 * control: must be nonzero).
 *
 * Vectors: every pair from a special/boundary table, the CP 6.10 hazard,
 * 3,000,000 products near and below DBL_MIN (the CP 6.10 spike), 3,000,000
 * full-range random bit patterns, and 2,000,000 products near overflow and
 * near DBL_MIN with short significands (ties). The division build adds
 * 3,000,000 quotients near and below DBL_MIN, 1,000,000 near overflow and
 * 1,000,000 by powers of two into the subnormal range (exact ties). Any NaN
 * equals any NaN. The division target is t_f64_div inside its precondition
 * and t_f64_div_checked outside it (CP 8.11b). */
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <stdint.h>
#ifdef X87
#include <fpu_control.h>
#endif
#include "t_f64.h"

#ifdef OP_DIV
#define HW_OP(a, b) ((a) / (b))
#define REF_OP t_f64_div_ref
#define TGT_OP tgt_div
#define OP_SYM "/"
#else
#define HW_OP(a, b) ((a) * (b))
#define REF_OP t_f64_mul_ref
#define TGT_OP t_f64_mul
#define OP_SYM "*"
#endif

void t_assert(t_bool c)
{
    if (!c) {
        fprintf(stderr, "t_assert failed\n");
        abort();
    }
}

static uint64_t bits(double d) { uint64_t u; memcpy(&u, &d, 8); return u; }
static double from(uint64_t u) { double d; memcpy(&d, &u, 8); return d; }
static uint64_t rng = 0x9E3779B97F4A7C15ull;
static uint64_t nx(void) { rng ^= rng << 13; rng ^= rng >> 7; rng ^= rng << 17; return rng; }
static int is_nan(uint64_t u) { return ((u >> 52) & 0x7ff) == 0x7ff && (u & 0xfffffffffffffull) != 0; }
static int differ(uint64_t x, uint64_t y) { return !(is_nan(x) && is_nan(y)) && x != y; }
static long n, bad, raw_bad;

#ifdef OP_DIV
/* CP 8.11b: t_f64_div takes a finite dividend and a finite, nonzero
 * divisor; every other pair goes through t_f64_div_checked, whose status
 * must name the class of the bits it stores and whose bits must be the
 * reference's exactly (NaN included). */
static double tgt_div(double a, double b)
{
    uint64_t ua = bits(a), ub = bits(b), uq;
    int fin_a = ((ua >> 52) & 0x7ff) != 0x7ff;
    int fin_b = ((ub >> 52) & 0x7ff) != 0x7ff;
    int nz_b = (ub & 0x7fffffffffffffffull) != 0;
    double q = 0.0;
    t_f64_status_t st;
    if (fin_a && fin_b && nz_b) {
        return t_f64_div(a, b);
    }
    st = t_f64_div_checked(a, b, &q);
    uq = bits(q);
    if (uq != bits(t_f64_div_ref(a, b)) ||
        st != (is_nan(uq) ? T_F64_NAN : (((uq >> 52) & 0x7ff) == 0x7ff ? T_F64_INF : T_F64_OK))) {
        fprintf(stderr, "t_f64_div_checked %016llx / %016llx: status %d bits %016llx\n",
                (unsigned long long)ua, (unsigned long long)ub, (int)st, (unsigned long long)uq);
        abort();
    }
    return q;
}
#endif

static void check(double a, double b)
{
    volatile double hw = HW_OP(a, b);
    uint64_t raw = bits(hw);
    uint64_t r = bits(REF_OP(a, b));
    uint64_t t = bits(TGT_OP(a, b));
    ++n;
#ifdef X87
    if (differ(raw, r)) ++raw_bad;
    if (differ(t, r)) {
        if (bad++ < 5) printf("x87 target %016llx " OP_SYM " %016llx: ref %016llx target %016llx\n",
                              (unsigned long long)bits(a), (unsigned long long)bits(b),
                              (unsigned long long)r, (unsigned long long)t);
    }
#else
    if (differ(raw, r) || differ(raw, t)) {
        if (bad++ < 5) printf("%016llx " OP_SYM " %016llx: binary64 %016llx ref %016llx target %016llx\n",
                              (unsigned long long)bits(a), (unsigned long long)bits(b),
                              (unsigned long long)raw, (unsigned long long)r, (unsigned long long)t);
    }
#endif
}

int main(void)
{
    static const uint64_t sp[] = {
        0, 0x8000000000000000ull, 0x7ff0000000000000ull, 0xfff0000000000000ull, 0x7ff8000000000000ull,
        0x7ff0000000000001ull, 1, 0x8000000000000001ull, 0x000fffffffffffffull, 0x0010000000000000ull,
        0x0010000000000001ull, 0x7fefffffffffffffull, 0x3ff0000000000000ull, 0xbff0000000000000ull,
        0x3fe0000000000000ull, 0x4000000000000000ull, 0x3ca0000000000000ull, 0x3cb0000000000000ull,
        0x0008000000000000ull, 0x3ff0000000000001ull, 0x3fefffffffffffffull, 0x7fe0000000000000ull,
        0x0000000000000003ull, 0x4340000000000000ull, 0x3c90000000000000ull, 0x0010000000400000ull,
        0x3c9fffffff800001ull
    };
    long i, j;
#ifdef X87
    { fpu_control_t w = 0x127f; _FPU_SETCW(w); }
#endif
    for (i = 0; i < (long)(sizeof sp / sizeof sp[0]); ++i)
        for (j = 0; j < (long)(sizeof sp / sizeof sp[0]); ++j)
            check(from(sp[i]), from(sp[j]));
    for (i = 0; i < 3000000; ++i) {
        uint64_t r1 = nx(), r2 = nx();
        int e1 = 1023 - 400 - (int)(r1 % 300), e2 = 1023 - 600 - (int)(r2 % 200);
        double a = from(((r1 >> 63) << 63) | ((uint64_t)e1 << 52) | (nx() & 0xfffffffffffffull));
        double b = from(((uint64_t)e2 << 52) | (nx() & 0xfffffffffffffull));
        if ((i & 7) == 0) b = from(nx() & 0xfffffffffffffull);
        check(a, b);
    }
    for (i = 0; i < 3000000; ++i) check(from(nx()), from(nx()));
    for (i = 0; i < 2000000; ++i) {
        uint64_t r1 = nx(), r2 = nx();
        int e1 = (int)(r1 % 2046) + 1;
        int e2 = (int)((2046 + 1023 - e1 + (int)(r2 % 64) - 32) % 2046) + 1;
        if (i & 1) e2 = (int)((1023 + 1 - e1 + 1023 - 52 - (int)(r2 % 60) + 4096) % 2046) + 1;
        check(from(((r1 >> 63) << 63) | ((uint64_t)e1 << 52) | (nx() & 0xfffff00000000ull)),
              from(((uint64_t)e2 << 52) | (nx() & 0xffff000000000ull)));
    }
#ifdef OP_DIV
    for (i = 0; i < 3000000; ++i) {
        /* Quotients near and below DBL_MIN: a small, b above 1. */
        uint64_t r1 = nx(), r2 = nx();
        int e1 = 1 + (int)(r1 % 200), e2 = 1023 + (int)(r2 % 120);
        double a = from(((r1 >> 63) << 63) | ((uint64_t)e1 << 52) | (nx() & 0xfffffffffffffull));
        double b = from(((uint64_t)e2 << 52) | (nx() & 0xfffffffffffffull));
        if ((i & 7) == 0) a = from(nx() & 0xfffffffffffffull);
        check(a, b);
    }
    for (i = 0; i < 1000000; ++i) {
        /* Quotients near overflow: a large, b below 1. */
        uint64_t r1 = nx(), r2 = nx();
        int e1 = 2046 - (int)(r1 % 60), e2 = 1023 - (int)(r2 % 60);
        check(from(((r1 >> 63) << 63) | ((uint64_t)e1 << 52) | (nx() & 0xfffffffffffffull)),
              from(((uint64_t)e2 << 52) | (nx() & 0xfffffffffffffull)));
    }
    for (i = 0; i < 1000000; ++i) {
        /* Division by a power of two into the subnormal range: exact ties. */
        uint64_t r1 = nx(), r2 = nx();
        int e1 = 1 + (int)(r1 % 60), e2 = 1023 + 1 + (int)(r2 % 60);
        check(from(((r1 >> 63) << 63) | ((uint64_t)e1 << 52) | (nx() & 0xfffffffffffffull)),
              from((uint64_t)e2 << 52));
    }
#endif
    printf("vectors=%ld differences=%ld raw_differences=%ld\n", n, bad, raw_bad);
    return 0;
}
