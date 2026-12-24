/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef NOSAN_H
#define NOSAN_H

#include "tartarus.h"

/* Returns x + 1; the largest x overflows. */
int nosan_next(int x);

#endif /* NOSAN_H */
