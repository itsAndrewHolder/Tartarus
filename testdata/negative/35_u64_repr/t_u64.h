/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef T_U64_H
#define T_U64_H

#include "tartarus.h"

/*
 * The opaque handle exactly as core/t_u64/t_u64.h declares it (the fixture
 * is copied alone into a temporary directory, so it cannot use deps). Only
 * the type is needed: every file of this fixture breaks the opacity.
 */
typedef struct t_u64_s {
    t_u32 lo;
    t_u32 hi;
} t_u64;

#endif /* T_U64_H */
