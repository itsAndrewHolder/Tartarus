/*
 * Interleaved head-to-head tokenizer throughput bench (tooling, not Tier 0).
 * Implementation A (tartarus) and B (upstream) are linked into one process
 * under renamed adapter symbols, parse the same bytes into the same number
 * of native token slots, alternate which goes first every round, and the
 * median per implementation is compared (ratio = upstream / tartarus time).
 * Usage: json_h2h_bench <payload-file> <rounds> <target-bytes> <profile-name>
 */
#include <stdio.h>
#include <stdlib.h>
#include <time.h>

void *a_store(unsigned cap);
void *b_store(unsigned cap);
long a_bench_parse(const unsigned char *p, size_t n, void *store, unsigned cap);
long b_bench_parse(const unsigned char *p, size_t n, void *store, unsigned cap);

static volatile long sink;

static double now_ns(void)
{
    struct timespec ts;
    clock_gettime(CLOCK_MONOTONIC, &ts);
    return (double)ts.tv_sec * 1e9 + (double)ts.tv_nsec;
}

static double run(int which, const unsigned char *buf, size_t n, void *st, unsigned cap,
                  long iters, long want)
{
    long i, r;
    double t0 = now_ns();
    for (i = 0; i < iters; i++) {
        r = which == 0 ? a_bench_parse(buf, n, st, cap) : b_bench_parse(buf, n, st, cap);
        if (r != want) {
            fprintf(stderr, "token count mismatch: %ld != %ld\n", r, want);
            exit(1);
        }
        sink += r;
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
    FILE *f;
    long sz, iters, want;
    unsigned char *buf;
    unsigned cap;
    void *sa, *sb;
    double *ta, *tb, ma, mb;
    int rounds, r;

    if (argc != 5 || (f = fopen(argv[1], "rb")) == NULL) {
        fprintf(stderr, "usage: %s payload rounds target profile\n", argv[0]);
        return 2;
    }
    fseek(f, 0, SEEK_END);
    sz = ftell(f);
    rewind(f);
    buf = malloc((size_t)sz);
    if (buf == NULL || fread(buf, 1, (size_t)sz, f) != (size_t)sz) return 2;
    fclose(f);
    rounds = atoi(argv[2]);
    iters = (long)(strtod(argv[3], NULL) / (double)sz);
    if (iters < 1) iters = 1;
    cap = (unsigned)sz + 1u;
    sa = a_store(cap);
    sb = b_store(cap);
    ta = malloc(sizeof(double) * (size_t)rounds);
    tb = malloc(sizeof(double) * (size_t)rounds);
    if (sa == NULL || sb == NULL || ta == NULL || tb == NULL) return 2;
    want = a_bench_parse(buf, (size_t)sz, sa, cap);
    if (want < 1 || b_bench_parse(buf, (size_t)sz, sb, cap) != want) {
        fprintf(stderr, "payload not accepted identically by both sides\n");
        return 1;
    }
    (void)run(0, buf, (size_t)sz, sa, cap, iters, want);
    (void)run(1, buf, (size_t)sz, sb, cap, iters, want);
    for (r = 0; r < rounds; r++) {
        if (r % 2 == 0) {
            ta[r] = run(0, buf, (size_t)sz, sa, cap, iters, want);
            tb[r] = run(1, buf, (size_t)sz, sb, cap, iters, want);
        } else {
            tb[r] = run(1, buf, (size_t)sz, sb, cap, iters, want);
            ta[r] = run(0, buf, (size_t)sz, sa, cap, iters, want);
        }
    }
    qsort(ta, (size_t)rounds, sizeof(double), cmp);
    qsort(tb, (size_t)rounds, sizeof(double), cmp);
    ma = ta[rounds / 2];
    mb = tb[rounds / 2];
    printf("{\"profile\":\"%s\",\"bytes\":%ld,\"tokens\":%ld,\"rounds\":%d,\"iters\":%ld,"
           "\"tartarus_ns\":%.1f,\"upstream_ns\":%.1f,\"tartarus_mib_s\":%.1f,"
           "\"upstream_mib_s\":%.1f,\"ratio\":%.3f}\n",
           argv[4], sz, want, rounds, iters, ma, mb, (double)sz / ma * 1e9 / 1048576.0,
           (double)sz / mb * 1e9 / 1048576.0, mb / ma);
    return 0;
}
