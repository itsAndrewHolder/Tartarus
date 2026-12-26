/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include <pthread.h>
#include "t_ctx.h"

/*
 * Contexts belong to the thread that runs them (posix lanes, source_when): two
 * threads drive a generator each, at the same time, and neither sees the
 * other's registers or stack.
 */

enum {
    MT_THREADS = 2,
    MT_ITEMS = 2000,
    MT_STACK = 16384
};

/* One thread's coroutine, its stack and what it has added up. */
struct t_ctx_arg_s {
    t_ctx_coro_t co;
    t_u32 seed;
    t_u32 value;
    t_u32 sum;
    t_u32 bad;
    t_u8 stack[MT_STACK];
};

static void mt_body(t_ctx_coro_t *co, struct t_ctx_arg_s *job)
{
    t_u32 i;

    for (i = 0U; i < (t_u32)MT_ITEMS; ++i) {
        job->value = job->seed + i;
        if (t_ctx_coro_yield(co) != T_CTX_OK) {
            job->bad = 1U;
        }
    }
}

static void *mt_thread(void *arg)
{
    static const t_ctx_body_t body = { &mt_body };
    /* SAFETY: main passes the address of one element of its jobs. */
    struct t_ctx_arg_s *job = (struct t_ctx_arg_s *)arg;
    t_u32 i = 0U;

    if (t_ctx_coro_init(&job->co, job->stack, (t_u32)MT_STACK, &body, job) != T_CTX_OK) {
        job->bad = 2U;
        return NULL;
    }
    while (t_ctx_coro_resume(&job->co) == T_CTX_OK) {
        if (job->value != (job->seed + i)) {
            job->bad = 3U;
        }
        job->sum = t_wrap_add_u32(job->sum, job->value);
        ++i;
    }
    return NULL;
}

int main(void)
{
    static struct t_ctx_arg_s jobs[MT_THREADS];
    pthread_t threads[MT_THREADS];
    t_u32 i;

    for (i = 0U; i < (t_u32)MT_THREADS; ++i) {
        jobs[i].seed = (i + 1U) * 10000U;
        if (pthread_create(&threads[i], NULL, &mt_thread, &jobs[i]) != 0) {
            return 1;
        }
    }
    for (i = 0U; i < (t_u32)MT_THREADS; ++i) {
        void *res = NULL;
        if (pthread_join(threads[i], &res) != 0) {
            return 2;
        }
    }
    /* 2000 values from the seed on: 2000 * seed + 1999000. */
    if ((jobs[0].bad != 0U) || (jobs[0].sum != (t_u32)21999000UL)) {
        return 3;
    }
    if ((jobs[1].bad != 0U) || (jobs[1].sum != (t_u32)41999000UL)) {
        return 4;
    }
    return 0;
}
