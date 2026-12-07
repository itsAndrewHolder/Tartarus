/* @tartarus-file version=0.4.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef TARTARUS_BENCH_H
#define TARTARUS_BENCH_H

#include "tartarus_types.h"

#ifdef __cplusplus
extern "C" {
#endif

/* Process n iterations of the benchmark workload using caller-owned context. */
typedef void (*t_bench_work)(void *ctx, t_u32 n);

/* Work for one sample, untimed warmup count, and bytes processed per sample. */
typedef struct t_bench_config_s {
    const t_bench_work work;
    t_u32 iterations;
    t_u32 warmups;
    t_u32 bytes;
} t_bench_config;

/* Median and nearest-rank p95 in lane counter ticks, and bytes per sample. */
typedef struct t_bench_result_s {
    t_u32 median;
    t_u32 p95;
    t_u32 bytes;
} t_bench_result;

/* Run warmups and take count timed samples. A sample must fit in one low-word
 * counter period, including on lanes with a constant high word. The native
 * counter rejects longer or incoherent intervals. Configure bytes from 1
 * through 429496729. Sort samples in place and return T_TRUE on success.
 * samples points to at least count caller-owned entries (1 to 1024).
 * For even counts the median is the midpoint rounded down. A zero median
 * fails the run. Increase the workload to sample at a coarse tick rate. */
t_bool t_bench_run(const t_bench_config *config, void *ctx,
                   t_u32 samples[], t_u32 count, t_bench_result *result);

/* Emit T_BENCH with median, p95, cpb (six decimals) and bytes. name must be
 * 1 to 48 letters, digits, dots, underscores or hyphens. Pass a result
 * from a successful run. Return T_TRUE when the line was written completely. */
t_bool t_bench_emit(const char *name, const t_bench_result *result);

#ifdef __cplusplus
}
#endif

#endif
