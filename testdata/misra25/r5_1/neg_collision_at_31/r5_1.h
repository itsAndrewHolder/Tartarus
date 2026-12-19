/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef R5_1_H
#define R5_1_H

#include "tartarus.h"

/* Read a sample value. */
t_u32 r5_1_read_current_sample_number(t_u32 value);
extern t_u32 r5_1_read_current_sample_number_limit;

#endif
