/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=static compliance=portable */
#ifndef THREADS_OK_H
#define THREADS_OK_H

#include "tartarus.h"
#include "t_threads.h"

/* Run one configured task. Return the first pool error or the shutdown status. */
t_threads_status_t threads_ok_run(t_threads_pool_t *pool, const t_threads_cfg_t *cfg,
                                  t_threads_entry_t entry, void *arg);

#endif /* THREADS_OK_H */
