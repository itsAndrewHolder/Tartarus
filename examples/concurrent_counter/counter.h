/* @tartarus-file version=0.3.0 schema=1 env=hosted mem=no_alloc */
#ifndef COUNTER_H
#define COUNTER_H

#include "tartarus_sync.h"

#ifdef __cplusplus
extern "C" {
#endif

#define COUNTER_OK       0
#define COUNTER_ERR_ARG  (-1)
#define COUNTER_ERR_OVF  (-2)
#define COUNTER_ERR_INIT (-3)

/* Initialize shared counter with upper bound limit. Returns COUNTER_OK or COUNTER_ERR_ARG. */
int counter_init(t_u32 limit);

/* Atomically add delta if below limit, writing new value to *out_value. */
int counter_add(t_u32 delta, t_u32 *out_value);

/* Atomically read current counter value into *out_value. */
int counter_get(t_u32 *out_value);

/* Destroy counter synchronization state after all worker threads have joined. */
void counter_destroy(void);

#ifdef __cplusplus
}
#endif

#endif /* COUNTER_H */
