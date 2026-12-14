/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#ifndef T_HOST_H
#define T_HOST_H

#include "tartarus.h"

/* Return a count read from outside the program (unchecked). */
t_u32 t_host_count(void);
/* Clamp *n into the documented range of the fixture's table. */
void clamp_count(t_u32 *n);

#endif
