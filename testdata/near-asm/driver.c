/* Hosted driver for the CP 8.21f near-assembly experiment. Test data only.
 *
 *   driver check                      diff-exec every implementation against
 *                                     the twin on every input below, and run
 *                                     each SHA-256 compression over the full
 *                                     known-answer vectors; exit 1 on a miss
 *   driver impls <case>               the implementations a case has
 *   driver calls <case>               the calls per batch of each present
 *                                     implementation, calibrated, one line
 *   driver time <case> <round> <slot> <calls>...
 *                                     one implementation's paired round in
 *                                     this process (CP 8.21k: run.sh starts
 *                                     one per round and implementation),
 *                                     after one warm-up round it discards:
 *                                     implementation (round + slot) mod np
 *                                     of the case's np runs 15 batches of
 *                                     its calls, and its sample is the
 *                                     median of the 15 (see pick); prints
 *                                     "U <case> cycles|ticks", "P <case>
 *                                     <impl> <round> <stack offset>", "S
 *                                     <case> <impl> <round> <per call>",
 *                                     "Q <case> <rounds measured again>"
 *                                     (sibling_idle), then, for any
 *                                     implementation but the twin, "R <case>
 *                                     <impl> <calls>" once its whole timed
 *                                     input stream has been replayed beside
 *                                     the twin (exit 1 on a miss)
 *   driver count <case> <impl> <k>    k calls and nothing else, for the
 *                                     instruction counts taken under QEMU
 *
 * The unit is chosen by bound (Andrew's CP 8.21f scope): a working set
 * within the 1 MiB L2 is timed in core cycles, a larger one (copy1048576
 * moves 2 MiB) in TSC ticks with batches 100 times longer, since its time
 * is the memory system's and does not scale with the core clock.
 *
 * Cycles are APERF, the core's actual clock cycles in C0, read with rdpru
 * (AMD Zen 2 and later; the bench host is Zen 4). The first harness
 * converted TSC ticks with a dec/jnz probe taken as one cycle per
 * iteration; that holds only while the SMT sibling is idle: with the
 * sibling busy the probe ran about 2,000,000 APERF cycles per million
 * iterations against 1,000,180 idle, and the converted "cycles" of every
 * routine fell (add8 asm 13.86 to 11.98). "time" first prints
 * "A <APERF cycles of na_spin(1000000)>" and refuses to run when APERF does
 * not read that chain as 0.9 to 2.5 cycles per iteration.
 *
 * Every implementation keeps its own state in a timed case (state_t), so
 * its input stream depends only on the case and its own call count, and
 * "time" ends by replaying each stream call for call beside the twin.
 *
 * Cases: copy<n> (n bytes, src and dst 64-byte aligned), copy<n>u (src at
 * +1, dst at +3 from 64-byte alignment), add8, addmul8, sha.
 */
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

#include "na.h"
#include "tartarus.h"

enum { NA_IMPLS = 9, NA_BATCHES = 15, NA_MAX_COPY = 1048576, NA_GUARD = 64 };

/* The bench core's private L2 (Zen 4: 1 MiB per core). */
static const unsigned long NA_L2_BYTES = 1048576UL;

/* Iterations of the sibling probe (sibling_idle), and the most times one
 * round is measured again before the driver gives up. */
static const t_u32 NA_PROBE = 20000U;
static const int NA_ROUND_TRIES = 200;

/* Minimum ticks per batch: cycles mode, and ticks mode (100 times longer). */
static const double NA_CYCLE_BATCH = 40000.0;
static const double NA_TICK_BATCH = 4000000.0;


typedef void (*copy_fn)(t_u8 *dst, const t_u8 *src, t_u32 n);
typedef t_u32 (*add_fn)(t_u32 *r, const t_u32 *a, const t_u32 *b);
typedef t_u32 (*addmul_fn)(t_u32 *r, const t_u32 *a, t_u32 m);
typedef void (*sha_fn)(t_u32 *state, const t_u8 *block);

static const char *const impl_name[NA_IMPLS] = { "twin", "o3", "v3", "asm", "ni", "proto", "gen", "wrap", "ll" };
static const copy_fn copy_impl[NA_IMPLS] = {
    na_copy_twin, na_copy_o3, na_copy_v3, na_copy_asm, NULL, na_copy_proto, na_copy_gen, NULL, NULL
};
static const add_fn add_impl[NA_IMPLS] = {
    na_add8_twin, na_add8_o3, na_add8_v3, na_add8_asm, NULL, na_add8_proto, na_add8_gen, na_add8_wrap, NULL
};
static const addmul_fn addmul_impl[NA_IMPLS] = {
    na_addmul8_twin, na_addmul8_o3, na_addmul8_v3, na_addmul8_asm, NULL, na_addmul8_proto, na_addmul8_gen,
    na_addmul8_wrap, na_addmul8_ll
};
static const sha_fn sha_impl[NA_IMPLS] = {
    na_sha_twin, na_sha_o3, na_sha_v3, na_sha_asm, na_sha_ni, na_sha_proto, na_sha_gen, NULL, NULL
};

/* The runtime's assertion failure path (include/tartarus_runtime.c), in
 * its own translation unit as in production: report the site and stop. */
void t_assert_fail(t_u32 site)
{
    fprintf(stderr, "TARTARUS_ASSERT site=%08lx\n", (unsigned long)site);
    abort();
}

static t_u32 rng_state = 0x9E3779B9U;
static volatile t_u32 sink;

static t_u32 rng(void)
{
    t_u32 x = rng_state;

    x ^= (x << 13) & 0xFFFFFFFFU;
    x ^= x >> 17;
    x ^= (x << 5) & 0xFFFFFFFFU;
    rng_state = x;
    return x;
}

/* A 64-byte-aligned buffer of n bytes plus guards on both sides. */
static t_u8 *aligned_buffer(t_u32 n)
{
    t_u8 *raw = (t_u8 *)malloc((size_t)n + (3U * (size_t)NA_GUARD));
    unsigned long skew;

    if (raw == NULL) {
        fputs("driver: out of memory\n", stderr);
        exit(2);
    }
    skew = (unsigned long)(raw + NA_GUARD) & 63UL;
    return raw + NA_GUARD + ((64UL - skew) & 63UL);
}

static double ticks_now(void)
{
    t_u32 hi;
    t_u32 lo;

    do {
        hi = na_tsc_hi();
        lo = na_tsc_lo();
    } while (hi != na_tsc_hi());
    return ((double)hi * 4294967296.0) + (double)lo;
}

/* ---- check ---- */

static int failures;
static long cases;

static void fail(const char *what, const char *impl, long detail)
{
    if (failures < 20) {
        printf("FAIL %s %s %ld\n", what, impl, detail);
    }
    ++failures;
}

static void check_copy_one(t_u32 n, t_u32 soff, t_u32 doff, t_u8 *src, t_u8 *ref, t_u8 *out)
{
    t_u32 i;
    int k;

    for (i = 0U; i < (n + 32U); ++i) {
        src[i] = (t_u8)(rng() & 0xFFU);
    }
    memset(ref - NA_GUARD, 0xA5, (size_t)n + 32U + (2U * NA_GUARD));
    na_copy_twin(ref + doff, src + soff, n);
    for (k = 1; k < NA_IMPLS; ++k) {
        if (copy_impl[k] == NULL) {
            continue;
        }
        memset(out - NA_GUARD, 0xA5, (size_t)n + 32U + (2U * NA_GUARD));
        copy_impl[k](out + doff, src + soff, n);
        if (memcmp(out - NA_GUARD, ref - NA_GUARD, (size_t)n + 32U + (2U * NA_GUARD)) != 0) {
            fail("copy", impl_name[k], (long)n * 10000L + (long)soff * 100L + (long)doff);
        }
        ++cases;
    }
}

static void check_copy(void)
{
    static const t_u32 big[] = { 511U, 512U, 513U, 1000U, 2047U, 2048U, 2049U, 4095U, 4096U, 4097U,
                                 65539U, 1048576U - 32U, 1048576U };
    static const t_u32 offs[][2] = { { 0U, 0U }, { 1U, 3U }, { 7U, 0U }, { 0U, 13U } };
    t_u8 *src = aligned_buffer(NA_MAX_COPY + 32U);
    t_u8 *ref = aligned_buffer(NA_MAX_COPY + 32U);
    t_u8 *out = aligned_buffer(NA_MAX_COPY + 32U);
    t_u32 n;
    t_u32 o;
    t_u32 b;

    for (o = 0U; o < 4U; ++o) {
        for (n = 0U; n <= 320U; ++n) {
            check_copy_one(n, offs[o][0], offs[o][1], src, ref, out);
        }
        for (b = 0U; b < (sizeof big / sizeof big[0]); ++b) {
            check_copy_one(big[b], offs[o][0], offs[o][1], src, ref, out);
        }
    }
}

static void limbs_fill(t_u32 *x, int pattern)
{
    int i;

    for (i = 0; i < 8; ++i) {
        switch (pattern) {
        case 0: x[i] = 0U; break;
        case 1: x[i] = 0xFFFFFFFFU; break;
        case 2: x[i] = (i & 1) ? 0xFFFFFFFFU : 0U; break;
        case 3: x[i] = (i == 0) ? 1U : 0U; break;
        default: x[i] = rng(); break;
        }
    }
}

static void check_bignum(void)
{
    static const t_u32 ms[] = { 0U, 1U, 2U, 0xFFFFFFFFU, 0x80000000U, 0x7FFFFFFFU, 0x10001U };
    t_u32 a[8];
    t_u32 b[8];
    t_u32 r0[8];
    t_u32 ref[8];
    t_u32 out[8];
    int pa;
    int pb;
    int k;
    int rep;

    for (rep = 0; rep < 4000; ++rep) {
        pa = (rep < 25) ? (rep % 5) : 4;
        pb = (rep < 25) ? (rep / 5) : 4;
        limbs_fill(a, pa);
        limbs_fill(b, pb);
        {
            t_u32 cref = na_add8_twin(ref, a, b);

            for (k = 1; k < NA_IMPLS; ++k) {
                t_u32 c;

                if (add_impl[k] == NULL) {
                    continue;
                }
                c = add_impl[k](out, a, b);

                if ((c != cref) || (memcmp(out, ref, sizeof ref) != 0)) {
                    fail("add8", impl_name[k], rep);
                }
                ++cases;
            }
        }
        {
            t_u32 m = (rep < 175) ? ms[rep % 7] : rng();
            t_u32 cref;

            limbs_fill(r0, (rep < 175) ? ((rep / 7) % 5) : 4);
            memcpy(ref, r0, sizeof ref);
            cref = na_addmul8_twin(ref, a, m);
            for (k = 1; k < NA_IMPLS; ++k) {
                t_u32 c;

                if (addmul_impl[k] == NULL) {
                    continue;
                }
                memcpy(out, r0, sizeof out);
                c = addmul_impl[k](out, a, m);
                if ((c != cref) || (memcmp(out, ref, sizeof ref) != 0)) {
                    fail("addmul8", impl_name[k], rep);
                }
                ++cases;
            }
        }
    }
}

static const t_u32 sha_iv[8] = {
    0x6A09E667U, 0xBB67AE85U, 0x3C6EF372U, 0xA54FF53AU, 0x510E527FU, 0x9B05688CU, 0x1F83D9ABU, 0x5BE0CD19U
};

/* SHA-256 of msg[0..len) through one compression function, as hex. */
static void sha_hex(sha_fn f, const t_u8 *msg, unsigned long len, char *hex)
{
    t_u32 st[8];
    t_u8 blk[64];
    unsigned long off = 0UL;
    unsigned long rest;
    double bits = (double)len * 8.0;
    int i;

    memcpy(st, sha_iv, sizeof st);
    while ((len - off) >= 64UL) {
        f(st, msg + off);
        off += 64UL;
    }
    rest = len - off;
    memset(blk, 0, sizeof blk);
    memcpy(blk, msg + off, (size_t)rest);
    blk[rest] = 0x80U;
    if (rest >= 56UL) {
        f(st, blk);
        memset(blk, 0, sizeof blk);
    }
    for (i = 7; i >= 0; --i) {
        double q = bits / 256.0;
        double whole = (double)(unsigned long)q;

        blk[56 + i] = (t_u8)(unsigned)(bits - (whole * 256.0));
        bits = whole;
    }
    f(st, blk);
    for (i = 0; i < 8; ++i) {
        sprintf(hex + (8 * i), "%08x", (unsigned)st[i]);
    }
}

typedef struct vec_s {
    const char *text;   /* NULL: generated message */
    unsigned long len;
    int kind;           /* 0 text, 1 "a" repeated, 2 pattern P */
    const char *hex;
} vec_t;

static const vec_t sha_vectors[] = {
    { "", 0UL, 0, "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855" },
    { "abc", 3UL, 0, "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" },
    { "abcdbcdecdefdefgefghfghighijhijkijkljklmklmnlmnomnopnopq", 56UL, 0,
      "248d6a61d20638b8e5c026930c3e6039a33ce45964ff2167f6ecedd419db06c1" },
    { "abcdefghbcdefghicdefghijdefghijkefghijklfghijklmghijklmnhijklmnoijklmnopjklmnopqklmnopqrlmnopqrsmnopqrstnopqrstu",
      112UL, 0, "cf5b16a778af8380036ce59e7b0492370b249b11e8f07a51afac45037afee9d1" },
    { NULL, 1000UL, 1, "41edece42d63e8d9bf515a9ba6932e1c20cbc9f5a5d134645adb5db1b9737ea3" },
    { NULL, 1000000UL, 1, "cdc76e5c9914fb9281a1c7e284d73e67f1809a48a497200e046d39ccc7112cd0" },
    { NULL, 1UL, 2, "ca358758f6d27e6cf45272937977a748fd88391db679ceda7dc7bf1f005ee879" },
    { NULL, 55UL, 2, "8aa994584139d128848eeebc4e815639ba5ab6e6e39574195a63ac4f14f7c43b" },
    { NULL, 56UL, 2, "ad574708f75c044c9b85de64cb568ee7711ff4f36448c6242f053ba8f6cc2b63" },
    { NULL, 63UL, 2, "280ed3e8ff1df845b2e7dfe6ac6cee817bef20e783cc65abc41b818b4d2fe076" },
    { NULL, 64UL, 2, "c6ab9724ade5b6a7a1edfffb12f3aa9181351355af8fd08c919952ad211339dd" },
    { NULL, 65UL, 2, "788367c73c7ddf4c53f65e68cc0d943e6227ab55b0e78ba63ace822b1c6301c0" },
    { NULL, 119UL, 2, "3d610547d68216dedf7435a4fb6260353911f6b3fd3f18805ddb8be285d726fe" },
    { NULL, 120UL, 2, "1f80156a804cb7862ad113e8200e9d74499723e7c7854d5f48776d3148e09656" },
    { NULL, 127UL, 2, "192409cd280e14b743642ad1343fbd3e82d9305de72c078117745a679210cc3d" },
    { NULL, 128UL, 2, "cc548ca2dec1f6fe4f58b2e27aa9c7521607df1130d140b55a4dad0665302356" },
    { NULL, 200UL, 2, "44cae5223d431caed4a9e32271d6abf17c3f2f4abac45fcdb48a99fcc6072a09" }
};

static void check_sha(void)
{
    t_u8 *msg = (t_u8 *)malloc(1000000UL);
    char hex[65];
    size_t v;
    unsigned long i;
    int k;

    if (msg == NULL) {
        exit(2);
    }
    for (v = 0U; v < (sizeof sha_vectors / sizeof sha_vectors[0]); ++v) {
        const vec_t *t = &sha_vectors[v];

        for (i = 0UL; i < t->len; ++i) {
            switch (t->kind) {
            case 0: msg[i] = (t_u8)t->text[i]; break;
            case 1: msg[i] = (t_u8)'a'; break;
            default: msg[i] = (t_u8)(((31UL * i) + 7UL) & 0xFFUL); break;
            }
        }
        for (k = 0; k < NA_IMPLS; ++k) {
            if (sha_impl[k] == NULL) {
                continue;
            }
            sha_hex(sha_impl[k], msg, t->len, hex);
            if (strcmp(hex, t->hex) != 0) {
                fail("sha-vector", impl_name[k], (long)v);
            }
            ++cases;
        }
    }
    for (v = 0U; v < 2000U; ++v) {
        t_u32 st0[8];
        t_u32 ref[8];
        t_u32 out[8];
        t_u8 blk[64];

        for (k = 0; k < 8; ++k) {
            st0[k] = rng();
        }
        for (k = 0; k < 64; ++k) {
            blk[k] = (t_u8)(rng() & 0xFFU);
        }
        memcpy(ref, st0, sizeof ref);
        na_sha_twin(ref, blk);
        for (k = 1; k < NA_IMPLS; ++k) {
            if (sha_impl[k] == NULL) {
                continue;
            }
            memcpy(out, st0, sizeof out);
            sha_impl[k](out, blk);
            if (memcmp(out, ref, sizeof ref) != 0) {
                fail("sha-block", impl_name[k], (long)v);
            }
            ++cases;
        }
    }
    free(msg);
}

/* ---- time, replay and count ---- */

typedef struct work_s {
    int kind;           /* 0 copy, 1 add8, 2 addmul8, 3 sha */
    t_u32 n;
    t_u32 soff;         /* copy<n>u: src at +1 and dst at +3 */
    t_u32 doff;
    t_u8 *src;
    t_u32 a[8];
    t_u32 b[8];
    t_u32 r0[8];
    t_u32 m;
    t_u32 st0[8];
    t_u8 blk[64];
} work_t;

/* One implementation's own state in a timed case: its input stream is a
 * function of the case and its own call count alone. */
typedef struct state_s {
    t_u8 *dst;
    t_u32 r[8];
    t_u32 st[8];
    t_u32 ret;          /* the last call's return value */
    unsigned long calls;
} state_t;

static int present(int kind, int k)
{
    switch (kind) {
    case 0: return copy_impl[k] != NULL;
    case 1: return add_impl[k] != NULL;
    case 2: return addmul_impl[k] != NULL;
    default: return sha_impl[k] != NULL;
    }
}

static void work_init(work_t *w, const char *name)
{
    t_u32 i;

    memset(w, 0, sizeof *w);
    if (strncmp(name, "copy", 4) == 0) {
        char *end = NULL;

        w->kind = 0;
        w->n = (t_u32)strtoul(name + 4, &end, 10);
        if ((end == name + 4) || (w->n > (t_u32)NA_MAX_COPY)) {
            fprintf(stderr, "driver: bad case %s\n", name);
            exit(2);
        }
        if (strcmp(end, "u") == 0) {
            w->soff = 1U;
            w->doff = 3U;
        } else if (*end != '\0') {
            fprintf(stderr, "driver: bad case %s\n", name);
            exit(2);
        }
        w->src = aligned_buffer(w->n + 64U);
        for (i = 0U; i < w->n; ++i) {
            w->src[w->soff + i] = (t_u8)(rng() & 0xFFU);
        }
    } else if (strcmp(name, "add8") == 0) {
        w->kind = 1;
    } else if (strcmp(name, "addmul8") == 0) {
        w->kind = 2;
    } else if (strcmp(name, "sha") == 0) {
        w->kind = 3;
    } else {
        fprintf(stderr, "driver: unknown case %s\n", name);
        exit(2);
    }
    for (i = 0U; i < 8U; ++i) {
        w->a[i] = rng();
        w->b[i] = rng();
        w->r0[i] = rng();
        w->st0[i] = sha_iv[i];
    }
    w->m = rng();
    for (i = 0U; i < 64U; ++i) {
        w->blk[i] = (t_u8)(rng() & 0xFFU);
    }
}

/* Bytes of the destination region a copy state compares: the copy and a
 * guard on each side. */
static size_t dst_span(const work_t *w)
{
    return (size_t)w->n + 64U + (2U * (size_t)NA_GUARD);
}

static void state_init(state_t *s, const work_t *w)
{
    memset(s, 0, sizeof *s);
    if (w->kind == 0) {
        s->dst = aligned_buffer(w->n + 64U);
        memset(s->dst - NA_GUARD, 0xA5, dst_span(w));
    }
    memcpy(s->r, w->r0, sizeof s->r);
    memcpy(s->st, w->st0, sizeof s->st);
}

static void work_run(const work_t *w, state_t *s, int impl, unsigned long calls)
{
    unsigned long i;
    t_u32 acc = 0U;

    switch (w->kind) {
    case 0:
        for (i = 0UL; i < calls; ++i) {
            copy_impl[impl](s->dst + w->doff, w->src + w->soff, w->n);
        }
        acc = (w->n != 0U) ? s->dst[w->doff + w->n - 1U] : 0U;
        break;
    case 1:
        for (i = 0UL; i < calls; ++i) {
            acc = add_impl[impl](s->r, w->a, w->b);
        }
        break;
    case 2:
        for (i = 0UL; i < calls; ++i) {
            acc = addmul_impl[impl](s->r, w->a, w->m);
        }
        break;
    default:
        for (i = 0UL; i < calls; ++i) {
            sha_impl[impl](s->st, w->blk);
        }
        acc = s->st[0];
        break;
    }
    s->ret = acc;
    s->calls += calls;
    sink = acc;
}

/* Replays implementation k's whole timed input stream beside the twin's:
 * the same initial state and the same number of calls, compared after
 * every call (return value, state, and for a copy the destination with its
 * guards). Exits 1 on the first difference. */
static void replay(const work_t *w, int k, unsigned long calls, const char *name)
{
    state_t t;
    state_t s;
    unsigned long i;

    state_init(&t, w);
    state_init(&s, w);
    for (i = 0UL; i < calls; ++i) {
        int same;

        work_run(w, &t, 0, 1UL);
        work_run(w, &s, k, 1UL);
        same = (t.ret == s.ret) && (memcmp(t.r, s.r, sizeof t.r) == 0) && (memcmp(t.st, s.st, sizeof t.st) == 0);
        if (same && (w->kind == 0)) {
            same = memcmp(t.dst - NA_GUARD, s.dst - NA_GUARD, dst_span(w)) == 0;
        }
        if (!same) {
            printf("FAIL replay %s %s %lu\n", name, impl_name[k], i);
            exit(1);
        }
    }
    printf("R %s %s %lu\n", name, impl_name[k], calls);
}

/* Core cycles of one batch (APERF). Batches are calibrated to about 40000
 * TSC ticks (calibrate), some 50000 core cycles at boost; the low words'
 * difference is exact for any batch under 2^32 cycles (about 0.9 s at
 * 5 GHz), which only a batch descheduled for most of a second could pass. */
static double batch_cycles(const work_t *w, state_t *s, int impl, unsigned long calls)
{
    t_u32 a0 = na_aperf_lo();
    t_u32 a1;

    work_run(w, s, impl, calls);
    a1 = na_aperf_lo();
    return (double)(t_u32)(a1 - a0);
}

/* 1 when the SMT sibling stayed idle through a short probe: the dependent
 * chain of na_spin runs one APERF cycle per iteration only then (two with
 * the sibling busy, aperf_check). */
static int sibling_idle(void)
{
    t_u32 a0 = na_aperf_lo();
    t_u32 c;

    na_spin(NA_PROBE);
    c = na_aperf_lo() - a0;
    return (double)c <= ((double)NA_PROBE * 1.01);
}

/* APERF cycles of na_spin(1000000), the dependent chain of one cycle per
 * iteration on an idle core; exits when APERF cannot be what it claims. A
 * reading above the bound is taken again, at most three reads in all (CP
 * 8.21k): APERF counts the core's cycles while an interrupt or another task
 * runs on it, so one read can be too high on a working clock, never too low
 * (CP 8.21k saw 8,742,797 once in about 6,900 processes). A broken clock
 * misreads every time; the bounds are unchanged. */
static double aperf_check(void)
{
    double c = 0.0;
    int i;

    for (i = 0; i < 3; ++i) {
        t_u32 a0 = na_aperf_lo();

        na_spin(1000000U);
        c = (double)(t_u32)(na_aperf_lo() - a0);
        if (c < 900000.0) {
            break;
        }
        if (c <= 2500000.0) {
            return c;
        }
    }
    fprintf(stderr, "driver: APERF read %.0f cycles for 1000000 dependent iterations (read %d of 3)\n", c, i + (i < 3));
    exit(3);
    return c;
}

/* TSC ticks of one batch (ticks mode). */
static double batch_ticks(const work_t *w, state_t *s, int impl, unsigned long calls)
{
    double t0 = ticks_now();

    work_run(w, s, impl, calls);
    return ticks_now() - t0;
}

/* Calls per batch so one batch takes at least min_ticks. */
static unsigned long calibrate(const work_t *w, state_t *s, int impl, double min_ticks)
{
    unsigned long calls = 1UL;

    for (;;) {
        double t0 = ticks_now();
        double dt;

        work_run(w, s, impl, calls);
        dt = ticks_now() - t0;
        if ((dt >= min_ticks) || (calls >= 1048576UL)) {
            return calls;
        }
        calls *= 2UL;
    }
}

static int find_impl(const char *name)
{
    int k;

    for (k = 0; k < NA_IMPLS; ++k) {
        if (strcmp(name, impl_name[k]) == 0) {
            return k;
        }
    }
    fprintf(stderr, "driver: unknown implementation %s\n", name);
    exit(2);
    return 0;
}

/* The sample of one round: the median of its batches. Not the minimum:
 * these routines have rare fast states (copy0 asm ran 7.7 cycles in one
 * batch, 10.9 in all others), and a minimum over many batches chases them,
 * which put 13 of 43 sample sets above the A/A ceiling in a trial of the
 * first harness against 0 of 43 for the median (CP 8.21f). */
static double pick(double *v, int n)
{
    int i;
    int j;

    for (i = 1; i < n; ++i) {
        double x = v[i];

        for (j = i; (j > 0) && (v[j - 1] > x); --j) {
            v[j] = v[j - 1];
        }
        v[j] = x;
    }
    return v[n / 2];
}

/* "driver calls <case>": the calls per batch of every implementation the
 * case has, in table order, on one line; each calibrated (calibrate) after
 * one untimed call. run.sh runs it once per case and passes the line to
 * every "time" process, so all of a case's processes time the same batches. */
static int calls_case(const char *name)
{
    static state_t st[NA_IMPLS];
    work_t w;
    double min_ticks;
    int first = 1;
    int j;

    work_init(&w, name);
    min_ticks = ((w.kind == 0) && ((2UL * (unsigned long)w.n) > NA_L2_BYTES)) ? NA_TICK_BATCH : NA_CYCLE_BATCH;
    for (j = 0; j < NA_IMPLS; ++j) {
        if (present(w.kind, j)) {
            state_init(&st[j], &w);
            work_run(&w, &st[j], j, 1UL);
            printf("%s%lu", first ? "" : " ", calibrate(&w, &st[j], j, min_ticks));
            first = 0;
        }
    }
    printf("\n");
    return 0;
}

/* "driver time <case> <round> <slot> <calls>...": one implementation's
 * round of the case, in a process of its own (CP 8.21k). run.sh starts one
 * process per round and implementation, so the rounds sample as many memory
 * layouts (the stack's offset in its page changes with every process), and
 * a regime that lasts a process's whole life shows in the A/A spread instead
 * of deciding a verdict. One implementation per process: in a fresh process
 * the implementation that runs first reads about 3 cycles a call faster for
 * the process's whole life (the first-runner effect, CP 8.21k), so each
 * implementation is always its process's first and only runner (Andrew,
 * 2026-12-17). The process times implementation order[(round + slot) % np]
 * of the case's np present ones (table order), so run.sh's slots 0..np-1 of
 * a round run them in an order rotated by the round. It first runs one
 * warm-up round, timed exactly like the measured one and discarded. */
static int time_case(const char *name, int round, int slot, int ncalls, char **callv)
{
    static state_t st;
    work_t w;
    unsigned long calls[NA_IMPLS];
    int order[NA_IMPLS];
    int np = 0;
    int redone = 0;
    int ticks;
    int pass;
    int j;
    int k;
    char probe = 0;

    work_init(&w, name);
    for (j = 0; j < NA_IMPLS; ++j) {
        if (present(w.kind, j)) {
            order[np] = j;
            ++np;
        }
    }
    if ((ncalls != np) || (round < 0) || (slot < 0) || (slot >= np)) {
        fprintf(stderr, "driver: %s: want a round >= 0, a slot below %d and %d calls-per-batch counts (driver calls), got %d\n",
                name, np, np, ncalls);
        exit(2);
    }
    for (j = 0; j < np; ++j) {
        char *end = NULL;

        k = order[j];
        calls[k] = ((callv[j][0] >= '0') && (callv[j][0] <= '9')) ? strtoul(callv[j], &end, 10) : 0UL;
        if ((end == NULL) || (*end != '\0') || (calls[k] == 0UL) || (calls[k] > 1048576UL)) {
            fprintf(stderr, "driver: %s %s: bad calls per batch %s\n", name, impl_name[k], callv[j]);
            exit(2);
        }
    }
    k = order[(round + slot) % np];
    ticks = (w.kind == 0) && ((2UL * (unsigned long)w.n) > NA_L2_BYTES);
    printf("A %s %.0f\n", name, aperf_check());
    printf("U %s %s\n", name, ticks ? "ticks" : "cycles");
    /* This process's layout: the offset of a local in its stack page (every
     * frame of the timed calls sits at a fixed distance from it). */
    printf("P %s %s %d %lu\n", name, impl_name[k], round, (unsigned long)&probe & 4095UL);
    state_init(&st, &w);
    work_run(&w, &st, k, 1UL);
    for (pass = 0; pass < 2; ++pass) {
        double v[NA_BATCHES];
        int s;
        int tries;

        /* A round counts only when every sibling probe in it (one before
         * it, one after each batch) found the SMT sibling idle, the
         * condition single-thread code is measured under; else it is
         * measured again. Pass 0 is the warm-up round. */
        for (tries = 0;; ++tries) {
            double t0 = ticks_now();
            double until;
            int clean = sibling_idle();

            work_run(&w, &st, k, calls[k]);
            for (s = 0; s < NA_BATCHES; ++s) {
                v[s] = ticks ? batch_ticks(&w, &st, k, calls[k]) : batch_cycles(&w, &st, k, calls[k]);
                clean = sibling_idle() && clean;
            }
            if (clean) {
                break;
            }
            if (tries == NA_ROUND_TRIES) {
                fprintf(stderr, "driver: %s %s round %d (%s): SMT sibling busy in %d tries\n", name, impl_name[k], round,
                        (pass == 0) ? "warm-up" : "measured", tries + 1);
                exit(3);
            }
            if (pass == 1) {
                ++redone;
            }
            /* Same patience as when one try timed every implementation (CP
             * 8.21f): after a busy try, wait as long as the other np - 1
             * implementations' batches would have taken, so NA_ROUND_TRIES
             * tries still span as much time. Nothing is timed meanwhile. */
            until = ticks_now() + ((ticks_now() - t0) * (double)(np - 1));
            while (ticks_now() < until) {
                na_spin(1000U);
            }
        }
        if (pass == 1) {
            printf("S %s %s %d %.3f\n", name, impl_name[k], round, pick(v, NA_BATCHES) / (double)calls[k]);
        }
    }
    printf("Q %s %d\n", name, redone);
    fflush(stdout);
    /* The twin is order[0]: every other implementation's whole input stream,
     * warm-up and redone rounds included, is replayed beside it. */
    if (k != order[0]) {
        replay(&w, k, st.calls, name);
    }
    return 0;
}

int main(int argc, char **argv)
{
    if ((argc == 2) && (strcmp(argv[1], "check") == 0)) {
        check_copy();
        check_bignum();
        check_sha();
        if (failures != 0) {
            printf("CHECK fail %d of %ld\n", failures, cases);
            return 1;
        }
        printf("CHECK ok %ld\n", cases);
        return 0;
    }
    if ((argc == 3) && (strcmp(argv[1], "impls") == 0)) {
        work_t w;
        int k;

        work_init(&w, argv[2]);
        for (k = 0; k < NA_IMPLS; ++k) {
            if (present(w.kind, k)) {
                printf("%s%s", (k == 0) ? "" : " ", impl_name[k]);
            }
        }
        printf("\n");
        return 0;
    }
    if ((argc == 3) && (strcmp(argv[1], "calls") == 0)) {
        return calls_case(argv[2]);
    }
    if ((argc >= 6) && (strcmp(argv[1], "time") == 0)) {
        return time_case(argv[2], atoi(argv[3]), atoi(argv[4]), argc - 5, argv + 5);
    }
    if ((argc == 5) && (strcmp(argv[1], "count") == 0)) {
        work_t w;
        state_t s;
        int k = find_impl(argv[3]);

        work_init(&w, argv[2]);
        if (!present(w.kind, k)) {
            fprintf(stderr, "driver: %s has no %s\n", argv[2], argv[3]);
            return 2;
        }
        state_init(&s, &w);
        work_run(&w, &s, k, strtoul(argv[4], NULL, 10));
        return 0;
    }
    fputs("usage: driver check | impls <case> | calls <case> | time <case> <round> <slot> <calls>... | count <case> <impl> <calls>\n", stderr);
    return 2;
}
