/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=paged compliance=portable */
#include "t_vec.h"
#include "tartarus_bench.h"
#include "t_arch_mock.c"

/*
 * Vector throughput against a plain array (CP 7.6). Each iteration fills
 * the 32-element reference vector, reads every element, writes every
 * element back and pops every element (128 operations, all page pins hits
 * after the first iteration). "vec_array" does the same work on a plain
 * t_u32 array with a length and the same range checks, so the two results
 * show what the page space costs. "bytes" counts operations.
 */

/* Elements in the reference instance. */
enum { BENCH_SLOTS = 32 };

/* Operations per iteration: push, get, set and pop per element. */
enum { BENCH_OPS = 128 };

static void bench_vec(void *ctx, t_u32 count)
{
    static t_vec_t v;
    static t_page_space_t sp;
    static t_page_entry_t table[T_VEC_PAGES];
    t_u32 x = 0U;
    t_u32 i;
    t_u32 k;
    t_u32 ok = 0U;
    t_u32 n = (t_u32)T_VEC_PAGES;
    t_page_status_t ps;

    (void)ctx;
    ps = t_page_space_init(&sp, n, table, n, &T_PAGE_OPS_NONE);
    t_assert((ps == T_PAGE_OK) ? T_TRUE : T_FALSE);
    t_assert((t_vec_init(&v, &sp) == T_VEC_OK) ? T_TRUE : T_FALSE);
    for (i = 0U; i < count; ++i) {
        for (k = 0U; k < (t_u32)BENCH_SLOTS; ++k) {
            ok += (t_vec_push(&v, &k) == T_VEC_OK) ? 1U : 0U;
        }
        for (k = 0U; k < (t_u32)BENCH_SLOTS; ++k) {
            ok += (t_vec_get(&v, k, &x) == T_VEC_OK) ? 1U : 0U;
            x = x + k;
            ok += (t_vec_set(&v, k, &x) == T_VEC_OK) ? 1U : 0U;
        }
        for (k = 0U; k < (t_u32)BENCH_SLOTS; ++k) {
            ok += (t_vec_pop(&v, &x) == T_VEC_OK) ? 1U : 0U;
        }
        t_assert((ok == (t_u32)BENCH_OPS) ? T_TRUE : T_FALSE);
        ok = 0U;
    }
}

/* The same work on a plain array with a length and range checks. */
static void bench_array(void *ctx, t_u32 count)
{
    static t_u32 arr[BENCH_SLOTS];
    t_u32 len = 0U;
    t_u32 x = 0U;
    t_u32 i;
    t_u32 k;
    t_u32 ok = 0U;

    (void)ctx;
    for (i = 0U; i < count; ++i) {
        for (k = 0U; k < (t_u32)BENCH_SLOTS; ++k) {
            if (len < (t_u32)BENCH_SLOTS) {
                arr[len] = k;
                len = len + 1U;
                ok = ok + 1U;
            }
        }
        for (k = 0U; k < (t_u32)BENCH_SLOTS; ++k) {
            if (k < len) {
                x = arr[k];
                ok = ok + 1U;
            }
            x = x + k;
            if (k < len) {
                arr[k] = x;
                ok = ok + 1U;
            }
        }
        for (k = 0U; k < (t_u32)BENCH_SLOTS; ++k) {
            if (len > 0U) {
                len = len - 1U;
                x = arr[len];
                ok = ok + 1U;
            }
        }
        t_assert((ok == (t_u32)BENCH_OPS) ? T_TRUE : T_FALSE);
        ok = 0U;
    }
    t_assert((x != (t_u32)0xFFFFFFFFUL) ? T_TRUE : T_FALSE);
}

int main(void)
{
    enum { SAMPLE_COUNT = 21 };
    static t_u32 samples[SAMPLE_COUNT];
    const t_bench_config vec_config = {
        &bench_vec, (t_u32)5000UL, (t_u32)4U, (t_u32)(5000UL * (t_u32)BENCH_OPS)
    };
    const t_bench_config array_config = {
        &bench_array, (t_u32)5000UL, (t_u32)4U, (t_u32)(5000UL * (t_u32)BENCH_OPS)
    };
    t_bench_result result;
    t_i32 rc = 1;

    if (t_bench_run(&vec_config, NULL, samples, (t_u32)SAMPLE_COUNT, &result)) {
        if (t_bench_emit("vec", &result)) {
            if (t_bench_run(&array_config, NULL, samples, (t_u32)SAMPLE_COUNT, &result)) {
                rc = t_bench_emit("vec_array", &result) ? 0 : 1;
            }
        }
    }
    return rc;
}
