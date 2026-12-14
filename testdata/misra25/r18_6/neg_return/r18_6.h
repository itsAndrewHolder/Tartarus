/* @tartarus-file version=0.3.0 schema=2 env=freestanding mem=no_alloc compliance=portable */
#ifndef R18_6_H
#define R18_6_H

#include "tartarus.h"
#include <stddef.h>

/* Return a pointer into an automatic array (violates Rule 18.6). */
const t_u32 *r18_6_bad_return(void);

#endif
