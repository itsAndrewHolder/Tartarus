/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef DOOR_H
#define DOOR_H

#include "tartarus.h"

enum { DOOR_GUEST = 7 };

/* The key of who for a door: both numbers, cut to a byte each. */
t_u32 door_key(t_u32 who, t_u32 door);

#endif /* DOOR_H */
