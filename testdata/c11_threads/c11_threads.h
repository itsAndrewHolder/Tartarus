/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="C11 threads positive fixture (CP 9.3)" */
#ifndef C11_THREADS_H
#define C11_THREADS_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

// One caller and one worker participate in each round.
/* Initialize the synchronization objects before starting the worker.
 * @tartarus-resource acquire=c11_threads_init release=c11_threads_destroy */
void c11_threads_init(t_u32 input);

/* Set the worker's thread-specific value and add one at the rendezvous. */
t_i32 c11_threads_worker(void *arg);

/* Meet the worker and return the incremented value under the mutex. */
t_u32 c11_threads_wait(void);

/* Release the synchronization objects only after the worker has joined. */
void c11_threads_destroy(void);

#ifdef __cplusplus
}
#endif

#endif /* C11_THREADS_H */
