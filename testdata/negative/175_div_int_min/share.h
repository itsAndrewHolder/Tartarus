/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef SHARE_H
#define SHARE_H

#include "tartarus.h"

/* What each of so many gets of a sum, 0 when there is nobody. */
t_i32 share_each(t_i32 sum, t_i32 people);

/* What is left over then. */
t_i32 share_rest(t_i32 sum, t_i32 people);

#endif /* SHARE_H */
