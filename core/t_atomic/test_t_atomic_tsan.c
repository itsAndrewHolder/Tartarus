/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include <pthread.h>
#include "t_atomic.h"

/*
 * Multi-threaded TSan stress test (CP 9.5, posix lanes only via source_when):
 *   - 4 threads x 100,000 fetch_add_acqrel -> exact 400,000
 *   - 4 threads x 1,000 fetch_sub_acqrel from 4,000 -> exact 0
 *   - 4 threads x 1,000 cas_acqrel increments -> exact 4,000 (flagged if incomplete)
 *   - 4 threads setting/clearing disjoint bits via fetch_or_acqrel/fetch_and_acqrel
 *   - 4 threads exchanging into an atomic word and summing returned values
 *   - 1 publisher + 1 reader verifying release/acquire happens-before on payload
 */

enum {
    TSAN_THREADS = 4,
    TSAN_CAS_ITERS = 1000
};

typedef struct atomic_tsan_ctx_s {
    t_atomic_u32 counter;
    t_atomic_u32 sub_counter;
    t_atomic_u32 cas_counter;
    t_atomic_u32 cas_incomplete;
    t_atomic_u32 bitmask;
    t_atomic_u32 clearmask;
    t_atomic_u32 exch_word;
    t_atomic_u32 exch_sum;
    t_atomic_u32 relaxed_sink;
    t_atomic_u32 next_id;
    t_atomic_u32 ready;
    t_u32 payload;
} atomic_tsan_ctx_t;

static void *add_worker(void *arg)
{
    /* SAFETY: main passes the address of its live atomic_tsan_ctx_t. */
    atomic_tsan_ctx_t *ctx = (atomic_tsan_ctx_t *)arg;
    t_u32 tid;
    t_u32 bit;
    t_u32 prev;
    t_u32 i;

    t_assert((ctx != NULL) ? T_TRUE : T_FALSE);
    tid = t_atomic_u32_fetch_add_acqrel(&ctx->next_id, 1U);
    bit = ((t_u32)1U) << (tid & 3U);
    (void)t_atomic_u32_fetch_or_acqrel(&ctx->bitmask, bit);
    (void)t_atomic_u32_fetch_and_acqrel(&ctx->clearmask, ~bit);
    prev = t_atomic_u32_exchange_acqrel(&ctx->exch_word, tid + 1U);
    (void)t_atomic_u32_fetch_add_acqrel(&ctx->exch_sum, prev);
    t_atomic_u32_store_relaxed(&ctx->relaxed_sink, tid);

    for (i = 0U; i < (t_u32)100000UL; ++i) {
        (void)t_atomic_u32_fetch_add_acqrel(&ctx->counter, 1U);
    }

    for (i = 0U; i < (t_u32)TSAN_CAS_ITERS; ++i) {
        t_u32 spin;
        t_bool done = T_FALSE;
        t_u32 exp = t_atomic_u32_load_acquire(&ctx->cas_counter);
        (void)t_atomic_u32_fetch_sub_acqrel(&ctx->sub_counter, 1U);
        for (spin = 0U; spin < (t_u32)1000000UL; ++spin) {
            if (t_atomic_u32_cas_acqrel(&ctx->cas_counter, &exp, exp + 1U) == T_TRUE) {
                done = T_TRUE;
                break;
            }
        }
        if (done != T_TRUE) {
            (void)t_atomic_u32_fetch_add_acqrel(&ctx->cas_incomplete, 1U);
        }
    }
    return NULL;
}

static void *pub_worker(void *arg)
{
    /* SAFETY: main passes the address of its live atomic_tsan_ctx_t. */
    atomic_tsan_ctx_t *ctx = (atomic_tsan_ctx_t *)arg;

    t_assert((ctx != NULL) ? T_TRUE : T_FALSE);
    ctx->payload = (t_u32)0x13579BDFUL;
    t_atomic_u32_store_release(&ctx->ready, 1U);
    return NULL;
}

int main(void)
{
    pthread_t workers[TSAN_THREADS];
    pthread_t pub;
    atomic_tsan_ctx_t ctx;
    t_u32 i;
    t_u32 total;
    t_u32 sub_rem;
    t_u32 cas_total;
    t_u32 cas_bad;
    t_u32 mask;
    t_u32 cleared;
    t_u32 exch_total;

    t_atomic_u32_init(&ctx.counter, 0U);
    t_atomic_u32_init(&ctx.sub_counter, (t_u32)4000UL);
    t_atomic_u32_init(&ctx.cas_counter, 0U);
    t_atomic_u32_init(&ctx.cas_incomplete, 0U);
    t_atomic_u32_init(&ctx.bitmask, 0U);
    t_atomic_u32_init(&ctx.clearmask, 0xFFU);
    t_atomic_u32_init(&ctx.exch_word, 10U);
    t_atomic_u32_init(&ctx.exch_sum, 0U);
    t_atomic_u32_init(&ctx.relaxed_sink, 0U);
    t_atomic_u32_init(&ctx.next_id, 0U);
    t_atomic_u32_init(&ctx.ready, 0U);
    ctx.payload = 0U;

    for (i = 0U; i < (t_u32)TSAN_THREADS; ++i) {
        if (pthread_create(&workers[i], NULL, &add_worker, &ctx) != 0) {
            return 1;
        }
    }
    for (i = 0U; i < (t_u32)TSAN_THREADS; ++i) {
        void *res = NULL;
        if (pthread_join(workers[i], &res) != 0) {
            return 2;
        }
    }

    total = t_atomic_u32_load_acquire(&ctx.counter);
    sub_rem = t_atomic_u32_load_acquire(&ctx.sub_counter);
    cas_total = t_atomic_u32_load_acquire(&ctx.cas_counter);
    cas_bad = t_atomic_u32_load_acquire(&ctx.cas_incomplete);
    mask = t_atomic_u32_load_acquire(&ctx.bitmask);
    cleared = t_atomic_u32_load_acquire(&ctx.clearmask);
    exch_total = t_atomic_u32_load_acquire(&ctx.exch_sum)
                 + t_atomic_u32_load_acquire(&ctx.exch_word);
    t_assert((total == (t_u32)400000UL) ? T_TRUE : T_FALSE);
    if ((total != (t_u32)400000UL) || (sub_rem != 0U)
        || (cas_total != (t_u32)4000UL) || (cas_bad != 0U)
        || (mask != 0x0FU) || (cleared != 0xF0U) || (exch_total != 20U)) {
        return 3;
    }

    if (pthread_create(&pub, NULL, &pub_worker, &ctx) != 0) {
        return 4;
    }
    {
        t_u32 spin;
        t_bool seen = T_FALSE;
        for (spin = 0U; spin < (t_u32)50000000UL; ++spin) {
            if (t_atomic_u32_load_acquire(&ctx.ready) == 1U) {
                seen = T_TRUE;
                break;
            }
        }
        if ((seen != T_TRUE) || (ctx.payload != (t_u32)0x13579BDFUL)) {
            (void)pthread_join(pub, NULL);
            return 5;
        }
    }
    if (pthread_join(pub, NULL) != 0) {
        return 6;
    }

    t_atomic_u32_fence_seqcst();
    t_emit_u32("atomic_tsan_total", total);
    t_emit_u32("atomic_tsan_cas", cas_total);
    return 0;
}
