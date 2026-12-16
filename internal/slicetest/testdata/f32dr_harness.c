/* Host harness for TestF32DoubleRounding (CP 6.10b): host test code, not
 * Tier 0. Writes the float results of a + b, a - b, a * b and a / b for a
 * fixed vector set to the file argv[1] (4 bytes each, host order). Built
 * twice: SSE (-msse2 -mfpmath=sse, one rounding to binary32) and -DX87
 * (-mfpmath=387 at control word 0x127F as Open Watcom starts it: rounded to
 * 53 bits in the register, then to 24 on the store). The test compares the
 * two files: identical files mean double rounding never showed.
 *
 * Vectors: every pair of a special/boundary table, then 3,000,000 random
 * pairs per family: full-range bit patterns, operands whose results land
 * near and below FLT_MIN (subnormal floats), and short significands (ties). */
#include <stdio.h>
#include <string.h>
#include <stdint.h>
#ifdef X87
#include <fpu_control.h>
#endif

static uint32_t rng = 0x9E3779B9u;
static uint32_t nx(void) { rng ^= rng << 13; rng ^= rng >> 17; rng ^= rng << 5; return rng; }
static float fromb(uint32_t u) { float f; memcpy(&f, &u, 4); return f; }
static FILE *out;
static long n;

static void put(float r)
{
    uint32_t u;
    memcpy(&u, &r, 4);
    /* Any NaN equals any NaN. */
    if (((u >> 23) & 0xffu) == 0xffu && (u & 0x7fffffu) != 0u) u = 0x7fc00000u;
    fwrite(&u, 4, 1, out);
}

static void check(uint32_t x, uint32_t y)
{
    volatile float a = fromb(x), b = fromb(y);
    volatile float s = a + b, d = a - b, m = a * b, q = a / b;
    put(s); put(d); put(m); put(q);
    ++n;
}

static uint32_t mk(uint32_t sign, uint32_t e, uint32_t frac) { return (sign << 31) | (e << 23) | (frac & 0x7fffffu); }

int main(int argc, char **argv)
{
    static const uint32_t sp[] = {
        0, 0x80000000u, 0x7f800000u, 0xff800000u, 0x7fc00000u, 1, 0x80000001u, 0x007fffffu,
        0x00800000u, 0x00800001u, 0x7f7fffffu, 0x3f800000u, 0xbf800000u, 0x3f000000u, 0x40000000u,
        0x33800000u, 0x34000000u, 0x00400000u, 0x3f800001u, 0x3f7fffffu, 0x00000003u, 0x4b800000u
    };
    long i, j;
#ifdef X87
    { fpu_control_t w = 0x127f; _FPU_SETCW(w); }
#endif
    if (argc != 2 || (out = fopen(argv[1], "wb")) == NULL) return 2;
    for (i = 0; i < (long)(sizeof sp / sizeof sp[0]); ++i)
        for (j = 0; j < (long)(sizeof sp / sizeof sp[0]); ++j)
            check(sp[i], sp[j]);
    for (i = 0; i < 3000000; ++i) check(nx(), nx());
    for (i = 0; i < 3000000; ++i) {
        /* Products and quotients near and below FLT_MIN; sums of subnormals. */
        uint32_t r = nx();
        uint32_t e1 = 1u + r % 40u, e2 = (i & 1) ? 127u - 40u + (nx() % 60u) : 127u + (nx() % 40u);
        if ((i & 3) == 3) e2 = nx() % 3u;
        check(mk(r >> 31, (i & 7) == 0 ? 0u : e1, nx()), mk(nx() >> 31, e2, nx()));
    }
    for (i = 0; i < 3000000; ++i) {
        /* Short significands, exponents spread: exact ties and halfway sums. */
        uint32_t e1 = 1u + nx() % 254u, e2 = 1u + nx() % 254u;
        check(mk(nx() >> 31, e1, nx() & 0x7ff000u), mk(nx() >> 31, e2, nx() & 0x7f0000u));
    }
    fclose(out);
    printf("vectors=%ld\n", n);
    return 0;
}
