/* TestF64SumLanes (CP 6.11): t_f64_sum_lanes against a straightforward
 * reimplementation written from the documented order in t_rtmath.h, over
 * random vectors for every lane width. Host build only (strict C89). */
#include <stdio.h>
#include <string.h>
#include "t_rtmath.h"

void t_assert(t_bool ok)
{
    if (!ok) {
        printf("t_assert failed\n");
    }
}

static unsigned long rng_state = 88172645UL;

static t_u32 rng32(void)
{
    rng_state ^= (rng_state << 13) & 0xFFFFFFFFUL;
    rng_state ^= rng_state >> 17;
    rng_state ^= (rng_state << 5) & 0xFFFFFFFFUL;
    rng_state &= 0xFFFFFFFFUL;
    return (t_u32)rng_state;
}

static double from_words(t_u32 hi, t_u32 lo)
{
    double v;
    unsigned char b[8];
    int i;
    t_u32 probe = 1U;
    int little = (*(unsigned char *)&probe == 1U);
    for (i = 0; i < 4; ++i) {
        b[little ? 4 + i : 3 - i] = (unsigned char)((hi >> (8 * i)) & 0xFFU);
        b[little ? i : 7 - i] = (unsigned char)((lo >> (8 * i)) & 0xFFU);
    }
    memcpy(&v, b, sizeof v);
    return v;
}

/* Every class: a random exponent in a band picked to force cancellation,
 * sometimes a fully random pattern (subnormals, infinities, NaNs). */
static double rand_f64(void)
{
    t_u32 kind = rng32() & 7U;
    t_u32 sign = rng32() & 0x80000000UL;
    t_u32 exp;
    if (kind == 0U) {
        return from_words(rng32(), rng32());
    }
    exp = (kind < 4U) ? (1023U + (rng32() % 60U) - 30U) : (1U + (rng32() % 2045U));
    return from_words(sign | (exp << 20) | (rng32() & 0x000FFFFFUL), rng32());
}

static int is_nan(double v)
{
    return !(v <= v);
}

static int same(double a, double b)
{
    return (is_nan(a) && is_nan(b)) || (memcmp(&a, &b, sizeof a) == 0);
}

static void step(double *s, double *c, double v)
{
    double t = *s + v;
    double as = (*s < 0.0) ? -*s : *s;
    double av = (v < 0.0) ? -v : v;
    *c = *c + ((as >= av) ? ((*s - t) + v) : ((v - t) + *s));
    *s = t;
}

/* Lane by lane: lane j walks x[j], x[j+W], ... (the documented order). */
static double reimpl(const double *x, t_u32 n, t_u32 w)
{
    double s[8];
    double c[8];
    double ts;
    double tc;
    t_u32 j;
    t_u32 i;
    for (j = 0U; j < w; ++j) {
        s[j] = 0.0;
        c[j] = 0.0;
        for (i = j; i < n; i += w) {
            step(&s[j], &c[j], x[i]);
        }
    }
    ts = s[0];
    tc = c[0];
    for (j = 1U; j < w; ++j) {
        step(&ts, &tc, s[j]);
        tc = tc + c[j];
    }
    return ts + tc;
}

int main(void)
{
    static const double cancel[3] = {1.0e16, 1.0, -1.0e16};
    static const t_u32 widths[4] = {1U, 2U, 4U, 8U};
    double x[40];
    unsigned long vectors = 0UL;
    unsigned long diffs = 0UL;
    unsigned long cancel_bad = 0UL;
    long iter;
    int k;

    for (k = 0; k < 4; ++k) {
        double r = t_f64_sum_lanes(cancel, 3U, widths[k]);
        if (!same(r, 1.0) || !same(reimpl(cancel, 3U, widths[k]), 1.0)) {
            ++cancel_bad;
        }
    }
    if (!same(t_f64_sum(cancel, 3U), 1.0)) {
        ++cancel_bad;
    }
    for (iter = 0L; iter < 200000L; ++iter) {
        t_u32 n = rng32() % 41U;
        t_u32 i;
        for (i = 0U; i < n; ++i) {
            x[i] = rand_f64();
        }
        for (k = 0; k < 4; ++k) {
            ++vectors;
            if (!same(t_f64_sum_lanes(x, n, widths[k]), reimpl(x, n, widths[k]))) {
                ++diffs;
            }
        }
        ++vectors;
        if (!same(t_f64_sum(x, n), reimpl(x, n, 4U))) {
            ++diffs;
        }
    }
    printf("cancel_bad=%lu vectors=%lu differences=%lu\n", cancel_bad, vectors, diffs);
    return 0;
}
