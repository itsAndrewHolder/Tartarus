/* @tartarus-file version=0.4.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "t_f64.h"
#include "tartarus_bench.h"

/*
 * Division throughput (CP 8.11b): each iteration divides 16 fixed pairs of
 * finite, nonzero binary64 operands (inside t_f64_div's precondition:
 * ordinary quotients, a subnormal result, a quotient just below DBL_MIN and
 * an overflow to infinity) and stores every quotient to a volatile sink;
 * 16 bytes of operands per division. The bench oracle links the same
 * adapter against bench_oracle_t_f64.c, where t_f64_div is the
 * integer-only reference t_f64_div_ref, so the ratio is lane target over
 * reference twin.
 */

/* Operand pairs per iteration and bytes of operands per pair. */
enum { BENCH_PAIRS = 16, BENCH_PAIR_BYTES = 16 };

/* Iterations per sample. */
enum { BENCH_ITERS = 1000 };

/* Operands as binary64 words: a hi, a lo, b hi, b lo. */
static const t_u32 bench_words[BENCH_PAIRS][4] = {
    { 0x3ff00000UL, 0x00000000UL, 0x40080000UL, 0x00000000UL },
    { 0x3ff00000UL, 0x00000000UL, 0x40240000UL, 0x00000000UL },
    { 0x400921fbUL, 0x54442d18UL, 0x4005bf0aUL, 0x8b145769UL },
    { 0x3ff00000UL, 0x00000001UL, 0x3ff00000UL, 0x00000002UL },
    { 0x0027d70aUL, 0xbe6c2ebcUL, 0x4012d942UL, 0xd8ac9c12UL },
    { 0x8027d70aUL, 0xbe6c2ebcUL, 0x4012d942UL, 0xd8ac9c12UL },
    { 0x00100000UL, 0x00000000UL, 0x3ff00000UL, 0x00000001UL },
    { 0x000fffffUL, 0xffffffffUL, 0x3fefffffUL, 0xffffffffUL },
    { 0x7fefffffUL, 0xffffffffUL, 0x3fe00000UL, 0x00000000UL },
    { 0x00000000UL, 0x00000003UL, 0x40000000UL, 0x00000000UL },
    { 0x000fffffUL, 0xffffffffUL, 0x00000000UL, 0x00000003UL },
    { 0xc0590000UL, 0x00000000UL, 0x3fd00000UL, 0x00000000UL },
    { 0x41cdcd65UL, 0x00000000UL, 0xc0b38800UL, 0x00000000UL },
    { 0x3fb99999UL, 0x9999999aUL, 0x3fc99999UL, 0x9999999aUL },
    { 0x40c38800UL, 0x00000000UL, 0x3f1a36e2UL, 0xeb1c432dUL },
    { 0xbfe55555UL, 0x55555555UL, 0x40450000UL, 0x00000000UL }
};

/* Each quotient is stored here so no division is optimised away. */
static volatile double bench_sink;

static void bench_work(void *ctx, t_u32 count)
{
    double a[BENCH_PAIRS];
    double b[BENCH_PAIRS];
    t_u32 i;
    t_u32 k;

    (void)ctx;
    for (k = 0U; k < (t_u32)BENCH_PAIRS; ++k) {
        a[k] = t_f64_from_words(bench_words[k][0], bench_words[k][1]);
        b[k] = t_f64_from_words(bench_words[k][2], bench_words[k][3]);
    }
    for (i = 0U; i < count; ++i) {
        for (k = 0U; k < (t_u32)BENCH_PAIRS; ++k) {
            double d = b[k];
            /* Every divisor is finite and nonzero; the guard states it (Dir
             * 4.15) at the same cost on both sides of the comparison. */
            if (d != 0.0) {
                bench_sink = t_f64_div(a[k], d);
            }
        }
    }
}

int main(void)
{
    enum { SAMPLE_COUNT = 21 };
    static t_u32 samples[SAMPLE_COUNT];
    const t_bench_config config = {
        &bench_work, (t_u32)BENCH_ITERS, (t_u32)4U,
        (t_u32)((t_u32)BENCH_ITERS * (t_u32)BENCH_PAIRS * (t_u32)BENCH_PAIR_BYTES)
    };
    t_bench_result result;

    if (!t_bench_run(&config, NULL, samples, (t_u32)SAMPLE_COUNT, &result)) {
        return 1;
    }
    return t_bench_emit("f64-div", &result) ? 0 : 1;
}
