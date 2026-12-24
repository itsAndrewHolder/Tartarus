/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_pool_wide.h"
#include "tartarus_bench.h"
#include "t_arch_mock.c"

/*
 * Throughput of t_pool_wide (CP 9.13k): each iteration fills the 32-slot reference
 * pool, copies every record out, writes every record back and frees every
 * handle (128 operations, all page pins hits after the first iteration).
 * "bytes" counts operations. The second row borrows the 32 records in turn,
 * get_read and release (64 operations). The same work as bench_t_pool.c, with
 * handles of two words.
 */

/* Slots in the reference instance. */
enum { BENCH_SLOTS = 32 };

/* Operations per iteration: alloc, get_copy, put and free per slot. */
enum { BENCH_OPS = 128 };

/* Operations per iteration of the second row: get_read and release per slot. */
enum { BENCH_BORROWS = 64 };

static void bench_work(void *ctx, t_u32 count)
{
    static t_pool_wide_t p;
    static t_page_space_t sp;
    static t_page_entry_t table[T_POOL_WIDE_PAGES];
    static t_pool_wide_handle_t h[BENCH_SLOTS];
    t_u32 v = 0U;
    t_u32 i;
    t_u32 k;
    t_u32 ok = 0U;
    t_u32 n = (t_u32)T_POOL_WIDE_PAGES;
    t_page_status_t ps;

    (void)ctx;
    ps = t_page_space_init(&sp, n, table, n, &T_PAGE_OPS_NONE);
    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_pool_wide_init(&p, &sp) == T_POOL_WIDE_OK) ? T_TRUE : T_FALSE);
    for (i = 0U; i < count; ++i) {
        for (k = 0U; k < (t_u32)BENCH_SLOTS; ++k) {
            ok += (t_pool_wide_alloc(&p, &h[k]) == T_POOL_WIDE_OK) ? 1U : 0U;
        }
        for (k = 0U; k < (t_u32)BENCH_SLOTS; ++k) {
            ok += (t_pool_wide_get_copy(&p, h[k], &v) == T_POOL_WIDE_OK) ? 1U : 0U;
            v = v + k;
            ok += (t_pool_wide_put(&p, h[k], &v) == T_POOL_WIDE_OK) ? 1U : 0U;
        }
        for (k = 0U; k < (t_u32)BENCH_SLOTS; ++k) {
            ok += (t_pool_wide_free(&p, h[k]) == T_POOL_WIDE_OK) ? 1U : 0U;
        }
        t_assert((ok == (t_u32)BENCH_OPS) ? T_TRUE : T_FALSE);
        ok = 0U;
    }
}

/* Borrow every record of a full pool: one get_read and one release each. */
static void bench_borrow(void *ctx, t_u32 count)
{
    static t_pool_wide_t p;
    static t_page_space_t sp;
    static t_page_entry_t table[T_POOL_WIDE_PAGES];
    static t_pool_wide_handle_t h[BENCH_SLOTS];
    const t_u32 *rec = NULL;
    t_u32 i;
    t_u32 k;
    t_u32 ok = 0U;
    t_u32 n = (t_u32)T_POOL_WIDE_PAGES;
    t_page_status_t ps;

    (void)ctx;
    ps = t_page_space_init(&sp, n, table, n, &T_PAGE_OPS_NONE);
    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_pool_wide_init(&p, &sp) == T_POOL_WIDE_OK) ? T_TRUE : T_FALSE);
    for (k = 0U; k < (t_u32)BENCH_SLOTS; ++k) {
        t_assert((t_pool_wide_alloc(&p, &h[k]) == T_POOL_WIDE_OK) ? T_TRUE : T_FALSE);
    }
    for (i = 0U; i < count; ++i) {
        for (k = 0U; k < (t_u32)BENCH_SLOTS; ++k) {
            ok += (t_pool_wide_get_read(&p, h[k], &rec) == T_POOL_WIDE_OK) ? 1U : 0U;
            ok += (t_pool_wide_release(&p, h[k]) == T_POOL_WIDE_OK) ? 1U : 0U;
        }
        t_assert((ok == (t_u32)BENCH_BORROWS) ? T_TRUE : T_FALSE);
        ok = 0U;
    }
}

int main(void)
{
    enum { SAMPLE_COUNT = 21 };
    static t_u32 samples[SAMPLE_COUNT];
    const t_bench_config config = {
        &bench_work, (t_u32)4000UL, (t_u32)4U, (t_u32)(4000UL * (t_u32)BENCH_OPS)
    };
    const t_bench_config borrow = {
        &bench_borrow, (t_u32)4000UL, (t_u32)4U, (t_u32)(4000UL * (t_u32)BENCH_BORROWS)
    };
    t_bench_result result;

    if (!t_bench_run(&config, NULL, samples, (t_u32)SAMPLE_COUNT, &result)) {
        return 1;
    }
    if (!t_bench_emit("pool_wide", &result)) {
        return 1;
    }
    if (!t_bench_run(&borrow, NULL, samples, (t_u32)SAMPLE_COUNT, &result)) {
        return 1;
    }
    return t_bench_emit("pool_wide_borrow", &result) ? 0 : 1;
}
