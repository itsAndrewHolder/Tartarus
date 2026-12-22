#include <pthread.h>
#include "threads_quarantine.h"

static void *echo_arg(void *arg)
{
    return arg;
}

t_i32 threads_quarantine_run(void)
{
    pthread_t thread;
    t_u32 token = 1U;
    void *result = NULL;
    t_i32 rc = pthread_create(&thread, NULL, &echo_arg, &token);

    if (rc == 0) {
        rc = pthread_join(thread, &result);
        if ((rc == 0) && (result != &token)) {
            rc = -1;
        }
    }
    return rc;
}
