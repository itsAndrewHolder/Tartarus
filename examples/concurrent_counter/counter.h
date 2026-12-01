/* @tartarus-file version=0.2.0 schema=1 env=hosted mem=no_alloc */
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

int counter_init(t_u32 limit);
int counter_add(t_u32 delta, t_u32 *out_value);
int counter_get(t_u32 *out_value);
void counter_destroy(void);

#ifdef __cplusplus
}
#endif

#endif /* COUNTER_H */
