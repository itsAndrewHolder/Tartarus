/*
 * Interleaved head-to-head SHA-256 throughput bench (tooling, not Tier 0).
 * Implementation A (tartarus) and B (upstream) are linked into one process
 * under renamed adapter symbols; every round times both, alternating which
 * goes first, and the median per implementation is compared.
 * Usage: sha256_h2h_bench <size-bytes> <rounds> <target-bytes>
 */
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>

void a_digest(const unsigned char *p, size_t n, unsigned char out[32]);
void b_digest(const unsigned char *p, size_t n, unsigned char out[32]);

static volatile unsigned char sink;

static double now_ns(void)
{
    struct timespec ts;
    clock_gettime(CLOCK_MONOTONIC, &ts);
    return (double)ts.tv_sec * 1e9 + (double)ts.tv_nsec;
}

static double run(int which, const unsigned char *buf, size_t n, long iters)
{
    unsigned char d[32];
    long i;
    double t0 = now_ns();
    for (i = 0; i < iters; i++) {
        if (which == 0) {
            a_digest(buf, n, d);
        } else {
            b_digest(buf, n, d);
        }
        sink ^= d[0];
    }
    return (now_ns() - t0) / (double)iters;
}

static int cmp(const void *x, const void *y)
{
    double a = *(const double *)x, b = *(const double *)y;
    return (a > b) - (a < b);
}

int main(int argc, char **argv)
{
    size_t n, i;
    int rounds, r;
    long iters;
    unsigned char *buf;
    double *ta, *tb, ma, mb;

    if (argc != 4) {
        fprintf(stderr, "usage: %s size rounds target\n", argv[0]);
        return 2;
    }
    n = (size_t)strtoul(argv[1], NULL, 10);
    rounds = atoi(argv[2]);
    iters = (long)(strtod(argv[3], NULL) / (double)n);
    if (iters < 1) {
        iters = 1;
    }
    buf = malloc(n);
    ta = malloc(sizeof(double) * (size_t)rounds);
    tb = malloc(sizeof(double) * (size_t)rounds);
    if (buf == NULL || ta == NULL || tb == NULL) {
        return 2;
    }
    for (i = 0; i < n; i++) {
        buf[i] = (unsigned char)((31u * i + 7u) & 255u);
    }
    (void)run(0, buf, n, iters);
    (void)run(1, buf, n, iters);
    for (r = 0; r < rounds; r++) {
        if (r % 2 == 0) {
            ta[r] = run(0, buf, n, iters);
            tb[r] = run(1, buf, n, iters);
        } else {
            tb[r] = run(1, buf, n, iters);
            ta[r] = run(0, buf, n, iters);
        }
    }
    qsort(ta, (size_t)rounds, sizeof(double), cmp);
    qsort(tb, (size_t)rounds, sizeof(double), cmp);
    ma = ta[rounds / 2];
    mb = tb[rounds / 2];
    printf("{\"size\":%lu,\"rounds\":%d,\"iters\":%ld,\"tartarus_ns\":%.1f,"
           "\"upstream_ns\":%.1f,\"tartarus_mib_s\":%.1f,\"upstream_mib_s\":%.1f,"
           "\"ratio\":%.3f}\n",
           (unsigned long)n, rounds, iters, ma, mb,
           (double)n / ma * 1e9 / 1048576.0, (double)n / mb * 1e9 / 1048576.0, mb / ma);
    free(buf);
    free(ta);
    free(tb);
    return 0;
}
