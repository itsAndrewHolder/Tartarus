/* Host check for TestFixedBoundaries/mul_exhaustive_q15_random_q31 (CP 6.12):
 * t_q15_mul on every one of the 2^32 input pairs, and t_q31_mul on random
 * pairs, each against an exact reference in 64-bit arithmetic (the host
 * harness may use long long; the slice never does). */
#include <stdio.h>
#include <stdlib.h>
#include "t_fixed.h"

void t_assert(t_bool ok) { if (!ok) { puts("t_assert failed"); exit(3); } }
void t_emit_i32(const char *tag, t_i32 v) { (void)tag; (void)v; }

static long long ref(long long a, long long b, int frac, long long lo, long long hi)
{
    long long p = a * b;
    long long half = 1LL << (frac - 1);
    long long q = (p >= 0) ? ((p + half) >> frac) : -((-p + half) >> frac);
    return q < lo ? lo : (q > hi ? hi : q);
}

int main(int argc, char **argv)
{
    unsigned long long st = 0x9E3779B97F4A7C15ULL;
    long n31 = (argc > 1) ? atol(argv[1]) : 50000000L;
    long long bad15 = 0, bad31 = 0, i;
    long a, b;
    for (a = -32768; a <= 32767; a++) {
        for (b = -32768; b <= 32767; b++) {
            if ((long long)t_q15_mul((t_q15)a, (t_q15)b) != ref(a, b, 15, -32768, 32767)) {
                bad15++;
            }
        }
    }
    for (i = 0; i < n31; i++) {
        long long x, y;
        st ^= st << 13; st ^= st >> 7; st ^= st << 17;
        x = (long long)(int)(unsigned)(st >> 32);
        y = (long long)(int)(unsigned)st;
        if ((i & 7) == 0) { y >>= (st >> 59); }
        if ((long long)t_q31_mul((t_q31)x, (t_q31)y) != ref(x, y, 31, -2147483648LL, 2147483647LL)) {
            bad31++;
        }
    }
    printf("q15_pairs=%lld q15_wrong=%lld q31_pairs=%ld q31_wrong=%lld\n", 65536LL * 65536LL, bad15, n31, bad31);
    return 0;
}
