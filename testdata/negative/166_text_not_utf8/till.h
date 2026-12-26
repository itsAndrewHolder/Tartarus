/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef TILL_H
#define TILL_H

#include "tartarus.h"

/* The change for a price, or 0 when what was paid is too little. */
t_u32 till_change(t_u32 paid, t_u32 price);

#endif /* TILL_H */
