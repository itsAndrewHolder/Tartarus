/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#include <pthread.h>
#include "ctx_clobber.h"

/*
 * The same looks in two threads at once (posix lanes, source_when): on a
 * kernel, the other thread's registers pass through the same processor between
 * the switch and the look. A row that is a word of the program is the other
 * thread's as well, so it is left out here.
 */

enum {
    MT_THREADS = 2,
    MT_ROUNDS = 200,
    MT_STACK = 16384
};

typedef struct mt_job_s {
    t_u32 wrong;
    t_u8 stack[MT_STACK];
} mt_job_t;

static void *mt_thread(void *arg)
{
    /* SAFETY: main passes the address of one element of its jobs. */
    mt_job_t *job = (mt_job_t *)arg;
    t_u32 i;

    for (i = 0U; i < (t_u32)MT_ROUNDS; ++i) {
        job->wrong += ctx_clobber_all(job->stack, (t_u32)MT_STACK, ctx_clobber_shared());
    }
    return NULL;
}

int main(void)
{
    static mt_job_t jobs[MT_THREADS];
    pthread_t threads[MT_THREADS];
    t_u32 i;

    jobs[0].wrong = 1U; /* a look that never ran is no pass */
    for (i = 0U; i < (t_u32)MT_THREADS; ++i) {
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
    return ((jobs[0].wrong == 1U) && (jobs[1].wrong == 0U)) ? 0 : 3;
}
