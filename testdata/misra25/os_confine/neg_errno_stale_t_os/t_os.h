/* @tartarus-file version=0.3.0 schema=2 env=hosted mem=no_alloc compliance=portable */
#ifndef T_OS_H
#define T_OS_H

#include "tartarus.h"

/* Parse decimal text; zero when the C library reports an error. */
t_i32 t_os_parse(const char *s);

#endif
