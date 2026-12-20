/* @tartarus-file version=0.4.0 schema=1 env=hosted mem=no_alloc */
/*
 * POSIX threads sync backend (CP 5.12): an OS adapter outside Tier 0 (until
 * CP 13.20), linked on every lane whose sync_backend is "pthreads". It is the
 * only code that views t_mutex_t storage as the native pthread_mutex_t; the
 * lane's generated tartarus_types.h gives that storage the native size and
 * alignment, measured with the lane's own compiler.
 */
#include <pthread.h>

#include "tartarus_sync.h"

static pthread_mutex_t *t_mutex_native(t_mutex_t *m)
{
    /* SAFETY: storage has the size and alignment of pthread_mutex_t on this
     * lane (gen lanetypes, re-proved by TestSyncBackend/abi_and_threads).
     * Neither this file nor Tier 0 reads or writes storage: only the pthread
     * functions access it, as pthread_mutex_t, through this pointer. */
    void *raw = m->storage;
    return (pthread_mutex_t *)raw;
}

t_i32 t_mutex_init(t_mutex_t *m)
{
    int rc;

    t_assert(m != NULL);
    rc = pthread_mutex_init(t_mutex_native(m), NULL);
    return (rc == 0) ? 0 : -1;
}

void t_mutex_lock(t_mutex_t *m)
{
    int rc;

    t_assert(m != NULL);
    rc = pthread_mutex_lock(t_mutex_native(m));
    t_assert(rc == 0);
}

void t_mutex_unlock(t_mutex_t *m)
{
    int rc;

    t_assert(m != NULL);
    rc = pthread_mutex_unlock(t_mutex_native(m));
    t_assert(rc == 0);
}

void t_mutex_destroy(t_mutex_t *m)
{
    int rc;

    t_assert(m != NULL);
    rc = pthread_mutex_destroy(t_mutex_native(m));
    t_assert(rc == 0);
}
