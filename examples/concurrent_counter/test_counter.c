/* @tartarus-file version=0.3.0 schema=1 env=hosted mem=no_alloc */
#include <pthread.h>
#include "counter.h"

static void *worker_thread(void *failure_token)
{
    t_u32 i;
    t_u32 val;

    for (i = 0U; i < 100U; ++i) {
        if (counter_add(1U, &val) != COUNTER_OK) {
            return failure_token;
        }
    }
    return NULL;
}

int main(void)
{
    pthread_t threads[4];
    t_u32 i;
    t_u32 total = 0U;
    t_u32 dummy = 0U;

    counter_destroy();
    if ((counter_add(1U, &dummy) != COUNTER_ERR_INIT)
            || (counter_get(&dummy) != COUNTER_ERR_INIT)) {
        return 9;
    }
    if (counter_init(0U) != COUNTER_ERR_ARG) {
        return 1;
    }
    if (counter_init(400U) != COUNTER_OK) {
        return 2;
    }
    if ((counter_init(1U) != COUNTER_ERR_INIT) || (counter_get(NULL) != COUNTER_ERR_ARG)) {
        counter_destroy();
        return 10;
    }
    if (counter_add(1U, NULL) != COUNTER_ERR_ARG) {
        counter_destroy();
        return 3;
    }

    for (i = 0U; i < 4U; ++i) {
        if (pthread_create(&threads[i], NULL, &worker_thread, &dummy) != 0) {
            counter_destroy();
            return 4;
        }
    }
    for (i = 0U; i < 4U; ++i) {
        void *res = NULL;
        if (pthread_join(threads[i], &res) != 0) {
            counter_destroy();
            return 5;
        }
        if (res != NULL) {
            counter_destroy();
            return 6;
        }
    }

    if ((counter_get(&total) != COUNTER_OK) || (total != 400U)) {
        counter_destroy();
        return 7;
    }
    t_emit_u32("final_total", total);
    if (counter_add(1U, &dummy) != COUNTER_ERR_OVF) {
        counter_destroy();
        return 8;
    }

    counter_destroy();
    return 0;
}
