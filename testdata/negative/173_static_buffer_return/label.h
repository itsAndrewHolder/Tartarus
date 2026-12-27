/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#ifndef LABEL_H
#define LABEL_H

#include "tartarus_sync.h"

/* Tells whether the labels of two numbers, each at most 99, are the same text.
 * T_FALSE when there is no lock. */
t_bool label_same(t_u32 one, t_u32 two);

#endif /* LABEL_H */
