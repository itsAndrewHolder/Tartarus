#ifndef RACE_H
#define RACE_H

#include "tartarus_sync.h"

#ifdef __cplusplus
extern "C" {
#endif

int race_init(void);
void race_inc_a(void);
void race_inc_b(void);
t_u32 race_get(void);
void race_destroy(void);

#ifdef __cplusplus
}
#endif

#endif /* RACE_H */
