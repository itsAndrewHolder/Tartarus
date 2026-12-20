/* @tartarus-file version=0.3.0 schema=1 env=hosted mem=no_alloc */
#ifndef CONCURRENCY_OK_H
#define CONCURRENCY_OK_H

#include "tartarus_sync.h"

/* Run the two helper paths, each protecting its own mutex, and report 1 on
 * success. No mutex is ever re-locked, so the lock analysis must stay quiet. */
t_i32 concurrency_ok_run(void);

#endif /* CONCURRENCY_OK_H */
