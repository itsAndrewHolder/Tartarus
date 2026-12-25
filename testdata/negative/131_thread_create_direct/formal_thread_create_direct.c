/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include <pthread.h>
#include "thread_create_direct.h"

/*
 * CBMC proof of thread_create_direct_run, once per backend variant. The two
 * functions below stand for the operating system, which may refuse either call
 * with any error number; a worker that it starts runs to its end inside
 * pthread_create. Not shown: a worker that runs beside its creator. The fault of this fixture is that the
 * call is there at all, and no proof can see that.
 */

/* Said again: the analyzers do not read the system's header. */
t_i32 pthread_create(pthread_t *thread, const pthread_attr_t *attr, void *(*start)(void *),
                     void *arg);
t_i32 pthread_join(pthread_t thread, void **result);

static t_i32 g_create = 0;
static t_i32 g_join = 0;
static t_u32 g_asked = 0U;
static t_u32 g_joined = 0U;

t_i32 pthread_create(pthread_t *thread, const pthread_attr_t *attr, void *(*start)(void *),
                     void *arg)
{
    (void)thread;
    t_assert((attr == NULL) ? T_TRUE : T_FALSE);
    if (g_create == 0) {
        t_assert((start(arg) == arg) ? T_TRUE : T_FALSE);
    }
    g_asked = g_asked + 1U;
    return g_create;
}

t_i32 pthread_join(pthread_t thread, void **result)
{
    (void)thread;
    t_assert((result == NULL) ? T_TRUE : T_FALSE);
    g_joined = g_joined + 1U;
    return g_join;
}

int main(void)
{
    t_i32 rc;

    g_create = (t_i32)(t_nondet_u32() & 0x7FFFFFFFU);
    g_join = (t_i32)(t_nondet_u32() & 0x7FFFFFFFU);
    rc = thread_create_direct_run();
    if (g_asked == 0U) {
        /* A backend without threads. */
        t_assert(((g_joined == 0U) && (rc == -1)) ? T_TRUE : T_FALSE);
    } else {
        /* One thread, joined once when the system gave it. */
        t_assert((g_asked == 1U) ? T_TRUE : T_FALSE);
        t_assert((g_joined == ((g_create == 0) ? 1U : 0U)) ? T_TRUE : T_FALSE);
        t_assert((rc == ((g_create == 0) ? g_join : g_create)) ? T_TRUE : T_FALSE);
    }
    return 0;
}
