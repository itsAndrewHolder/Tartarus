/* @tartarus-file version=0.4.0 schema=1 env=freestanding mem=no_alloc */
/*
 * Single-thread sync backend (CP 5.12): the registry links it on every lane
 * whose sync_backend is "single". A lock is a checked flag.
 */
#include "tartarus_sync.h"

t_i32 t_mutex_init(t_mutex_t *m)
{
    t_assert(m != NULL);
    m->initialized = 1;
    m->locked = 0;
    return 0;
}

void t_mutex_lock(t_mutex_t *m)
{
    t_assert(m != NULL);
    t_assert(m->initialized == 1);
    t_assert(m->locked == 0);
    m->locked = 1;
}

void t_mutex_unlock(t_mutex_t *m)
{
    t_assert(m != NULL);
    t_assert(m->initialized == 1);
    t_assert(m->locked == 1);
    m->locked = 0;
}

void t_mutex_destroy(t_mutex_t *m)
{
    t_assert(m != NULL);
    t_assert(m->initialized == 1);
    t_assert(m->locked == 0);
    m->initialized = 0;
}
