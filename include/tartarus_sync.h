#ifndef TARTARUS_SYNC_H
#define TARTARUS_SYNC_H

#if defined(TARTARUS_SYNC_PTHREADS) && !defined(_POSIX_C_SOURCE)
#define _POSIX_C_SOURCE 200112L
#endif

#include "tartarus.h"

#ifdef TARTARUS_SYNC_PTHREADS
#include <pthread.h>
#endif

#ifdef __cplusplus
extern "C" {
#endif

struct t_mutex_s {
#ifdef TARTARUS_SYNC_PTHREADS
    pthread_mutex_t native_mtx;
    int initialized;
#else
    int initialized;
    int locked;
#endif
};

typedef struct t_mutex_s t_mutex_t;

int t_mutex_init(t_mutex_t *m);
void t_mutex_lock(t_mutex_t *m);
void t_mutex_unlock(t_mutex_t *m);
void t_mutex_destroy(t_mutex_t *m);

#ifdef __cplusplus
}
#endif

#endif /* TARTARUS_SYNC_H */
