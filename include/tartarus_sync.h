#ifndef TARTARUS_SYNC_H
#define TARTARUS_SYNC_H

/*
 * Tartarus mutex API. t_mutex_t comes from the lane's generated
 * tartarus_types.h (tartarus gen lanetypes); the registry links the lane's
 * sync backend (tartarus_sync_pthreads.c or tartarus_sync_single.c).
 */

#include "tartarus.h"

int t_mutex_init(t_mutex_t *m);
void t_mutex_lock(t_mutex_t *m);
void t_mutex_unlock(t_mutex_t *m);
void t_mutex_destroy(t_mutex_t *m);

#endif /* TARTARUS_SYNC_H */
