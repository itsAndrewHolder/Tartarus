/* @tartarus-file version=0.4.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include "tartarus_bench.h"
#include "tartarus.h"
#include "tartarus_cycles.h"
#include "tartarus_rt_asm.h"

enum { T_BENCH_MAX_SAMPLES = 1024, T_BENCH_NAME_MAX = 48, T_BENCH_LINE_MAX = 144 };

static void t_bench_sort(t_u32 samples[], t_u32 count)
{
    t_u32 i;
    t_assert(count <= (t_u32)T_BENCH_MAX_SAMPLES);
    for (i = 1U; i < count; ++i) {
        t_u32 key = samples[i];
        t_u32 j = i;
        while ((j > 0U) && (samples[j - 1U] > key)) {
            samples[j] = samples[j - 1U];
            --j;
        }
        samples[j] = key;
    }
}

typedef struct t_bench_stamp_s {
    t_u32 hi;
    t_u32 lo;
} t_bench_stamp;

static t_bool t_bench_read_once(t_bench_stamp *stamp)
{
    stamp->hi = t_cycles_hi();
    stamp->lo = t_cycles_lo();
    return (stamp->hi == t_cycles_hi()) ? T_TRUE : T_FALSE;
}

static t_bool t_bench_read(t_bench_stamp *stamp)
{
    unsigned int attempt;
    for (attempt = 0U; attempt < 4U; ++attempt) {
        if (t_bench_read_once(stamp) == T_TRUE) {
            return T_TRUE;
        }
    }
    return T_FALSE;
}

static t_bool t_bench_within_period(const t_bench_stamp *start, const t_bench_stamp *end)
{
    if (end->hi == start->hi) {
        return T_TRUE;
    }
    return ((t_wrap_sub_u32(end->hi, start->hi) == 1U) && (end->lo < start->lo)) ? T_TRUE : T_FALSE;
}

static t_bool t_bench_sample(const t_bench_config *config, void *ctx, t_u32 *ticks)
{
    t_bench_stamp start;
    t_bench_stamp end;
    t_assert(ticks != NULL);
    if (!t_bench_read(&start)) {
        return T_FALSE;
    }
    config->work(ctx, config->iterations);
    if ((!t_bench_read(&end)) || (!t_bench_within_period(&start, &end))) {
        return T_FALSE;
    }
    *ticks = t_wrap_sub_u32(end.lo, start.lo);
    return T_TRUE;
}

t_bool t_bench_run(const t_bench_config *config, void *ctx,
                   t_u32 samples[], t_u32 count, t_bench_result *result)
{
    t_u32 i;
    if ((config == NULL) || (samples == NULL) || (result == NULL) ||
        (count == 0U) || (count > (t_u32)T_BENCH_MAX_SAMPLES)) {
        return T_FALSE;
    }
    if ((config->work == NULL) || (config->iterations == 0U) ||
        (config->bytes == 0U) || (config->bytes > (t_u32)429496729UL)) {
        return T_FALSE;
    }
    for (i = 0U; i < config->warmups; ++i) {
        config->work(ctx, config->iterations);
    }
    for (i = 0U; i < count; ++i) {
        if (!t_bench_sample(config, ctx, &samples[i])) {
            return T_FALSE;
        }
    }
    t_bench_sort(samples, count);
    result->median = samples[count / 2U];
    if ((count % 2U) == 0U) {
        t_u32 lower = samples[(count / 2U) - 1U];
        result->median = lower + ((result->median - lower) / 2U);
    }
    result->p95 = samples[count - (count / 20U) - 1U];
    result->bytes = config->bytes;
    t_assert(result->median <= result->p95);
    return (result->median != 0U) ? T_TRUE : T_FALSE;
}

static t_bool t_bench_name_ok(const char *name)
{
    unsigned int i;
    t_assert(name[0] != '\0');
    for (i = 0U; i <= (unsigned int)T_BENCH_NAME_MAX; ++i) {
        char c = name[i];
        if (c == '\0') {
            return T_TRUE;
        }
        if (((c < 'a') || (c > 'z')) && ((c < 'A') || (c > 'Z')) &&
            ((c < '0') || (c > '9')) && (c != '-') && (c != '_') && (c != '.')) {
            return T_FALSE;
        }
    }
    return T_FALSE;
}

static unsigned int t_bench_put_str(char text[], unsigned int pos, const char *s)
{
    unsigned int i = pos;
    unsigned int k = 0U;
    while ((i < (unsigned int)T_BENCH_LINE_MAX) && (s[k] != '\0')) {
        text[i] = s[k];
        ++i;
        ++k;
    }
    return i;
}

static unsigned int t_bench_put_u32(char text[], unsigned int pos, t_u32 value)
{
    char digits[11];
    unsigned int first = 10U;
    t_u32 n = value;
    t_assert(pos < (unsigned int)T_BENCH_LINE_MAX);
    digits[first] = '\0';
    do {
        --first;
        digits[first] = "0123456789"[n % 10U];
        n /= 10U;
    } while ((n != 0U) && (first > 0U));
    return t_bench_put_str(text, pos, &digits[first]);
}

static unsigned int t_bench_put_cpb(char text[], unsigned int pos, t_u32 ticks, t_u32 bytes)
{
    unsigned int digit;
    unsigned int i = t_bench_put_u32(text, pos, ticks / bytes);
    t_u32 remainder = ticks % bytes;
    t_assert(i < (unsigned int)T_BENCH_LINE_MAX - 6U);
    text[i] = '.';
    ++i;
    for (digit = 0U; digit < 6U; ++digit) {
        remainder *= 10U;
        text[i] = "0123456789"[remainder / bytes];
        ++i;
        remainder %= bytes;
    }
    return i;
}

t_bool t_bench_emit(const char *name, const t_bench_result *result)
{
    char text[T_BENCH_LINE_MAX];
    unsigned int n;
    if ((name == NULL) || (result == NULL)) {
        return T_FALSE;
    }
    if ((result->median == 0U) || (result->bytes == 0U) ||
        (result->bytes > (t_u32)429496729UL) || (name[0] == '\0') || (!t_bench_name_ok(name))) {
        return T_FALSE;
    }
    n = t_bench_put_str(text, 0U, "T_BENCH:");
    n = t_bench_put_str(text, n, name);
    n = t_bench_put_str(text, n, " median=");
    n = t_bench_put_u32(text, n, result->median);
    n = t_bench_put_str(text, n, " p95=");
    n = t_bench_put_u32(text, n, result->p95);
    n = t_bench_put_str(text, n, " cpb=");
    n = t_bench_put_cpb(text, n, result->median, result->bytes);
    n = t_bench_put_str(text, n, " bytes=");
    n = t_bench_put_u32(text, n, result->bytes);
    t_assert(n < (unsigned int)T_BENCH_LINE_MAX);
    n = t_bench_put_str(text, n, "\n");
    return (t_rt_write(1, text, (unsigned long)n) == (long)n) ? T_TRUE : T_FALSE;
}
