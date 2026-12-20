/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=non_portable profile=c11_strict reason="C11 threads positive fixture (CP 9.3)" */
#ifndef C11_THREADS_H
#define C11_THREADS_H

#include "tartarus.h"

#ifdef __cplusplus
extern "C" {
#endif

// C11 threads positive fixture header
/* Run a single C11 worker thread using static mtx_t, cnd_t, thrd_t and tss_t objects cleanly. */
t_bool c11_threads_run(t_u32 input, t_u32 *out_value);

#ifdef __cplusplus
}
#endif

#endif /* C11_THREADS_H */
