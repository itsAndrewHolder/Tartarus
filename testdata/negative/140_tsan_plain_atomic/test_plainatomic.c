/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#include <pthread.h>
#include "plainatomic.h"

enum { SPIN_LIMIT = 100000000 };

static plainatomic_t g_box;

static void *writer(void *arg)
{
    (void)arg;
    plainatomic_write(&g_box);
    return NULL;
}

/* Waits until the writer is done, so the order of the two threads is fixed;
 * a relaxed load orders nothing else. */
static t_bool writer_done(void)
{
    t_u32 i;
    for (i = 0U; i < (t_u32)SPIN_LIMIT; ++i) {
        if (t_atomic_u32_load_relaxed(&g_box.done) == 1U) {
            return T_TRUE;
        }
    }
    return T_FALSE;
}

int main(void)
{
    pthread_t thread;
    t_u32 seen = 0U;

    plainatomic_init(&g_box);
    if (pthread_create(&thread, NULL, &writer, NULL) != 0) {
        return 1;
    }
    if (writer_done() == T_TRUE) {
        seen = plainatomic_read(&g_box);
    }
    if (pthread_join(thread, NULL) != 0) {
        return 1;
    }
    return (seen == 7U) ? 0 : 1;
}
