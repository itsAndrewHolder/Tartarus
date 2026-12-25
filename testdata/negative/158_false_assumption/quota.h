/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef QUOTA_H
#define QUOTA_H

#include "tartarus.h"

/* What is left of 50 after used; 0 if used is above it. */
t_u32 quota_left(t_u32 used);

#endif /* QUOTA_H */
