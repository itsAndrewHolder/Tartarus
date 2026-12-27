#ifndef RACE_H
#define RACE_H

#include "tartarus_sync.h"

/* @tartarus-resource acquire=race_init release=race_destroy */
int race_init(void);
void race_inc_a(void);
void race_inc_b(void);
t_u32 race_get(void);
void race_destroy(void);

#endif /* RACE_H */
