/* @tartarus-file version=0.3.0 schema=1 env=freestanding mem=no_alloc */
#ifndef HR_TL_H
#define HR_TL_H

#include "tartarus.h"

/* Returns x; a local typedef only feeds the hot assertion. */
t_u32 hr_tl_typedef(t_u32 x);

/* Returns x & 7; the hot assertion carries a label. */
t_u32 hr_tl_label(t_u32 x);

#endif
