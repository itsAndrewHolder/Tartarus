/* @tartarus-file version=0.3.0 schema=1 env=hosted mem=no_alloc */
#ifndef LOCKORDER_OK_H
#define LOCKORDER_OK_H

#include "tartarus_sync.h"

/* Initialize both mutexes, run both steps, and return 2 on success. */
t_i32 lockorder_ok_run(void);

#endif /* LOCKORDER_OK_H */
