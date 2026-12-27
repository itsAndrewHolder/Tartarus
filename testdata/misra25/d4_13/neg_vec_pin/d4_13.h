/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=paged compliance=portable */
#ifndef D4_13_H
#define D4_13_H

#include "tartarus.h"
#include "t_vec.h"
#include "t_page.h"

/* Double element i of v in place; RANGE when it is too big for that. */
t_vec_status_t d4_13_double(t_vec_t *v, t_u32 i);

#endif
