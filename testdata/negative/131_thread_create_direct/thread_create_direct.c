/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include <pthread.h>
#include "thread_create_direct.h"

static void *echo_arg(void *arg)
{
    return arg;
}

t_i32 thread_create_direct_run(void)
{
    pthread_t thread;
    t_i32 rc = pthread_create(&thread, NULL, &echo_arg, NULL);

    if (rc == 0) {
        rc = pthread_join(thread, NULL);
    }
    return rc;
}
