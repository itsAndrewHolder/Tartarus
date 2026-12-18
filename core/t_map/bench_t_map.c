/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_map.h"
#include "t_map_u32.h"
#include "tartarus_bench.h"

/* CP 7.18: the byte-key map calls take one t_bytes_t key view. */
static t_bytes_t map_view(const t_u8 *ptr, t_u32 len)
{
    t_bytes_t v;

    v.ptr = ptr;
    v.len = len;
    return v;
}

/*
 * Map lookups against a naive linear scan (CP 7.8). Each workload holds n
 * keys (n = 1 or n = 16, the reference instances' capacity) and one
 * iteration looks every key up BENCH_ROUNDS times (64 lookups at n = 16, so
 * a 16-key sample runs 313 iterations, a 1-key sample 5000). A hash lookup's
 * probe does not lengthen with n while a scan's does, so "map_u32_n1" against
 * "map_u32_n16" and "scan_u32_n1" against "scan_u32_n16" record how each
 * cost per lookup grows. At this capacity every map access pins and unpins
 * its page through t_page, which costs more than scanning 16 keys, so the
 * scan is faster in absolute terms here (where the map overtakes it needs a
 * larger instance and is not measured here).
 * "map_bytes_n16" and "scan_bytes_n16" repeat the full case with 12-byte
 * identifier keys that share an 8-byte prefix. "bytes" counts lookups.
 */

/* Lookups of each key per iteration. */
enum { BENCH_ROUNDS = 4 };

/* Keys in the full workloads (the reference instances' capacity) and the byte key length. */
enum { BENCH_FULL = 16, BENCH_KLEN = 12 };

/* Byte keys "zeus_id_" plus a four-letter suffix, filled once by bench_keys. */
static t_u8 bench_bkey[BENCH_FULL][BENCH_KLEN];

static void bench_keys(void)
{
    static const t_u8 prefix[8] = {0x7AU, 0x65U, 0x75U, 0x73U, 0x5FU, 0x69U, 0x64U, 0x5FU};
    t_u32 i;
    t_u32 j;

    for (i = 0U; i < (t_u32)BENCH_FULL; ++i) {
        for (j = 0U; j < 8U; ++j) {
            bench_bkey[i][j] = prefix[j];
        }
        for (j = 8U; j < (t_u32)BENCH_KLEN; ++j) {
            bench_bkey[i][j] = (t_u8)(0x61U + ((i + (j * 5U)) % 26U));
        }
    }
    t_assert((bench_bkey[1][8] != bench_bkey[0][8]) ? T_TRUE : T_FALSE);
}

/* The t_u32 key of key number k (spread over the whole word). */
static t_u32 bench_key(t_u32 k)
{
    return t_wrap_mul_u32(k, (t_u32)2654435761UL);
}

/* T_TRUE when byte keys a and b are equal. */
static t_bool bench_same(const t_u8 *a, const t_u8 *b)
{
    t_bool same = T_TRUE;
    t_u32 j;

    for (j = 0U; j < (t_u32)BENCH_KLEN; ++j) {
        if (a[j] != b[j]) {
            same = T_FALSE;
        }
    }
    return same;
}

/* ctx points at the key count n of the workload. */
static void bench_map_u32(void *ctx, t_u32 count)
{
    static t_map_u32_t m;
    static t_page_space_t sp;
    static t_page_entry_t table[T_MAP_U32_PAGES];
    t_u32 n = *(const t_u32 *)ctx;
    t_u32 np = (t_u32)T_MAP_U32_PAGES;
    t_u32 x = 0U;
    t_u32 i;
    t_u32 k;
    t_u32 ok = 0U;

    t_assert((t_page_space_init(&sp, np, table, np,
                                &T_PAGE_OPS_NONE) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_map_u32_init(&m, &sp) == T_MAP_U32_OK) ? T_TRUE : T_FALSE);
    for (k = 0U; k < n; ++k) {
        t_assert((t_map_u32_put(&m, bench_key(k), &k) == T_MAP_U32_OK) ? T_TRUE : T_FALSE);
    }
    for (i = 0U; i < count; ++i) {
        for (k = 0U; k < (n * (t_u32)BENCH_ROUNDS); ++k) {
            ok += (t_map_u32_get(&m, bench_key(k % n), &x) == T_MAP_U32_OK) ? 1U : 0U;
        }
        t_assert((ok == (n * (t_u32)BENCH_ROUNDS)) ? T_TRUE : T_FALSE);
        ok = 0U;
    }
}

/* The same lookups as a linear scan over a key array. */
static void bench_scan_u32(void *ctx, t_u32 count)
{
    static t_u32 keys[BENCH_FULL];
    static t_u32 vals[BENCH_FULL];
    t_u32 n = *(const t_u32 *)ctx;
    t_u32 x = 0U;
    t_u32 i;
    t_u32 k;
    t_u32 j;
    t_u32 ok = 0U;

    for (k = 0U; k < n; ++k) {
        keys[k] = bench_key(k);
        vals[k] = k;
    }
    for (i = 0U; i < count; ++i) {
        for (k = 0U; k < (n * (t_u32)BENCH_ROUNDS); ++k) {
            t_u32 want = bench_key(k % n);
            t_bool hit = T_FALSE;

            for (j = 0U; (j < n) && (hit == T_FALSE); ++j) {
                if (keys[j] == want) {
                    x = vals[j];
                    hit = T_TRUE;
                }
            }
            ok += (hit == T_TRUE) ? 1U : 0U;
        }
        t_assert((ok == (n * (t_u32)BENCH_ROUNDS)) ? T_TRUE : T_FALSE);
        ok = 0U;
    }
    t_assert((x < (t_u32)BENCH_FULL) ? T_TRUE : T_FALSE);
}

/* BENCH_FULL byte keys in the map, every one looked up BENCH_ROUNDS times. */
static void bench_map_bytes(void *ctx, t_u32 count)
{
    static t_map_t m;
    static t_page_space_t sp;
    static t_page_entry_t table[T_MAP_PAGES];
    t_u32 np = (t_u32)T_MAP_PAGES;
    t_u32 x = 0U;
    t_u32 i;
    t_u32 k;
    t_u32 ok = 0U;

    (void)ctx;
    t_assert((t_page_space_init(&sp, np, table, np,
                                &T_PAGE_OPS_NONE) == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_map_init(&m, &sp) == T_MAP_OK) ? T_TRUE : T_FALSE);
    for (k = 0U; k < (t_u32)BENCH_FULL; ++k) {
        t_assert((t_map_put(&m, map_view(bench_bkey[k], (t_u32)BENCH_KLEN),
                            &k) == T_MAP_OK) ? T_TRUE : T_FALSE);
    }
    for (i = 0U; i < count; ++i) {
        for (k = 0U; k < ((t_u32)BENCH_FULL * (t_u32)BENCH_ROUNDS); ++k) {
            const t_u8 *key = bench_bkey[k % (t_u32)BENCH_FULL];

            ok += (t_map_get(&m, map_view(key, (t_u32)BENCH_KLEN), &x) == T_MAP_OK) ? 1U : 0U;
        }
        t_assert((ok == ((t_u32)BENCH_FULL * (t_u32)BENCH_ROUNDS)) ? T_TRUE : T_FALSE);
        ok = 0U;
    }
}

/* The same lookups as a linear scan comparing whole keys. */
static void bench_scan_bytes(void *ctx, t_u32 count)
{
    t_u32 x = 0U;
    t_u32 i;
    t_u32 k;
    t_u32 j;
    t_u32 ok = 0U;

    (void)ctx;
    for (i = 0U; i < count; ++i) {
        for (k = 0U; k < ((t_u32)BENCH_FULL * (t_u32)BENCH_ROUNDS); ++k) {
            const t_u8 *want = bench_bkey[k % (t_u32)BENCH_FULL];
            t_bool hit = T_FALSE;

            for (j = 0U; (j < (t_u32)BENCH_FULL) && (hit == T_FALSE); ++j) {
                if (bench_same(bench_bkey[j], want) == T_TRUE) {
                    x = j;
                    hit = T_TRUE;
                }
            }
            ok += (hit == T_TRUE) ? 1U : 0U;
        }
        t_assert((ok == ((t_u32)BENCH_FULL * (t_u32)BENCH_ROUNDS)) ? T_TRUE : T_FALSE);
        ok = 0U;
    }
    t_assert((x < (t_u32)BENCH_FULL) ? T_TRUE : T_FALSE);
}

/* Run one workload (n keys, passed as ctx) and emit it under name. */
static t_bool bench_one(const char *name, const t_bench_config *config, t_u32 n)
{
    enum { SAMPLE_COUNT = 21 };
    static t_u32 samples[SAMPLE_COUNT];
    t_u32 ctx = n;
    t_bench_result result;
    t_bool ok = T_FALSE;

    if (t_bench_run(config, &ctx, samples, (t_u32)SAMPLE_COUNT, &result)) {
        ok = t_bench_emit(name, &result) ? T_TRUE : T_FALSE;
    }
    return ok;
}

int main(void)
{
    /* 20000 lookups per sample for every workload. */
    const t_bench_config map1 = {&bench_map_u32, (t_u32)5000UL, (t_u32)4U, (t_u32)20000UL};
    const t_bench_config map16 = {&bench_map_u32, (t_u32)313UL, (t_u32)4U, (t_u32)20032UL};
    const t_bench_config scan1 = {&bench_scan_u32, (t_u32)5000UL, (t_u32)4U, (t_u32)20000UL};
    const t_bench_config scan16 = {&bench_scan_u32, (t_u32)313UL, (t_u32)4U, (t_u32)20032UL};
    const t_bench_config bmap16 = {&bench_map_bytes, (t_u32)313UL, (t_u32)4U, (t_u32)20032UL};
    const t_bench_config bscan16 = {&bench_scan_bytes, (t_u32)313UL, (t_u32)4U, (t_u32)20032UL};
    t_u32 full = (t_u32)BENCH_FULL;
    t_i32 rc = 1;

    t_assert(((t_u32)T_MAP_CAPACITY == full) ? T_TRUE : T_FALSE);
    bench_keys();
    if ((bench_one("map_u32_n1", &map1, 1U) == T_TRUE) && (bench_one("map_u32_n16", &map16,
                                                                     full) == T_TRUE) &&
        (bench_one("scan_u32_n1", &scan1, 1U) == T_TRUE) && (bench_one("scan_u32_n16", &scan16,
                                                                       full) == T_TRUE) &&
        (bench_one("map_bytes_n16", &bmap16, full) == T_TRUE) &&
        (bench_one("scan_bytes_n16", &bscan16, full) == T_TRUE)) {
        rc = 0;
    }
    return rc;
}
