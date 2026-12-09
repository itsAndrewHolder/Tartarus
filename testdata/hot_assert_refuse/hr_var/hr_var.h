/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#ifndef HR_VAR_H
#define HR_VAR_H

#include "tartarus.h"

/* Returns x; y only feeds the hot assertion. */
t_u32 hr_var_param(t_u32 x, t_u32 y);

/* Returns x; its low byte only feeds the hot assertion. */
t_u32 hr_var_local(t_u32 x);

#endif
