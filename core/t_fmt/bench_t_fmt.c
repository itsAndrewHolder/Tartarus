/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=static compliance=portable */
#include "t_fmt.h"
#include "tartarus_bench.h"

/*
 * Number formatting throughput (CP 7.11): each iteration formats the
 * values of one record line, "id=<u32 dec> delta=<i32 dec> mask=<8 hex
 * digits>", with t_fmt alone (core/t_sb's bench appends the same line to a
 * builder, so the two separate formatting from storage). "bytes" counts
 * output digits, 26 per iteration.
 */

static void bench_digits(void *ctx, t_u32 count)
{
    t_fmt_digits_t dg;
    t_u32 i;
    t_u32 total = 0U;

    (void)ctx;
    for (i = 0U; i < count; ++i) {
        t_u32 id = (t_u32)1000000000UL + (i & 0xFFFFU);
        t_i32 delta = -1000000 - (t_i32)(i & 0xFFU);

        (void)t_fmt_u32_dec(id, &dg);
        total = total + dg.len;
        (void)t_fmt_i32_dec(delta, &dg);
        total = total + dg.len;
        (void)t_fmt_u32_hex(id ^ (t_u32)0xA5A5A5A5UL, 8U, &dg);
        total = total + dg.len;
    }
    t_assert((total == (count * 26U)) ? T_TRUE : T_FALSE);
}

int main(void)
{
    enum { SAMPLE_COUNT = 21 };
    static t_u32 samples[SAMPLE_COUNT];
    const t_bench_config digits_config = {
        &bench_digits, (t_u32)5000UL, (t_u32)4U, (t_u32)(5000UL * 26UL)
    };
    t_bench_result result;
    t_i32 rc = 1;

    if (t_bench_run(&digits_config, NULL, samples, (t_u32)SAMPLE_COUNT, &result)) {
        rc = t_bench_emit("fmt_digits", &result) ? 0 : 1;
    }
    return rc;
}
